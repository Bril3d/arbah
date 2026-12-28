package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// FDGProviderID is the stable registered ID for First Delivery Group Tunisia.
	FDGProviderID = "first_delivery_group"
	// FDGProductionBaseURL is the official First Delivery Group Tunisia API v2 base URL.
	FDGProductionBaseURL = "https://www.firstdeliverygroup.com/api/v2"
	// FDGOfficialHost is the only permitted host for official print/label/receipt links.
	FDGOfficialHost = "www.firstdeliverygroup.com"

	fdgDefaultTimeout  = 15 * time.Second
	fdgMaxResponseSize = 2 * 1024 * 1024 // 2 MiB (localities list can be large)
	fdgMaxCODMinor     = 99900           // 999.00 DT documented ceiling
	fdgMaxBulkCancel   = 100
)

// ValidateFDGDocumentURL strictly validates label and pickup receipt links returned by
// First Delivery Group: HTTPS only, exact official host, no userinfo/tokens/ports.
func ValidateFDGDocumentURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: invalid document link", ErrProviderPermanent)
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return "", fmt.Errorf("%w: document link must use HTTPS", ErrProviderPermanent)
	}
	if u.User != nil || !strings.EqualFold(u.Hostname(), FDGOfficialHost) {
		return "", fmt.Errorf("%w: document link host not permitted", ErrProviderPermanent)
	}
	if p := u.Port(); p != "" && p != "443" {
		return "", fmt.Errorf("%w: document link port not permitted", ErrProviderPermanent)
	}
	// Reject any suspicious embedded bearer/token parameters.
	q := u.Query()
	for k := range q {
		lk := strings.ToLower(k)
		if lk == "token" || lk == "api_key" || lk == "authorization" || lk == "bearer" {
			return "", fmt.Errorf("%w: document link contains forbidden credential parameter", ErrProviderPermanent)
		}
	}
	return u.String(), nil
}

// FDGClientOptions configures the First Delivery Group HTTP client (baseURL injectable for tests only).
type FDGClientOptions struct {
	BaseURL string
	Timeout time.Duration
	Token   string
	HTTP    *http.Client
}

// FDGClient implements First Delivery Group Tunisia API v2 operations over a fixed HTTPS host.
type FDGClient struct {
	baseURL string
	token   string
	http    *http.Client
}

// NewFDGClient constructs a hardened First Delivery Group HTTP client.
func NewFDGClient(opts FDGClientOptions) (*FDGClient, error) {
	tok := strings.TrimSpace(opts.Token)
	if tok == "" {
		return nil, fmt.Errorf("%w: bearer token is required", ErrInvalidInput)
	}
	base := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if base == "" {
		base = FDGProductionBaseURL
	}
	timeout := opts.Timeout
	if timeout <= 0 || timeout > 30*time.Second {
		timeout = fdgDefaultTimeout
	}
	hc := opts.HTTP
	if hc == nil {
		hc = &http.Client{
			Timeout: timeout,
			// Never follow redirects (prevents forwarding Bearer tokens to untrusted hosts).
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return &FDGClient{baseURL: base, token: tok, http: hc}, nil
}

func (c *FDGClient) doJSON(ctx context.Context, method, path string, reqBody any, out any, allowedStatuses ...int) (int, error) {
	var bodyReader io.Reader
	if reqBody != nil {
		b, err := json.Marshal(reqBody)
		if err != nil {
			return 0, fmt.Errorf("%w: marshal request: %v", ErrProviderPermanent, err)
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return 0, fmt.Errorf("%w: build request", ErrProviderPermanent)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return 0, fmt.Errorf("%w: carrier request timed out", ErrProviderTransient)
		}
		return 0, fmt.Errorf("%w: carrier network error", ErrProviderTransient)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, fdgMaxResponseSize+1))
	if err != nil {
		return resp.StatusCode, fmt.Errorf("%w: failed to read carrier response", ErrProviderTransient)
	}
	if len(raw) > fdgMaxResponseSize {
		return resp.StatusCode, fmt.Errorf("%w: carrier response exceeded size limit", ErrProviderPermanent)
	}

	// Explicit status classification (never treat every non-2xx as bad credentials).
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return resp.StatusCode, fmt.Errorf("%w: invalid or unauthorized carrier token", ErrProviderPermanent)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		retryAfter := strings.TrimSpace(resp.Header.Get("Retry-After"))
		msg := "carrier rate limit exceeded"
		if retryAfter != "" {
			msg += " (retry after " + SanitizeError(retryAfter) + "s)"
		}
		return resp.StatusCode, fmt.Errorf("%w: %s", ErrProviderTransient, msg)
	}
	if resp.StatusCode >= 500 || resp.StatusCode == http.StatusRequestTimeout {
		return resp.StatusCode, fmt.Errorf("%w: carrier server error (HTTP %d)", ErrProviderTransient, resp.StatusCode)
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return resp.StatusCode, fmt.Errorf("%w: unexpected redirect from carrier (HTTP %d)", ErrProviderPermanent, resp.StatusCode)
	}

	okStatus := false
	for _, s := range allowedStatuses {
		if resp.StatusCode == s {
			okStatus = true
			break
		}
	}
	if !okStatus {
		return resp.StatusCode, fmt.Errorf("%w: carrier rejected request (HTTP %d)", ErrProviderPermanent, resp.StatusCode)
	}

	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, fmt.Errorf("%w: malformed JSON response from carrier", ErrProviderPermanent)
		}
	}
	return resp.StatusCode, nil
}

