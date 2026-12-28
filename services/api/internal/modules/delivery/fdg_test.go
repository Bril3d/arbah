package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFDGAllDocumentedStateCodesAndUnknownSafety(t *testing.T) {
	cases := []struct {
		code int
		want string
	}{
		{0, StatusPending},
		{1, StatusInTransit},
		{2, StatusDelivered},
		{3, StatusExchange},
		{5, StatusReturned},
		{6, StatusCancelled},
		{7, StatusReturned},
		{8, StatusException},
		{11, StatusReturned},
		{20, StatusException},
		{30, StatusReturned},
		{31, StatusReturned},
		{100, StatusPendingPickup},
		{101, StatusPendingPickup},
		{102, StatusPendingPickup},
		{103, StatusPickedUp},
		{104, StatusCancelled},
		{201, StatusReturned},
		{202, StatusReturned},
		{203, StatusReturned},
		{204, StatusException},
		// Undocumented / unknown codes must NEVER become delivered.
		{99, StatusUnknown},
		{999, StatusUnknown},
		{-1, StatusUnknown},
	}
	if len(cases) != 24 {
		t.Fatalf("expected 21 documented codes + 3 unknown probes")
	}
	for _, tc := range cases {
		got := mapFDGStateCode(tc.code, "")
		if got != tc.want {
			t.Errorf("mapFDGStateCode(%d) = %q, want %q", tc.code, got, tc.want)
		}
		if (tc.code == 99 || tc.code == 999 || tc.code == -1) && got == StatusDelivered {
			t.Fatalf("unknown state code %d MUST NEVER map to delivered", tc.code)
		}
	}

	labelCases := []struct {
		label string
		want  string
	}{
		{"En attente", StatusPending},
		{"En cours", StatusInTransit},
		{"Livré", StatusDelivered},
		{"Echange", StatusExchange},
		{"Retour expéditeur", StatusReturned},
		{"Supprimé", StatusCancelled},
		{"Demande d'enlèvement", StatusPendingPickup},
		{"Enlevé", StatusPickedUp},
		{"Au magasin", StatusException},
		{"Something totally unknown", StatusUnknown},
	}
	for _, tc := range labelCases {
		if got := mapFDGStateLabel(tc.label); got != tc.want {
			t.Errorf("mapFDGStateLabel(%q) = %q, want %q", tc.label, got, tc.want)
		}
	}

	// Unknown must never overwrite a known state; out-of-order regressions remain blocked.
	if CanAdvanceStatus(StatusPending, StatusUnknown) {
		t.Fatal("unknown status must not overwrite pending")
	}
	if CanAdvanceStatus(StatusDelivered, StatusInTransit) {
		t.Fatal("delivered must not regress to in_transit")
	}
	if !CanAdvanceStatus(StatusPending, StatusPendingPickup) {
		t.Fatal("pending must advance to pending_pickup")
	}
	if !CanAdvanceStatus(StatusPendingPickup, StatusCancelled) {
		t.Fatal("pending_pickup must remain cancellable")
	}
	if CanAdvanceStatus(StatusPickedUp, StatusCancelled) {
		t.Fatal("picked_up must not be cancellable")
	}
}

func TestFDGValidateDocumentURL(t *testing.T) {
	valid := []string{
		"",
		"https://www.firstdeliverygroup.com/print/label/12345.pdf",
		"https://www.firstdeliverygroup.com/api/v2/print?id=abc",
	}
	for _, raw := range valid {
		if _, err := ValidateFDGDocumentURL(raw); err != nil {
			t.Errorf("expected valid URL %q, got err %v", raw, err)
		}
	}

	invalid := []string{
		"http://www.firstdeliverygroup.com/print/123.pdf",
		"https://evil.example/print/123.pdf",
		"https://www.firstdeliverygroup.com.evil.example/print/123.pdf",
		"https://user:pass@www.firstdeliverygroup.com/print/123.pdf",
		"https://www.firstdeliverygroup.com:8443/print/123.pdf",
		"https://www.firstdeliverygroup.com/print/123.pdf?token=secret",
		"https://www.firstdeliverygroup.com/print/123.pdf?api_key=secret",
		"https://www.firstdeliverygroup.com/print/123.pdf?authorization=secret",
		"https://www.firstdeliverygroup.com/print/123.pdf?bearer=secret",
	}
	for _, raw := range invalid {
		if _, err := ValidateFDGDocumentURL(raw); !errors.Is(err, ErrProviderPermanent) {
			t.Errorf("expected invalid URL %q rejected with ErrProviderPermanent, got %v", raw, err)
		}
	}
}

