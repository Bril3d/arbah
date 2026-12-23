package payments

import (
	"context"
	"fmt"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
)

// ProcessVerifiedWebhook provides the provider-neutral webhook verification and idempotent
// persistence boundary for future payment gateway integrations.
func (s *Service) ProcessVerifiedWebhook(
	ctx context.Context,
	tenantID, storeID, providerName string,
	payload []byte,
	headers map[string]string,
	webhookSecret string,
) (Payment, bool, error) {
	normTenantID, ok := stores.NormalizeUUID(tenantID)
	if !ok {
		return Payment{}, false, fmt.Errorf("%w: valid tenant_id is required", ErrInvalidInput)
	}
	normStoreID, ok := stores.NormalizeUUID(storeID)
	if !ok {
		return Payment{}, false, fmt.Errorf("%w: valid store_id is required", ErrInvalidInput)
	}

	provName := strings.ToLower(strings.TrimSpace(providerName))
	verifier, err := s.registry.GetWebhookVerifier(provName)
	if err != nil {
		return Payment{}, false, err
	}
	if err := verifier.VerifySignature(payload, headers, webhookSecret); err != nil {
		return Payment{}, false, fmt.Errorf("%w: %v", ErrInvalidSignature, err)
	}

	evt, err := verifier.ParseEvent(ctx, payload)
	if err != nil {
		return Payment{}, false, err
	}
	if _, ok := stores.NormalizeUUID(evt.PaymentID); !ok {
		return Payment{}, false, fmt.Errorf("%w: webhook event missing valid payment_id", ErrInvalidInput)
	}
	ref := strings.TrimSpace(evt.EventReference)
	if ref == "" || len(ref) > maxPaymentEventRefLen {
		return Payment{}, false, fmt.Errorf("%w: webhook event_reference must be 1-%d characters", ErrInvalidInput, maxPaymentEventRefLen)
	}
	evt.EventReference = ref

	normStatus, err := NormalizePaymentStatus(string(evt.Status))
	if err != nil {
		return Payment{}, false, err
	}
	evt.Status = normStatus

	if strings.TrimSpace(evt.EventType) == "" {
		evt.EventType = provName + ".webhook." + string(normStatus)
	}
	metaBytes, _, err := NormalizeSafeMetadataJSON(evt.Metadata, "metadata")
	if err != nil {
		return Payment{}, false, err
	}

	return s.repo.ProcessWebhookInTx(
		ctx,
		database.TenantContext{TenantID: normTenantID, StoreID: normStoreID},
		provName,
		evt,
		metaBytes,
	)
}