// GetLocalities calls GET /localities and normalizes the official locality dataset.
func (c *FDGClient) GetLocalities(ctx context.Context) ([]ProviderLocality, error) {
	// Support either top-level array or envelope {isError, result: [...]}.
	var rawResp json.RawMessage
	if _, err := c.doJSON(ctx, http.MethodGet, "/localities", nil, &rawResp, http.StatusOK); err != nil {
		return nil, err
	}
	type fdgLocality struct {
		LocalityID      int    `json:"locality_id"`
		LocalityName    string `json:"locality_name"`
		DelegationName  string `json:"delegation_name"`
		GovernorateName string `json:"governorate_name"`
	}
	var items []fdgLocality
	trimmed := bytes.TrimSpace(rawResp)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, fmt.Errorf("%w: malformed localities array", ErrProviderPermanent)
		}
	} else {
		var env struct {
			IsError bool          `json:"isError"`
			Message string        `json:"message"`
			Result  []fdgLocality `json:"result"`
		}
		if err := json.Unmarshal(trimmed, &env); err != nil {
			return nil, fmt.Errorf("%w: malformed localities envelope", ErrProviderPermanent)
		}
		if env.IsError {
			return nil, fmt.Errorf("%w: %s", ErrProviderPermanent, SanitizeError(env.Message))
		}
		items = env.Result
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("%w: carrier returned empty localities list", ErrProviderPermanent)
	}
	out := make([]ProviderLocality, 0, len(items))
	for _, it := range items {
		if it.LocalityID <= 0 || strings.TrimSpace(it.LocalityName) == "" {
			continue
		}
		out = append(out, ProviderLocality{
			ProviderID:      FDGProviderID,
			LocalityID:      it.LocalityID,
			LocalityName:    strings.TrimSpace(it.LocalityName),
			DelegationName:  strings.TrimSpace(it.DelegationName),
			GovernorateName: strings.TrimSpace(it.GovernorateName),
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: no valid localities in carrier response", ErrProviderPermanent)
	}
	return out, nil
}

// TestConnection authenticates against GET /localities without creating a shipment.
func (c *FDGClient) TestConnection(ctx context.Context) (ConnectionResult, error) {
	locs, err := c.GetLocalities(ctx)
	if err != nil {
		return ConnectionResult{OK: false, Message: SanitizeError(err.Error())}, err
	}
	return ConnectionResult{
		OK:      true,
		Message: fmt.Sprintf("Connected — loaded %d First Delivery Group localities", len(locs)),
	}, nil
}

type fdgCreatePayload struct {
	Client struct {
		Nom         string `json:"nom"`
		LocalityID  int    `json:"locality_id"`
		Gouvernerat string `json:"gouvernerat"`
		Ville       string `json:"ville"`
		Adresse     string `json:"adresse"`
		Telephone   string `json:"telephone"`
		Telephone2  string `json:"telephone2"`
	} `json:"Client"`
	Produit struct {
		Prix          float64 `json:"prix"`
		Designation   string  `json:"designation"`
		NombreArticle int     `json:"nombreArticle"`
		Commentaire   string  `json:"commentaire"`
		Article       string  `json:"article"`
		NombreEchange int     `json:"nombreEchange"`
		EstFragile    string  `json:"estFragile"`
		OuvrirColis   string  `json:"ouvrirColis"`
	} `json:"Produit"`
}

func minorToFDGPrix(amountStr string) (float64, error) {
	minor, err := parseMoneyMinor(amountStr)
	if err != nil {
		return 0, err
	}
	if minor < 0 || minor > fdgMaxCODMinor {
		return 0, fmt.Errorf("%w: First Delivery Group prix must be between 0.00 and 999.00 DT (got %s)", ErrInvalidInput, amountStr)
	}
	// Exact rational conversion at the JSON boundary only.
	r := new(big.Rat).SetFrac64(minor, 100)
	f, _ := r.Float64()
	return f, nil
}

// CreateShipment calls POST /create (documented primary endpoint).
// Note: changelog mentions /order/create — discrepancy documented in FIRST_DELIVERY_GROUP.md.
func (c *FDGClient) CreateShipment(ctx context.Context, req CreateShipmentRequest) (CreateShipmentResult, error) {
	if !req.IsCOD {
		return CreateShipmentResult{}, fmt.Errorf("%w: prepaid zero-collection shipment semantics are unconfirmed with First Delivery Group", ErrOrderIneligible)
	}
	if req.LocalityID <= 0 {
		return CreateShipmentResult{}, fmt.Errorf("%w: locality_id is required for First Delivery Group shipments", ErrInvalidInput)
	}
	prix, err := minorToFDGPrix(req.CODAmount)
	if err != nil {
		return CreateShipmentResult{}, err
	}

	var payload fdgCreatePayload
	payload.Client.Nom = strings.TrimSpace(req.RecipientName)
	payload.Client.LocalityID = req.LocalityID
	payload.Client.Gouvernerat = strings.TrimSpace(req.StateRegion)
	if payload.Client.Gouvernerat == "" {
		payload.Client.Gouvernerat = strings.TrimSpace(req.City)
	}
	payload.Client.Ville = strings.TrimSpace(req.City)
	payload.Client.Adresse = strings.TrimSpace(req.AddressLine1)
	if strings.TrimSpace(req.AddressLine2) != "" {
		payload.Client.Adresse += ", " + strings.TrimSpace(req.AddressLine2)
	}
	payload.Client.Telephone = strings.TrimSpace(req.RecipientPhone)
	payload.Client.Telephone2 = strings.TrimSpace(req.SecondaryPhone)

	desig := strings.TrimSpace(req.ItemsSummary)
	if desig == "" {
		desig = "Order " + req.OrderNumber
	}
	if len(desig) > 240 {
		desig = desig[:240]
	}
	count := req.ItemCount
	if count < 1 {
		count = 1
	}
	payload.Produit.Prix = prix
	payload.Produit.Designation = desig
	payload.Produit.Article = desig
	payload.Produit.NombreArticle = count
	payload.Produit.Commentaire = strings.TrimSpace(req.PackageNotes)
	if payload.Produit.Commentaire == "" {
		payload.Produit.Commentaire = strings.TrimSpace(req.Instructions)
	}
	payload.Produit.NombreEchange = req.ExchangeCount
	payload.Produit.EstFragile = "non"
	if req.IsFragile {
		payload.Produit.EstFragile = "oui"
	}
	payload.Produit.OuvrirColis = "non"
	if req.AllowOpenPackage {
		payload.Produit.OuvrirColis = "oui"
	}

	var resp struct {
		Status  int    `json:"status"`
		IsError bool   `json:"isError"`
		Message string `json:"message"`
		Result  struct {
			BarCode string `json:"barCode"`
			Link    string `json:"link"`
		} `json:"result"`
	}
	if _, err := c.doJSON(ctx, http.MethodPost, "/create", payload, &resp, http.StatusOK, http.StatusCreated); err != nil {
		return CreateShipmentResult{}, err
	}
	if resp.IsError {
		return CreateShipmentResult{}, fmt.Errorf("%w: %s", ErrProviderPermanent, SanitizeError(resp.Message))
	}
	barCode := strings.TrimSpace(resp.Result.BarCode)
	if barCode == "" {
		return CreateShipmentResult{}, fmt.Errorf("%w: carrier response missing barCode", ErrProviderPermanent)
	}

	validLink := ""
	if strings.TrimSpace(resp.Result.Link) != "" {
		if vl, vErr := ValidateFDGDocumentURL(resp.Result.Link); vErr == nil {
			validLink = vl
		}
	}

	return CreateShipmentResult{
		ExternalShipmentID: barCode,
		TrackingNumber:     barCode,
		ProviderStatus:     "En attente",
		NormalizedStatus:   StatusPending,
		LabelURL:           validLink,
		LabelContentType:   "text/html",
		OccurredAt:         time.Now().UTC(),
	}, nil
}

// TrackShipment calls POST /etat for the given barcode.
func (c *FDGClient) TrackShipment(ctx context.Context, trackingNumber, externalShipmentID string) (ShipmentSnapshot, error) {
	barCode := strings.TrimSpace(trackingNumber)
	if barCode == "" {
		barCode = strings.TrimSpace(externalShipmentID)
	}
	if barCode == "" {
		return ShipmentSnapshot{}, fmt.Errorf("%w: barCode is required for tracking", ErrInvalidInput)
	}
	var resp struct {
		Status  int    `json:"status"`
		IsError bool   `json:"isError"`
		Message string `json:"message"`
		Result  struct {
			State     json.RawMessage `json:"state"`
			BarCode   string          `json:"barCode"`
			StateCode *int            `json:"stateCode"`
		} `json:"result"`
	}
	if _, err := c.doJSON(ctx, http.MethodPost, "/etat", map[string]string{"barCode": barCode}, &resp, http.StatusOK); err != nil {
		return ShipmentSnapshot{}, err
	}
	if resp.IsError {
		return ShipmentSnapshot{}, fmt.Errorf("%w: %s", ErrProviderPermanent, SanitizeError(resp.Message))
	}

	stateCode := -1
	stateLabel := ""
	if resp.Result.StateCode != nil {
		stateCode = *resp.Result.StateCode
	}
	rawState := bytes.TrimSpace(resp.Result.State)
	if len(rawState) > 0 {
		if num, err := strconv.Atoi(string(rawState)); err == nil {
			stateCode = num
			stateLabel = strconv.Itoa(num)
		} else {
			_ = json.Unmarshal(rawState, &stateLabel)
		}
	}
	var norm string
	if stateCode >= 0 {
		norm = mapFDGStateCode(stateCode, stateLabel)
	} else {
		norm = mapFDGStateLabel(stateLabel)
	}
	var codePtr *int
	if stateCode >= 0 {
		cCopy := stateCode
		codePtr = &cCopy
	}
	return ShipmentSnapshot{
		ExternalShipmentID: barCode,
		TrackingNumber:     barCode,
		ProviderStatus:     strings.TrimSpace(stateLabel),
		ProviderStateCode:  codePtr,
		NormalizedStatus:   norm,
		SyncedAt:           time.Now().UTC(),
	}, nil
}

// FilterShipments calls POST /filter for batch reconciliation queries.
func (c *FDGClient) FilterShipments(ctx context.Context, req FDGFilterRequest) (FDGFilterResponse, error) {
	var resp struct {
		Status  int               `json:"status"`
		IsError bool              `json:"isError"`
		Message string            `json:"message"`
		Result  FDGFilterResponse `json:"result"`
	}
	if _, err := c.doJSON(ctx, http.MethodPost, "/filter", req, &resp, http.StatusOK); err != nil {
		return FDGFilterResponse{}, err
	}
	if resp.IsError {
		return FDGFilterResponse{}, fmt.Errorf("%w: %s", ErrProviderPermanent, SanitizeError(resp.Message))
	}
	return resp.Result, nil
}

// CancelShipment cancels a single pending barcode via PUT /bulk-cancellation.
func (c *FDGClient) CancelShipment(ctx context.Context, externalShipmentID, _ string) error {
	barCode := strings.TrimSpace(externalShipmentID)
	if barCode == "" {
		return fmt.Errorf("%w: barCode is required for cancellation", ErrInvalidInput)
	}
	cancelled, err := c.BulkCancel(ctx, []string{barCode})
	if err != nil {
		return err
	}
	for _, b := range cancelled {
		if b == barCode {
			return nil
		}
	}
	return fmt.Errorf("%w: barcode %s was not cancelled by carrier (must be pending)", ErrConflict, barCode)
}

// BulkCancel calls PUT /bulk-cancellation (max 100 barcodes) and returns only barcodes confirmed processed.
func (c *FDGClient) BulkCancel(ctx context.Context, barCodes []string) ([]string, error) {
	if len(barCodes) == 0 || len(barCodes) > fdgMaxBulkCancel {
		return nil, fmt.Errorf("%w: barCodes must contain between 1 and %d items", ErrInvalidInput, fdgMaxBulkCancel)
	}
	var resp struct {
		Status  int             `json:"status"`
		IsError bool            `json:"isError"`
		Message string          `json:"message"`
		Result  json.RawMessage `json:"result"`
	}
	if _, err := c.doJSON(ctx, http.MethodPut, "/bulk-cancellation", map[string]any{"barCodes": barCodes}, &resp, http.StatusOK); err != nil {
		return nil, err
	}
	if resp.IsError {
		return nil, fmt.Errorf("%w: %s", ErrProviderPermanent, SanitizeError(resp.Message))
	}
	var direct []string
	if err := json.Unmarshal(resp.Result, &direct); err == nil {
		return direct, nil
	}
	var wrapped struct {
		BarCodes []string `json:"barCodes"`
	}
	if err := json.Unmarshal(resp.Result, &wrapped); err == nil {
		return wrapped.BarCodes, nil
	}
	return []string{}, nil
}

// RequestPickup calls POST /pickup and validates the returned receipt link.
func (c *FDGClient) RequestPickup(ctx context.Context, barCodes []string) (PickupResult, error) {
	if len(barCodes) == 0 || len(barCodes) > fdgMaxBulkCancel {
		return PickupResult{}, fmt.Errorf("%w: barCodes must contain between 1 and %d items", ErrInvalidInput, fdgMaxBulkCancel)
	}
	var resp struct {
		Status  int    `json:"status"`
		IsError bool   `json:"isError"`
		Message string `json:"message"`
		Result  struct {
			Pickup string `json:"pickup"`
			Link   string `json:"link"`
		} `json:"result"`
	}
	if _, err := c.doJSON(ctx, http.MethodPost, "/pickup", map[string]any{"barCodes": barCodes}, &resp, http.StatusOK, http.StatusCreated); err != nil {
		return PickupResult{}, err
	}
	if resp.IsError {
		return PickupResult{}, fmt.Errorf("%w: %s", ErrProviderPermanent, SanitizeError(resp.Message))
	}
	pickupID := strings.TrimSpace(resp.Result.Pickup)
	if pickupID == "" {
		return PickupResult{}, fmt.Errorf("%w: carrier pickup response missing pickup ID", ErrProviderPermanent)
	}
	validLink := ""
	if strings.TrimSpace(resp.Result.Link) != "" {
		if vl, vErr := ValidateFDGDocumentURL(resp.Result.Link); vErr == nil {
			validLink = vl
		}
	}
	return PickupResult{
		ProviderPickupID: pickupID,
		ReceiptURL:       validLink,
		Message:          SanitizeError(resp.Message),
	}, nil
}

// RequestPickupPrint calls POST /request-print/{pickupId} and validates the returned link.
func (c *FDGClient) RequestPickupPrint(ctx context.Context, pickupID string) (string, error) {
	pid := strings.TrimSpace(pickupID)
	if pid == "" {
		return "", fmt.Errorf("%w: pickupId is required", ErrInvalidInput)
	}
	var resp struct {
		Status  int    `json:"status"`
		IsError bool   `json:"isError"`
		Message string `json:"message"`
		Result  struct {
			Link string `json:"link"`
		} `json:"result"`
	}
	if _, err := c.doJSON(ctx, http.MethodPost, "/request-print/"+url.PathEscape(pid), nil, &resp, http.StatusOK, http.StatusCreated); err != nil {
		return "", err
	}
	if resp.IsError {
		return "", fmt.Errorf("%w: %s", ErrProviderPermanent, SanitizeError(resp.Message))
	}
	return ValidateFDGDocumentURL(resp.Result.Link)
}

// FDGFilterRequest matches POST /filter request body.
type FDGFilterRequest struct {
	BarCode       string `json:"barCode"`
	CreatedAtFrom string `json:"createdAtFrom,omitempty"`
	CreatedAtTo   string `json:"createdAtTo,omitempty"`
	State         *int   `json:"state,omitempty"`
	Pagination    struct {
		PageNumber int `json:"pageNumber"`
		Limit      int `json:"limit"`
	} `json:"pagination"`
}

// FDGFilterResponse matches POST /filter response payload.
type FDGFilterResponse struct {
	CurrentPage int `json:"CurrentPage"`
	TotalPages  int `json:"TotalPages"`
	TotalCount  int `json:"TotalCount"`
	PageSize    int `json:"PageSize"`
	Items       []struct {
		BarCode     string `json:"barCode"`
		State       int    `json:"state"`
		CreatedAt   string `json:"createdAt"`
		PickupAt    string `json:"pickupAt"`
		DeliveredAt string `json:"deliveredAt"`
	} `json:"Items"`
}

// FirstDeliveryGroupProvider registers First Delivery Group Tunisia in the provider registry.
type FirstDeliveryGroupProvider struct {
	baseURL string
	hc      *http.Client
}

// NewFirstDeliveryGroupProvider constructs the production First Delivery Group adapter.
func NewFirstDeliveryGroupProvider() *FirstDeliveryGroupProvider {
	return &FirstDeliveryGroupProvider{baseURL: FDGProductionBaseURL}
}

// NewFirstDeliveryGroupProviderForTest injects a test httptest server URL.
func NewFirstDeliveryGroupProviderForTest(baseURL string, hc *http.Client) *FirstDeliveryGroupProvider {
	return &FirstDeliveryGroupProvider{baseURL: baseURL, hc: hc}
}

// Info returns accurate capability declarations for First Delivery Group Tunisia.
func (p *FirstDeliveryGroupProvider) Info() ProviderInfo {
	return ProviderInfo{
		ID:                 FDGProviderID,
		Name:               "First Delivery Group",
		Country:            "TN",
		Description:        "Tunisian express courier with Cash on Delivery, locality mapping, pickup batches, and barcode tracking.",
		WebsiteURL:         "https://www.firstdeliverygroup.com",
		DocsURL:            "https://www.firstdeliverygroup.com/api/v2/documentation",
		Implemented:        true,
		AvailabilityStatus: "available",
		CredentialHelp:     "Obtain your merchant Bearer API token from your First Delivery Group dashboard (fournisseur.firstdeliverygroup.com).",
		CredentialFields: []CredentialField{
			{Key: "api_token", Label: "Bearer API Token", Type: "secret", Required: true, Description: "Issued inside your First Delivery Group merchant portal."},
		},
		Capabilities: ProviderCapabilities{
			TestConnection:     true,
			CreateShipment:     true,
			GetShipment:        false,
			CancelShipment:     true,
			GetLabel:           false, // Label link returned at creation time; print retrieval contract to verify live.
			TrackShipment:      true,
			Webhooks:           false, // Official v2 documentation specifies polling (/etat, /filter), not webhooks.
			CODCollectionTrack: false, // Not documented in API v2 — keep manual reconciliation.
			CODRemittanceTrack: false, // Not documented in API v2 — keep manual reconciliation.
			IdempotencyKeys:    false, // Handled safely by Arbah's server-side attempt idempotency.
		},
	}
}

// ValidateCredentials ensures the merchant-supplied Bearer token is present and clean.
func (p *FirstDeliveryGroupProvider) ValidateCredentials(creds map[string]string) error {
	tok := strings.TrimSpace(creds["api_token"])
	if len(tok) < 8 {
		return ErrInvalidInput
	}
	if strings.ContainsAny(tok, " \r\n\t") {
		return ErrInvalidInput
	}
	return nil
}

// NewClient builds a store-scoped FDGClient with decrypted merchant credentials.
func (p *FirstDeliveryGroupProvider) NewClient(cfg ProviderClientConfig) (Client, error) {
	if err := p.ValidateCredentials(cfg.Credentials); err != nil {
		return nil, err
	}
	return NewFDGClient(FDGClientOptions{
		BaseURL: p.baseURL,
		Token:   cfg.Credentials["api_token"],
		HTTP:    p.hc,
	})
}