func TestFDGAuthRedirectsErrorsAndSecretSafety(t *testing.T) {
	const secretToken = "fdg_live_super_secret_token_xyz"
	var redirectTargetHits atomic.Int32
	redirectTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectTargetHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer redirectTarget.Close()

	var mode atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+secretToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"bad token ` + secretToken + `"}`))
			return
		}
		if strings.Contains(r.URL.RawQuery, secretToken) {
			t.Fatalf("bearer token leaked in URL query: %s", r.URL.RawQuery)
		}
		switch mode.Load().(string) {
		case "401":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"isError":true,"message":"unauthorized ` + secretToken + `"}`))
		case "403":
			w.WriteHeader(http.StatusForbidden)
		case "429":
			w.Header().Set("Retry-After", "10")
			w.WriteHeader(http.StatusTooManyRequests)
		case "500":
			w.WriteHeader(http.StatusInternalServerError)
		case "redirect":
			http.Redirect(w, r, redirectTarget.URL, http.StatusFound)
		case "oversize":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(strings.Repeat("a", fdgMaxResponseSize+128)))
		case "timeout":
			time.Sleep(150 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	client, err := NewFDGClient(FDGClientOptions{BaseURL: srv.URL, Token: secretToken, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("NewFDGClient: %v", err)
	}
	timeoutClient, err := NewFDGClient(FDGClientOptions{BaseURL: srv.URL, Token: secretToken, Timeout: 60 * time.Millisecond})
	if err != nil {
		t.Fatalf("NewFDGClient timeout: %v", err)
	}

	checks := []struct {
		mode string
		want error
		cli  *FDGClient
	}{
		{"401", ErrProviderPermanent, client},
		{"403", ErrProviderPermanent, client},
		{"429", ErrProviderTransient, client},
		{"500", ErrProviderTransient, client},
		{"redirect", ErrProviderPermanent, client},
		{"oversize", ErrProviderPermanent, client},
		{"timeout", ErrProviderTransient, timeoutClient},
	}
	for _, tc := range checks {
		mode.Store(tc.mode)
		_, callErr := tc.cli.GetLocalities(context.Background())
		if !errors.Is(callErr, tc.want) {
			t.Errorf("mode=%s: got err=%v, want %v", tc.mode, callErr, tc.want)
		}
		if callErr != nil && strings.Contains(callErr.Error(), secretToken) {
			t.Fatalf("mode=%s: error leaked bearer token: %s", tc.mode, callErr.Error())
		}
	}
	if redirectTargetHits.Load() != 0 {
		t.Fatalf("redirect MUST NOT be followed (hit count=%d)", redirectTargetHits.Load())
	}
}

func TestFDGLocalitiesParsing(t *testing.T) {
	var body atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/localities" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(body.Load().(string)))
	}))
	defer srv.Close()

	client, _ := NewFDGClient(FDGClientOptions{BaseURL: srv.URL, Token: "valid_token_1234"})

	// 1. Top-level array.
	body.Store(`[{"locality_id":101,"locality_name":"La Marsa","delegation_name":"La Marsa","governorate_name":"Tunis"}]`)
	locs, err := client.GetLocalities(context.Background())
	if err != nil || len(locs) != 1 || locs[0].LocalityID != 101 || locs[0].GovernorateName != "Tunis" {
		t.Fatalf("array parse failed: locs=%+v err=%v", locs, err)
	}

	// 2. Envelope format.
	body.Store(`{"isError":false,"result":[{"locality_id":202,"locality_name":"Sfax Ville","delegation_name":"Sfax","governorate_name":"Sfax"}]}`)
	locs, err = client.GetLocalities(context.Background())
	if err != nil || len(locs) != 1 || locs[0].LocalityID != 202 {
		t.Fatalf("envelope parse failed: locs=%+v err=%v", locs, err)
	}

	// 3. Empty list rejected (must never wipe cache).
	body.Store(`[]`)
	if _, err := client.GetLocalities(context.Background()); !errors.Is(err, ErrProviderPermanent) {
		t.Fatalf("expected empty list rejected, got %v", err)
	}

	// 4. Malformed JSON rejected.
	body.Store(`{not-json`)
	if _, err := client.GetLocalities(context.Background()); !errors.Is(err, ErrProviderPermanent) {
		t.Fatalf("expected malformed JSON rejected, got %v", err)
	}

	// 5. TestConnection succeeds on valid dataset.
	body.Store(`[{"locality_id":101,"locality_name":"La Marsa","delegation_name":"La Marsa","governorate_name":"Tunis"}]`)
	res, err := client.TestConnection(context.Background())
	if err != nil || !res.OK {
		t.Fatalf("TestConnection failed: %+v %v", res, err)
	}
}

func TestFDGCreateShipmentPayloadBoundariesAndNoAutoRetry(t *testing.T) {
	var createCalls atomic.Int32
	var gotPayload map[string]any
	var returnLink atomic.Value
	returnLink.Store("https://www.firstdeliverygroup.com/print/BL123.pdf")
	var simulateTimeout atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/create" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		createCalls.Add(1)
		if simulateTimeout.Load() {
			time.Sleep(150 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&gotPayload); err != nil {
			t.Errorf("decode payload: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":  201,
			"isError": false,
			"result": map[string]any{
				"barCode": "FDG-998877",
				"link":    returnLink.Load().(string),
			},
		})
	}))
	defer srv.Close()

	client, _ := NewFDGClient(FDGClientOptions{BaseURL: srv.URL, Token: "valid_token_1234", Timeout: 60 * time.Millisecond})

	// Prepaid rejected before HTTP call.
	if _, err := client.CreateShipment(context.Background(), CreateShipmentRequest{
		IsCOD: false, CODAmount: "0.00", LocalityID: 101,
	}); !errors.Is(err, ErrOrderIneligible) {
		t.Fatalf("expected prepaid rejected with ErrOrderIneligible, got %v", err)
	}

	// Missing locality rejected before HTTP call.
	if _, err := client.CreateShipment(context.Background(), CreateShipmentRequest{
		IsCOD: true, CODAmount: "50.00", LocalityID: 0,
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected missing locality rejected, got %v", err)
	}

	// Above 999.00 DT ceiling rejected before HTTP call.
	if _, err := client.CreateShipment(context.Background(), CreateShipmentRequest{
		IsCOD: true, CODAmount: "999.01", LocalityID: 101,
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected >999.00 DT rejected, got %v", err)
	}
	if createCalls.Load() != 0 {
		t.Fatalf("validation failures must not hit carrier HTTP API (got %d calls)", createCalls.Load())
	}

	// Exact 999.00 DT accepted + full payload fields verified.
	res, err := client.CreateShipment(context.Background(), CreateShipmentRequest{
		OrderNumber:      "ORD-100",
		RecipientName:    "Youssef",
		RecipientPhone:   "+21655111222",
		SecondaryPhone:   "+21622333444",
		LocalityID:       101,
		StateRegion:      "Tunis",
		City:             "La Marsa",
		AddressLine1:     "12 Rue de la Plage",
		CurrencyCode:     "TND",
		IsCOD:            true,
		CODAmount:        "999.00",
		ItemsSummary:     "Helmet M x1",
		ItemCount:        1,
		PackageNotes:     "Call on arrival",
		IsFragile:        true,
		AllowOpenPackage: true,
		ExchangeCount:    1,
	})
	if err != nil {
		t.Fatalf("expected 999.00 DT accepted, got %v", err)
	}
	if res.TrackingNumber != "FDG-998877" || res.NormalizedStatus != StatusPending {
		t.Fatalf("unexpected create result: %+v", res)
	}
	if res.LabelURL != "https://www.firstdeliverygroup.com/print/BL123.pdf" {
		t.Fatalf("unexpected label URL: %q", res.LabelURL)
	}
	cliMap := gotPayload["Client"].(map[string]any)
	prodMap := gotPayload["Produit"].(map[string]any)
	if int(cliMap["locality_id"].(float64)) != 101 || cliMap["telephone2"] != "+21622333444" {
		t.Fatalf("unexpected Client payload: %+v", cliMap)
	}
	if prodMap["prix"].(float64) != 999 || prodMap["estFragile"] != "oui" || prodMap["ouvrirColis"] != "oui" || int(prodMap["nombreEchange"].(float64)) != 1 {
		t.Fatalf("unexpected Produit payload: %+v", prodMap)
	}

	// Exact 0.00 DT accepted + untrusted label link stripped cleanly.
	returnLink.Store("https://evil.example/steal?token=abc")
	res0, err := client.CreateShipment(context.Background(), CreateShipmentRequest{
		OrderNumber: "ORD-000", RecipientName: "A", RecipientPhone: "55000000",
		LocalityID: 101, City: "Tunis", AddressLine1: "Rue 1", IsCOD: true, CODAmount: "0.00",
	})
	if err != nil || res0.LabelURL != "" {
		t.Fatalf("expected 0.00 DT allowed with untrusted link stripped, got res=%+v err=%v", res0, err)
	}

	// Timeout returns ErrProviderTransient with strictly ONE attempt (no blind auto-retry!).
	before := createCalls.Load()
	simulateTimeout.Store(true)
	_, tErr := client.CreateShipment(context.Background(), CreateShipmentRequest{
		OrderNumber: "ORD-TO", RecipientName: "A", RecipientPhone: "55000000",
		LocalityID: 101, City: "Tunis", AddressLine1: "Rue 1", IsCOD: true, CODAmount: "100.00",
	})
	if !errors.Is(tErr, ErrProviderTransient) {
		t.Fatalf("expected ErrProviderTransient on timeout, got %v", tErr)
	}
	if createCalls.Load()-before != 1 {
		t.Fatalf("POST /create MUST NOT auto-retry on timeout (got %d calls)", createCalls.Load()-before)
	}
}

func TestFDGTrackFilterCancelAndPickup(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/etat":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			switch body["barCode"] {
			case "BC-NUM":
				_, _ = w.Write([]byte(`{"status":200,"isError":false,"result":{"barCode":"BC-NUM","state":2}}`))
			case "BC-UNK":
				_, _ = w.Write([]byte(`{"status":200,"isError":false,"result":{"barCode":"BC-UNK","state":999}}`))
			case "BC-LBL":
				_, _ = w.Write([]byte(`{"status":200,"isError":false,"result":{"barCode":"BC-LBL","state":"Livré"}}`))
			}
		case r.Method == http.MethodPost && r.URL.Path == "/filter":
			_, _ = w.Write([]byte(`{"status":200,"isError":false,"result":{"CurrentPage":1,"TotalPages":1,"TotalCount":1,"PageSize":20,"Items":[{"barCode":"BC-NUM","state":2}]}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/bulk-cancellation":
			var body struct {
				BarCodes []string `json:"barCodes"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.BarCodes[0] == "BC-OK" {
				_, _ = w.Write([]byte(`{"status":200,"isError":false,"result":["BC-OK"]}`))
			} else {
				// Partial / uncancelled barcode must NOT report success.
				_, _ = w.Write([]byte(`{"status":200,"isError":false,"result":[]}`))
			}
		case r.Method == http.MethodPost && r.URL.Path == "/pickup":
			_, _ = w.Write([]byte(`{"status":201,"isError":false,"message":"ok","result":{"pickup":"PK-77","link":"https://www.firstdeliverygroup.com/pickup/PK-77.pdf"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/request-print/PK-77":
			_, _ = w.Write([]byte(`{"status":200,"isError":false,"result":{"link":"https://www.firstdeliverygroup.com/pickup/PK-77-print.pdf"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/request-print/PK-EVIL":
			_, _ = w.Write([]byte(`{"status":200,"isError":false,"result":{"link":"https://evil.example/PK.pdf"}}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client, _ := NewFDGClient(FDGClientOptions{BaseURL: srv.URL, Token: "valid_token_1234"})

	// Track numeric code 2 -> delivered.
	snap, err := client.TrackShipment(context.Background(), "BC-NUM", "")
	if err != nil || snap.NormalizedStatus != StatusDelivered || snap.ProviderStateCode == nil || *snap.ProviderStateCode != 2 {
		t.Fatalf("track numeric failed: %+v %v", snap, err)
	}
	// Track unknown code 999 -> unknown (never delivered).
	snapU, err := client.TrackShipment(context.Background(), "BC-UNK", "")
	if err != nil || snapU.NormalizedStatus != StatusUnknown {
		t.Fatalf("track unknown failed: %+v %v", snapU, err)
	}
	// Track French label -> delivered.
	snapL, err := client.TrackShipment(context.Background(), "BC-LBL", "")
	if err != nil || snapL.NormalizedStatus != StatusDelivered {
		t.Fatalf("track label failed: %+v %v", snapL, err)
	}

	// Filter reconciliation.
	fr, err := client.FilterShipments(context.Background(), FDGFilterRequest{BarCode: "BC-NUM"})
	if err != nil || fr.TotalCount != 1 || len(fr.Items) != 1 || fr.Items[0].State != 2 {
		t.Fatalf("filter failed: %+v %v", fr, err)
	}

	// Cancellation pending vs rejected partial.
	if err := client.CancelShipment(context.Background(), "BC-OK", "customer request"); err != nil {
		t.Fatalf("expected BC-OK cancelled, got %v", err)
	}
	if err := client.CancelShipment(context.Background(), "BC-LOCKED", "too late"); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected non-cancelled barcode to return ErrConflict, got %v", err)
	}
	tooMany := make([]string, 101)
	if _, err := client.BulkCancel(context.Background(), tooMany); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected >100 barcodes rejected, got %v", err)
	}

	// Pickup batch & receipt validation.
	pk, err := client.RequestPickup(context.Background(), []string{"BC-1", "BC-2"})
	if err != nil || pk.ProviderPickupID != "PK-77" || pk.ReceiptURL != "https://www.firstdeliverygroup.com/pickup/PK-77.pdf" {
		t.Fatalf("pickup failed: %+v %v", pk, err)
	}
	printLink, err := client.RequestPickupPrint(context.Background(), "PK-77")
	if err != nil || printLink != "https://www.firstdeliverygroup.com/pickup/PK-77-print.pdf" {
		t.Fatalf("pickup print failed: %q %v", printLink, err)
	}
	if _, err := client.RequestPickupPrint(context.Background(), "PK-EVIL"); !errors.Is(err, ErrProviderPermanent) {
		t.Fatalf("expected untrusted pickup print URL rejected, got %v", err)
	}
}
