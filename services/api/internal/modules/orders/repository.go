package orders

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/cart"
	"github.com/Bril3d/arbah/services/api/internal/modules/catalog"
	"github.com/Bril3d/arbah/services/api/internal/modules/pricing"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const orderSelectCols = `id::text, tenant_id::text, store_id::text, cart_id::text, order_number,
	customer_name, customer_email, customer_phone, currency_code,
	subtotal::text, discount_total::text, tax_total::text, shipping_total::text, grand_total::text,
	tax_inclusive, shipping_method_id::text, shipping_method_name, discount_snapshot, tax_snapshot,
	order_status, payment_status, fulfillment_status, refund_required,
	customer_note, tracking_number, shipping_carrier, fulfillment_note, created_at, updated_at`

// Repository defines RLS-scoped order persistence, transactional inventory reservation,
// and lifecycle history operations.
type Repository interface {
	CreateOrderFromCart(
		ctx context.Context,
		tc database.TenantContext,
		cartTokenHash string,
		idempKeyHash, idempReqHash string,
		guestAccessTokenHash string,
		input sanitizedCreateOrderInput,
		now time.Time,
	) (Order, bool, error)
	GetPublicOrderByNumberAndToken(ctx context.Context, tc database.TenantContext, orderNumber, guestTokenHash string) (Order, error)

	ListOrders(ctx context.Context, sc middleware.StoreContext, filter OrderFilter) ([]Order, PageMeta, error)
	GetOrderByID(ctx context.Context, sc middleware.StoreContext, orderID string) (Order, error)
	ListOrderHistory(ctx context.Context, sc middleware.StoreContext, orderID string) ([]OrderStatusEvent, error)
	UpdateOrderStatus(
		ctx context.Context,
		sc middleware.StoreContext,
		orderID string,
		nextOrderStatus *OrderStatus,
		nextFulfillment *FulfillmentStatus,
		tracking *string,
		clearTracking bool,
		carrier *string,
		clearCarrier bool,
		note *string,
		reason string,
	) (Order, OrderStatus, error)
	CancelOrder(ctx context.Context, sc middleware.StoreContext, orderID, reason string) (Order, OrderStatus, error)
}

// CheckoutPaymentHook integrates optional atomic payment initiation during order creation
// and uncollected payment cancellation without creating a circular dependency on payments.
type CheckoutPaymentHook interface {
	InitiateCheckoutPaymentInTx(ctx context.Context, tx pgx.Tx, tenantID, storeID, orderID, orderNumber, methodType, amount, currency string, now time.Time) (PaymentStatus, error)
	HandleOrderCancelledInTx(ctx context.Context, tx pgx.Tx, tenantID, storeID, orderID, userID string) error
}

// CheckoutPricingHook integrates centralized server-side pricing evaluation, discount
// redemption tracking, and cancellation release inside checkout & cancellation transactions.
type CheckoutPricingHook interface {
	HasEnabledShippingZonesInTx(ctx context.Context, tx pgx.Tx) (bool, error)
	EvaluateInTx(ctx context.Context, tx pgx.Tx, req pricing.EvaluateRequest, lockDiscountsForOrder bool) (pricing.PriceBreakdown, error)
	RecordOrderDiscountRedemptionsInTx(ctx context.Context, tx pgx.Tx, tenantID, storeID, orderID, customerEmail string, applied []pricing.AppliedDiscountSnapshot) error
	ReleaseOrderDiscountRedemptionsInTx(ctx context.Context, tx pgx.Tx, orderID string) error
}

// RepoOption customizes PostgresRepository construction.
type RepoOption func(*PostgresRepository)

// WithPaymentHook attaches a CheckoutPaymentHook for atomic checkout payment creation & cancellation sync.
func WithPaymentHook(hook CheckoutPaymentHook) RepoOption {
	return func(r *PostgresRepository) {
		r.paymentHook = hook
	}
}

// WithPricingHook attaches a CheckoutPricingHook for server-side shipping/tax/discount calculations.
func WithPricingHook(hook CheckoutPricingHook) RepoOption {
	return func(r *PostgresRepository) {
		r.pricingHook = hook
	}
}

// PostgresRepository implements Repository using transaction-local PostgreSQL RLS.
type PostgresRepository struct {
	db          *database.DB
	paymentHook CheckoutPaymentHook
	pricingHook CheckoutPricingHook
}

// NewPostgresRepository constructs an orders PostgresRepository.
func NewPostgresRepository(db *database.DB, opts ...RepoOption) (*PostgresRepository, error) {
	if db == nil {
		return nil, errors.New("orders: database must not be nil")
	}
	repo := &PostgresRepository{db: db}
	for _, opt := range opts {
		if opt != nil {
			opt(repo)
		}
	}
	return repo, nil
}

// CreateOrderFromCart atomically validates a guest cart, revalidates catalog/pricing/stock,
// reserves tracked inventory, creates immutable order/item/address snapshots, and converts the cart.
func (r *PostgresRepository) CreateOrderFromCart(
	ctx context.Context,
	tc database.TenantContext,
	cartTokenHash string,
	idempKeyHash, idempReqHash string,
	guestAccessTokenHash string,
	input sanitizedCreateOrderInput,
	now time.Time,
) (Order, bool, error) {
	var out Order
	var replayed bool

	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		if idempKeyHash != "" {
			var existingID, existingReqHash string
			err := tx.QueryRow(ctx, `
				SELECT id::text, idempotency_request_hash
				FROM public.orders
				WHERE store_id = $1::uuid AND idempotency_key_hash = $2
				FOR UPDATE`,
				tc.StoreID, idempKeyHash,
			).Scan(&existingID, &existingReqHash)
			if err == nil {
				if existingReqHash != idempReqHash {
					return ErrIdempotencyConflict
				}
				loaded, err := loadOrderFullLocked(ctx, tx, existingID)
				if err != nil {
					return err
				}
				out = loaded
				replayed = true
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}

		var storeCurrency string
		if err := tx.QueryRow(ctx, `
			SELECT currency_code
			FROM public.stores
			WHERE id = $1::uuid AND status = 'active'
			FOR SHARE`,
			tc.StoreID,
		).Scan(&storeCurrency); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		storeCurrency = strings.TrimSpace(storeCurrency)

		var cartID, cartStatus string
		var cartExpiresAt time.Time
		var cartDiscountCode, cartEstShipMethodID *string
		if err := tx.QueryRow(ctx, `
			SELECT id::text, status, expires_at, applied_discount_code, estimated_shipping_method_id::text
			FROM public.carts
			WHERE token_hash = $1
			FOR UPDATE`,
			cartTokenHash,
		).Scan(&cartID, &cartStatus, &cartExpiresAt, &cartDiscountCode, &cartEstShipMethodID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrCartRequired
			}
			return err
		}
		if cartStatus == string(cart.CartStatusConverted) {
			return fmt.Errorf("%w: cart has already been converted to an order", ErrConflict)
		}
		if cartStatus != string(cart.CartStatusActive) || !cartExpiresAt.After(now) {
			return ErrCartRequired
		}

		type cartLine struct {
			ID        string
			ProductID string
			VariantID *string
			Quantity  int
		}
		rows, err := tx.Query(ctx, `
			SELECT id::text, product_id::text, variant_id::text, quantity
			FROM public.cart_items
			WHERE cart_id = $1::uuid
			ORDER BY product_id ASC, variant_id ASC NULLS FIRST, id ASC`,
			cartID,
		)
		if err != nil {
			return err
		}
		var cartLines []cartLine
		for rows.Next() {
			var cl cartLine
			if err := rows.Scan(&cl.ID, &cl.ProductID, &cl.VariantID, &cl.Quantity); err != nil {
				rows.Close()
				return err
			}
			cartLines = append(cartLines, cl)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()

		if len(cartLines) == 0 {
			return ErrEmptyCart
		}

		type preparedLine struct {
			CartLineID         string
			ProductID          string
			VariantID          *string
			ProductName        string
			SKU                string
			VariantDescription string
			VariantOptionsJSON []byte
			UnitPrice          string
			CurrencyCode       string
			Quantity           int
			LineSubtotal       string
			WeightGrams        *int
			CategoryIDs        []string
			DiscountAmount     string
			TaxRatePercent     string
			TaxAmount          string
			InventoryItemID    string
			TrackInventory     bool
			AllowNegative      bool
			StockBefore        int
			ReservedBefore     int
			AvailBefore        int
		}

		prepared := make([]preparedLine, 0, len(cartLines))
		var subtotalMinor int64

		for _, cl := range cartLines {
			var pName, pStatus, pType, pCur string
			var pSKU, pPrice *string
			var pWeight *int
			var pCats []string
			if err := tx.QueryRow(ctx, `
				SELECT name, status, product_type, sku, price::text, currency_code, weight_grams,
				       ARRAY(SELECT pc.category_id::text FROM public.product_categories pc WHERE pc.product_id = public.products.id ORDER BY pc.category_id)
				FROM public.products
				WHERE id = $1::uuid`,
				cl.ProductID,
			).Scan(&pName, &pStatus, &pType, &pSKU, &pPrice, &pCur, &pWeight, &pCats); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return fmt.Errorf("%w: one or more cart items are no longer available", ErrConflict)
				}
				return err
			}
			if pStatus != string(catalog.ProductStatusActive) {
				return fmt.Errorf("%w: product %q is no longer available", ErrConflict, pName)
			}

			var sku, rawPrice, itemCur, varDesc string
			var varOptsJSON []byte
			lineWeight := pWeight

			switch catalog.ProductType(pType) {
			case catalog.ProductTypeSimple:
				if cl.VariantID != nil || pSKU == nil || pPrice == nil {
					return fmt.Errorf("%w: invalid product configuration for %q", ErrConflict, pName)
				}
				sku = *pSKU
				rawPrice = *pPrice
				itemCur = strings.TrimSpace(pCur)
			case catalog.ProductTypeVariable:
				if cl.VariantID == nil {
					return fmt.Errorf("%w: variant selection required for %q", ErrConflict, pName)
				}
				var vSKU, vPrice, vCur, vStatus string
				var vWeight *int
				var rawOpts []byte
				if err := tx.QueryRow(ctx, `
					SELECT sku, price::text, currency_code, weight_grams, status, options
					FROM public.product_variants
					WHERE id = $1::uuid AND product_id = $2::uuid`,
					*cl.VariantID, cl.ProductID,
				).Scan(&vSKU, &vPrice, &vCur, &vWeight, &vStatus, &rawOpts); err != nil {
					if errors.Is(err, pgx.ErrNoRows) {
						return fmt.Errorf("%w: selected variant for %q is no longer available", ErrConflict, pName)
					}
					return err
				}
				if vStatus != string(catalog.VariantStatusActive) {
					return fmt.Errorf("%w: selected variant for %q is no longer available", ErrConflict, pName)
				}
				var optsMap map[string]string
				if err := json.Unmarshal(rawOpts, &optsMap); err != nil {
					return err
				}
				sku = vSKU
				rawPrice = vPrice
				itemCur = strings.TrimSpace(vCur)
				if vWeight != nil {
					lineWeight = vWeight
				}
				varOptsJSON = rawOpts
				varDesc = FormatVariantDescription(optsMap)
			default:
				return fmt.Errorf("%w: unsupported product type", ErrConflict)
			}

			if !strings.EqualFold(itemCur, storeCurrency) {
				return fmt.Errorf("%w: item currency mismatch with store currency", ErrConflict)
			}

			unitPriceStr, unitMinor, err := catalog.ParseDecimalPrice(rawPrice, "unit_price")
			if err != nil {
				return err
			}
			qty := int64(cl.Quantity)
			if qty <= 0 || (unitMinor > 0 && qty > math.MaxInt64/unitMinor) {
				return fmt.Errorf("%w: line subtotal exceeds bounds", ErrInvalidInput)
			}
			lineMinor := unitMinor * qty
			if lineMinor > math.MaxInt64-subtotalMinor {
				return fmt.Errorf("%w: order subtotal exceeds bounds", ErrInvalidInput)
			}
			subtotalMinor += lineMinor
			lineSubtotalStr, err := cart.FormatMinorUnits(lineMinor)
			if err != nil {
				return err
			}

			var invID string
			invErr := tx.QueryRow(ctx, `
				SELECT id::text
				FROM public.inventory_items
				WHERE product_id = $1::uuid
				  AND variant_id IS NOT DISTINCT FROM $2::uuid`,
				cl.ProductID, cl.VariantID,
			).Scan(&invID)
			if invErr != nil {
				if errors.Is(invErr, pgx.ErrNoRows) {
					return fmt.Errorf("%w: inventory missing for %q", ErrInsufficientStock, pName)
				}
				return invErr
			}

			prepared = append(prepared, preparedLine{
				CartLineID:         cl.ID,
				ProductID:          cl.ProductID,
				VariantID:          cl.VariantID,
				ProductName:        pName,
				SKU:                sku,
				VariantDescription: varDesc,
				VariantOptionsJSON: varOptsJSON,
				UnitPrice:          unitPriceStr,
				CurrencyCode:       storeCurrency,
				Quantity:           cl.Quantity,
				LineSubtotal:       lineSubtotalStr,
				WeightGrams:        lineWeight,
				CategoryIDs:        pCats,
				DiscountAmount:     "0.00",
				TaxRatePercent:     "0.0000",
				TaxAmount:          "0.00",
				InventoryItemID:    invID,
			})
		}

		// Canonical lock order (AUD-013): lock all inventory_items together in ascending ID order.
		// Honors allow_negative per item (AUD-018) and captures stock/reserved snapshots (AUD-019).
		type invSnapshot struct {
			track    bool
			allowNeg bool
			stock    int
			reserved int
			avail    int
		}
		invIDs := make([]string, 0, len(prepared))
		seenInv := make(map[string]struct{}, len(prepared))
		for _, pl := range prepared {
			if _, ok := seenInv[pl.InventoryItemID]; !ok {
				seenInv[pl.InventoryItemID] = struct{}{}
				invIDs = append(invIDs, pl.InventoryItemID)
			}
		}
		invByID := make(map[string]invSnapshot, len(invIDs))
		if len(invIDs) > 0 {
			invRows, err := tx.Query(ctx, `
				SELECT id::text, track_inventory, allow_negative, stock_quantity, reserved_quantity, available_quantity
				FROM public.inventory_items
				WHERE id = ANY($1::uuid[])
				ORDER BY id ASC
				FOR UPDATE`, invIDs)
			if err != nil {
				return err
			}
			for invRows.Next() {
				var id string
				var snap invSnapshot
				if err := invRows.Scan(&id, &snap.track, &snap.allowNeg, &snap.stock, &snap.reserved, &snap.avail); err != nil {
					invRows.Close()
					return err
				}
				invByID[id] = snap
			}
			if err := invRows.Err(); err != nil {
				invRows.Close()
				return err
			}
			invRows.Close()
		}
		for i := range prepared {
			snap, ok := invByID[prepared[i].InventoryItemID]
			if !ok {
				return fmt.Errorf("%w: inventory missing for %q", ErrInsufficientStock, prepared[i].ProductName)
			}
			if snap.track && !snap.allowNeg && prepared[i].Quantity > snap.avail {
				return fmt.Errorf("%w: insufficient stock for %q (requested %d, available %d)", ErrInsufficientStock, prepared[i].ProductName, prepared[i].Quantity, snap.avail)
			}
			prepared[i].TrackInventory = snap.track
			prepared[i].AllowNegative = snap.allowNeg
			prepared[i].StockBefore = snap.stock
			prepared[i].ReservedBefore = snap.reserved
			prepared[i].AvailBefore = snap.avail
		}

		subtotalStr, err := cart.FormatMinorUnits(subtotalMinor)
		if err != nil {
			return err
		}

		discountTotalStr := "0.00"
		taxTotalStr := "0.00"
		shippingTotalStr := "0.00"
		grandTotalStr := subtotalStr
		taxInclusive := false
		var shipMethodID *string
		var shipMethodName string
		var appliedDiscounts []pricing.AppliedDiscountSnapshot
		var appliedTaxes []pricing.AppliedTaxSnapshot

		if r.pricingHook != nil {
			effectiveDiscountCode := input.DiscountCode
			if effectiveDiscountCode == nil && cartDiscountCode != nil {
				effectiveDiscountCode = cartDiscountCode
			}
			effectiveShipMethodID := input.ShippingMethodID
			if effectiveShipMethodID == nil && cartEstShipMethodID != nil {
				effectiveShipMethodID = cartEstShipMethodID
			}

			hasZones, err := r.pricingHook.HasEnabledShippingZonesInTx(ctx, tx)
			if err != nil {
				return err
			}

			pLines := make([]pricing.LineItemInput, 0, len(prepared))
			for _, pl := range prepared {
				pLines = append(pLines, pricing.LineItemInput{
					ItemID:      pl.CartLineID,
					ProductID:   pl.ProductID,
					VariantID:   pl.VariantID,
					CategoryIDs: pl.CategoryIDs,
					UnitPrice:   pl.UnitPrice,
					Quantity:    pl.Quantity,
					WeightGrams: pl.WeightGrams,
				})
			}

			pb, err := r.pricingHook.EvaluateInTx(ctx, tx, pricing.EvaluateRequest{
				StoreID:      tc.StoreID,
				CurrencyCode: storeCurrency,
				Lines:        pLines,
				Destination: &pricing.Destination{
					CountryCode: input.ShippingAddress.CountryCode,
					RegionCode:  input.ShippingAddress.StateRegion,
					PostalCode:  input.ShippingAddress.PostalCode,
				},
				ShippingMethodID: effectiveShipMethodID,
				DiscountCode:     effectiveDiscountCode,
				CustomerEmail:    input.CustomerEmail,
				RequireShipping:  effectiveShipMethodID != nil || hasZones,
				Now:              now,
			}, true)
			if err != nil {
				return mapOrderPricingErr(err)
			}

			subtotalStr = pb.ProductSubtotal
			discountTotalStr = pb.DiscountTotal
			taxTotalStr = pb.TaxTotal
			shippingTotalStr = pb.ShippingTotal
			grandTotalStr = pb.GrandTotal
			taxInclusive = pb.TaxInclusive
			shipMethodID = pb.ShippingMethodID
			shipMethodName = pb.ShippingMethodName
			appliedDiscounts = pb.AppliedDiscounts
			appliedTaxes = pb.AppliedTaxes

			lineMap := make(map[string]pricing.LineBreakdown, len(pb.Lines))
			for _, lb := range pb.Lines {
				lineMap[lb.ItemID] = lb
			}
			for i := range prepared {
				if lb, ok := lineMap[prepared[i].CartLineID]; ok {
					prepared[i].DiscountAmount = lb.DiscountAmount
					prepared[i].TaxRatePercent = lb.TaxRatePercent
					prepared[i].TaxAmount = lb.TaxAmount
				}
			}
		}

		discSnapJSON, err := json.Marshal(nonNilDiscounts(appliedDiscounts))
		if err != nil {
			return err
		}
		taxSnapJSON, err := json.Marshal(nonNilTaxes(appliedTaxes))
		if err != nil {
			return err
		}

		var seq int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO public.store_order_sequences (tenant_id, store_id, next_number)
			VALUES ($1::uuid, $2::uuid, 1)
			ON CONFLICT (store_id)
			DO UPDATE SET next_number = public.store_order_sequences.next_number + 1
			RETURNING next_number`,
			tc.TenantID, tc.StoreID,
		).Scan(&seq); err != nil {
			return err
		}
		orderNumber := fmt.Sprintf("ORD-%06d", seq)

		var keyHashPtr, reqHashPtr *string
		if idempKeyHash != "" {
			keyHashPtr = &idempKeyHash
			reqHashPtr = &idempReqHash
		}

		orderRec, err := scanOrderHeader(tx.QueryRow(ctx, `
			INSERT INTO public.orders (
				tenant_id, store_id, cart_id, idempotency_key_hash, idempotency_request_hash,
				order_number, customer_name, customer_email, customer_phone, currency_code,
				subtotal, discount_total, tax_total, shipping_total, grand_total,
				tax_inclusive, shipping_method_id, shipping_method_name, discount_snapshot, tax_snapshot,
				order_status, payment_status, fulfillment_status, refund_required,
				customer_note, guest_access_token_hash, created_at, updated_at
			)
			VALUES (
				$1::uuid, $2::uuid, $3::uuid, $4, $5,
				$6, $7, $8, $9, $10,
				$11::numeric(12,2), $12::numeric(12,2), $13::numeric(12,2), $14::numeric(12,2), $15::numeric(12,2),
				$16, $17::uuid, $18, $19::jsonb, $20::jsonb,
				'pending', 'unpaid', 'unfulfilled', FALSE,
				$21, $22, $23, $23
			)
			RETURNING `+orderSelectCols,
			tc.TenantID, tc.StoreID, cartID, keyHashPtr, reqHashPtr,
			orderNumber, input.CustomerName, input.CustomerEmail, input.CustomerPhone, storeCurrency,
			subtotalStr, discountTotalStr, taxTotalStr, shippingTotalStr, grandTotalStr,
			taxInclusive, shipMethodID, shipMethodName, discSnapJSON, taxSnapJSON,
			input.CustomerNote, guestAccessTokenHash, now,
		))
		if err != nil {
			return mapOrderPGError(err)
		}

		if r.pricingHook != nil && len(appliedDiscounts) > 0 {
			if err := r.pricingHook.RecordOrderDiscountRedemptionsInTx(
				ctx, tx, tc.TenantID, tc.StoreID, orderRec.ID, input.CustomerEmail, appliedDiscounts,
			); err != nil {
				return mapOrderPricingErr(err)
			}
		}

		if input.PaymentMethod != "" {
			if r.paymentHook == nil {
				return fmt.Errorf("%w: payment method %q is not supported", ErrConflict, input.PaymentMethod)
			}
			payStatus, err := r.paymentHook.InitiateCheckoutPaymentInTx(
				ctx, tx, tc.TenantID, tc.StoreID, orderRec.ID, orderRec.OrderNumber,
				input.PaymentMethod, orderRec.GrandTotal, storeCurrency, now,
			)
			if err != nil {
				return err
			}
			if payStatus != "" && payStatus != orderRec.PaymentStatus {
				if _, err := tx.Exec(ctx, `
					UPDATE public.orders SET payment_status = $2, updated_at = $3 WHERE id = $1::uuid`,
					orderRec.ID, string(payStatus), now,
				); err != nil {
					return err
				}
				orderRec.PaymentStatus = payStatus
			}
		}

		for _, addr := range []OrderAddress{input.ShippingAddress, input.BillingAddress} {
			if _, err := tx.Exec(ctx, `
				INSERT INTO public.order_addresses (
					tenant_id, store_id, order_id, address_type, full_name, phone,
					line1, line2, city, state_region, postal_code, country_code, instructions, created_at
				)
				VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
				tc.TenantID, tc.StoreID, orderRec.ID, addr.AddressType, addr.FullName, addr.Phone,
				addr.Line1, addr.Line2, addr.City, addr.StateRegion, addr.PostalCode, addr.CountryCode, addr.Instructions, now,
			); err != nil {
				return err
			}
		}

		items := make([]OrderItem, 0, len(prepared))
		for _, pl := range prepared {
			var optsArg any
			if len(pl.VariantOptionsJSON) > 0 {
				optsArg = pl.VariantOptionsJSON
			}

			var oi OrderItem
			var rawOpts []byte
			if err := tx.QueryRow(ctx, `
				INSERT INTO public.order_items (
					tenant_id, store_id, order_id, product_id, variant_id,
					product_name, sku, variant_description, variant_options, image_url,
					unit_price, currency_code, quantity, line_subtotal,
					discount_amount, tax_rate_percent, tax_amount, created_at
				)
				VALUES (
					$1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid,
					$6, $7, $8, $9::jsonb, NULL,
					$10::numeric(12,2), $11, $12, $13::numeric(12,2),
					$14::numeric(12,2), $15::numeric(7,4), $16::numeric(12,2), $17
				)
				RETURNING id::text, product_id::text, variant_id::text, product_name, sku,
				          variant_description, variant_options, image_url,
				          unit_price::text, currency_code, quantity, line_subtotal::text,
				          discount_amount::text, tax_rate_percent::text, tax_amount::text, created_at`,
				tc.TenantID, tc.StoreID, orderRec.ID, pl.ProductID, pl.VariantID,
				pl.ProductName, pl.SKU, pl.VariantDescription, optsArg,
				pl.UnitPrice, pl.CurrencyCode, pl.Quantity, pl.LineSubtotal,
				pl.DiscountAmount, pl.TaxRatePercent, pl.TaxAmount, now,
			).Scan(
				&oi.ID, &oi.ProductID, &oi.VariantID, &oi.ProductName, &oi.SKU,
				&oi.VariantDescription, &rawOpts, &oi.ImageURL,
				&oi.UnitPrice, &oi.CurrencyCode, &oi.Quantity, &oi.LineSubtotal,
				&oi.DiscountAmount, &oi.TaxRatePercent, &oi.TaxAmount, &oi.CreatedAt,
			); err != nil {
				return err
			}
			oi.CurrencyCode = strings.TrimSpace(oi.CurrencyCode)
			if len(rawOpts) > 0 {
				if err := json.Unmarshal(rawOpts, &oi.VariantOptions); err != nil {
					return err
				}
			}
			items = append(items, oi)

			if pl.TrackInventory {
				var reservedAfter int
				if err := tx.QueryRow(ctx, `
					UPDATE public.inventory_items
					SET reserved_quantity = reserved_quantity + $2, updated_at = $3
					WHERE id = $1::uuid
					RETURNING reserved_quantity`,
					pl.InventoryItemID, pl.Quantity, now,
				).Scan(&reservedAfter); err != nil {
					return mapOrderPGError(err)
				}

				if _, err := tx.Exec(ctx, `
					INSERT INTO public.inventory_reservations (
						tenant_id, store_id, order_id, order_item_id, inventory_item_id,
						product_id, variant_id, quantity, status, reserved_at
					)
					VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, $6::uuid, $7::uuid, $8, 'reserved', $9)`,
					tc.TenantID, tc.StoreID, orderRec.ID, oi.ID, pl.InventoryItemID,
					pl.ProductID, pl.VariantID, pl.Quantity, now,
				); err != nil {
					return mapOrderPGError(err)
				}

				// AUD-019: quantity_before/after strictly track stock_quantity; reserved_before/after track reserved_quantity.
				if _, err := tx.Exec(ctx, `
					INSERT INTO public.inventory_movements (
						tenant_id, store_id, inventory_item_id, product_id, variant_id,
						delta, quantity_before, quantity_after, reserved_before, reserved_after,
						movement_type, order_id, reason, performed_by, created_at
					)
					VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, $6, $7, $7, $8, $9, 'reserve', $10::uuid, $11, NULL, $12)`,
					tc.TenantID, tc.StoreID, pl.InventoryItemID, pl.ProductID, pl.VariantID,
					-pl.Quantity, pl.StockBefore, pl.ReservedBefore, reservedAfter, orderRec.ID, "order_reserved:"+orderNumber, now,
				); err != nil {
					return err
				}
			}
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO public.order_status_history (
				tenant_id, store_id, order_id, actor_type, actor_user_id, event_type,
				previous_order_status, new_order_status, previous_fulfillment_status, new_fulfillment_status,
				reason, created_at
			)
			VALUES ($1::uuid, $2::uuid, $3::uuid, 'customer', NULL, 'order_created', NULL, 'pending', NULL, 'unfulfilled', '', $4)`,
			tc.TenantID, tc.StoreID, orderRec.ID, now,
		); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE public.carts
			SET status = 'converted', updated_at = $2
			WHERE id = $1::uuid`,
			cartID, now,
		); err != nil {
			return err
		}

		history, err := fetchOrderHistory(ctx, tx, orderRec.ID)
		if err != nil {
			return err
		}
		orderRec.Items = items
		orderRec.Addresses = []OrderAddress{input.ShippingAddress, input.BillingAddress}
		orderRec.History = history
		out = orderRec
		return nil
	})
	if err != nil {
		return Order{}, false, err
	}
	return out, replayed, nil
}

// GetPublicOrderByNumberAndToken looks up a store order requiring both exact order_number and hashed token.
// Returns generic ErrNotFound for any miss so arbitrary order numbers cannot be enumerated.
func (r *PostgresRepository) GetPublicOrderByNumberAndToken(
	ctx context.Context,
	tc database.TenantContext,
	orderNumber, guestTokenHash string,
) (Order, error) {
	var out Order
	err := r.db.WithTenantTx(ctx, tc, func(ctx context.Context, tx pgx.Tx) error {
		rec, err := scanOrderHeader(tx.QueryRow(ctx, `
			SELECT `+orderSelectCols+`
			FROM public.orders
			WHERE store_id = $1::uuid
			  AND order_number = $2
			  AND guest_access_token_hash = $3`,
			tc.StoreID, orderNumber, guestTokenHash,
		))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		full, err := hydrateOrder(ctx, tx, rec)
		if err != nil {
			return err
		}
		out = full
		return nil
	})
	if err != nil {
		return Order{}, err
	}
	return out, nil
}

// ListOrders returns paginated store-scoped orders filtered by status or search text.
func (r *PostgresRepository) ListOrders(ctx context.Context, sc middleware.StoreContext, filter OrderFilter) ([]Order, PageMeta, error) {
	var items []Order
	var total int

	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var ordStat, payStat, fulStat *string
		if filter.OrderStatus != "" {
			ordStat = &filter.OrderStatus
		}
		if filter.PaymentStatus != "" {
			payStat = &filter.PaymentStatus
		}
		if filter.FulfillmentStatus != "" {
			fulStat = &filter.FulfillmentStatus
		}
		searchPattern := likeSearchPattern(filter.Search)

		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM public.orders
			WHERE ($1::text IS NULL OR order_status = $1)
			  AND ($2::text IS NULL OR payment_status = $2)
			  AND ($3::text IS NULL OR fulfillment_status = $3)
			  AND ($4::text = '' OR order_number ILIKE $4 ESCAPE '\' OR customer_email ILIKE $4 ESCAPE '\' OR customer_name ILIKE $4 ESCAPE '\')`,
			ordStat, payStat, fulStat, searchPattern,
		).Scan(&total); err != nil {
			return err
		}

		offset := (filter.Page - 1) * filter.Limit
		rows, err := tx.Query(ctx, `
			SELECT `+orderSelectCols+`
			FROM public.orders
			WHERE ($1::text IS NULL OR order_status = $1)
			  AND ($2::text IS NULL OR payment_status = $2)
			  AND ($3::text IS NULL OR fulfillment_status = $3)
			  AND ($4::text = '' OR order_number ILIKE $4 ESCAPE '\' OR customer_email ILIKE $4 ESCAPE '\' OR customer_name ILIKE $4 ESCAPE '\')
			ORDER BY created_at DESC, id DESC
			LIMIT $5 OFFSET $6`,
			ordStat, payStat, fulStat, searchPattern, filter.Limit, offset,
		)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			rec, err := scanOrderHeader(rows)
			if err != nil {
				return err
			}
			items = append(items, rec)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, PageMeta{}, fmt.Errorf("orders: list orders: %w", err)
	}
	if items == nil {
		items = []Order{}
	}
	return items, PageMeta{Page: filter.Page, Limit: filter.Limit, Total: total}, nil
}

// GetOrderByID returns full store-scoped order details including items, addresses, and status history.
func (r *PostgresRepository) GetOrderByID(ctx context.Context, sc middleware.StoreContext, orderID string) (Order, error) {
	var out Order
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		loaded, err := loadOrderFullLocked(ctx, tx, orderID)
		if err != nil {
			return err
		}
		out = loaded
		return nil
	})
	if err != nil {
		return Order{}, err
	}
	return out, nil
}

// ListOrderHistory returns chronological status history events for orderID inside the authorized store.
func (r *PostgresRepository) ListOrderHistory(ctx context.Context, sc middleware.StoreContext, orderID string) ([]OrderStatusEvent, error) {
	var out []OrderStatusEvent
	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.orders WHERE id = $1::uuid)`, orderID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		history, err := fetchOrderHistory(ctx, tx, orderID)
		if err != nil {
			return err
		}
		out = history
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// UpdateOrderStatus updates operational order/fulfillment statuses and tracking details under row lock.
func (r *PostgresRepository) UpdateOrderStatus(
	ctx context.Context,
	sc middleware.StoreContext,
	orderID string,
	nextOrderStatus *OrderStatus,
	nextFulfillment *FulfillmentStatus,
	tracking *string,
	clearTracking bool,
	carrier *string,
	clearCarrier bool,
	note *string,
	reason string,
) (Order, OrderStatus, error) {
	var out Order
	var prevStatus OrderStatus

	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		current, err := lockOrderHeader(ctx, tx, orderID)
		if err != nil {
			return err
		}
		prevStatus = current.OrderStatus

		if IsTerminalOrderStatus(current.OrderStatus) {
			return fmt.Errorf("%w: order in terminal status %s cannot be modified", ErrInvalidTransition, current.OrderStatus)
		}

		targetStatus := current.OrderStatus
		if nextOrderStatus != nil {
			if err := ValidateOrderTransition(current.OrderStatus, *nextOrderStatus); err != nil {
				return err
			}
			targetStatus = *nextOrderStatus
		}

		targetFulfillment := current.FulfillmentStatus
		if nextFulfillment != nil {
			targetFulfillment = *nextFulfillment
		} else if targetStatus == OrderStatusDelivered && targetFulfillment == FulfillmentStatusUnfulfilled {
			targetFulfillment = FulfillmentStatusFulfilled
		}
		if err := ValidateFulfillmentForOrder(targetStatus, targetFulfillment); err != nil {
			return err
		}

		// AUD-016: Fulfill reserved inventory atomically when order is fulfilled, shipped, or delivered.
		if targetFulfillment == FulfillmentStatusFulfilled || targetStatus == OrderStatusShipped || targetStatus == OrderStatusDelivered {
			if err := fulfillReservationsForOrderLocked(ctx, tx, sc, current.ID, current.OrderNumber); err != nil {
				return err
			}
		}

		nextTracking := current.TrackingNumber
		if clearTracking {
			nextTracking = nil
		} else if tracking != nil {
			nextTracking = tracking
		}

		nextCarrier := current.ShippingCarrier
		if clearCarrier {
			nextCarrier = nil
		} else if carrier != nil {
			nextCarrier = carrier
		}

		nextNote := current.FulfillmentNote
		if note != nil {
			nextNote = *note
		}

		updated, err := scanOrderHeader(tx.QueryRow(ctx, `
			UPDATE public.orders
			SET order_status = $2,
			    fulfillment_status = $3,
			    tracking_number = $4,
			    shipping_carrier = $5,
			    fulfillment_note = $6,
			    updated_at = NOW()
			WHERE id = $1::uuid
			RETURNING `+orderSelectCols,
			current.ID, string(targetStatus), string(targetFulfillment), nextTracking, nextCarrier, nextNote,
		))
		if err != nil {
			return err
		}

		eventType := "fulfillment_updated"
		if targetStatus != current.OrderStatus {
			eventType = "status_changed"
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.order_status_history (
				tenant_id, store_id, order_id, actor_type, actor_user_id, event_type,
				previous_order_status, new_order_status, previous_fulfillment_status, new_fulfillment_status,
				reason, created_at
			)
			VALUES ($1::uuid, $2::uuid, $3::uuid, 'staff', $4::uuid, $5, $6, $7, $8, $9, $10, NOW())`,
			sc.TenantID, sc.StoreID, current.ID, sc.UserID, eventType,
			string(current.OrderStatus), string(targetStatus), string(current.FulfillmentStatus), string(targetFulfillment),
			reason,
		); err != nil {
			return err
		}

		full, err := hydrateOrder(ctx, tx, updated)
		if err != nil {
			return err
		}
		out = full
		return nil
	})
	if err != nil {
		return Order{}, "", err
	}
	return out, prevStatus, nil
}

// CancelOrder transitions an eligible order to cancelled, releases reserved inventory exactly once,
// marks refund_required when already paid (without fabricating refunds), and records history.
func (r *PostgresRepository) CancelOrder(ctx context.Context, sc middleware.StoreContext, orderID, reason string) (Order, OrderStatus, error) {
	var out Order
	var prevStatus OrderStatus

	err := r.db.WithTenantTx(ctx, toTenantContext(sc), func(ctx context.Context, tx pgx.Tx) error {
		current, err := lockOrderHeader(ctx, tx, orderID)
		if err != nil {
			return err
		}
		prevStatus = current.OrderStatus

		if !CanCancel(current.OrderStatus) {
			return fmt.Errorf("%w: order in status %s cannot be cancelled", ErrInvalidTransition, current.OrderStatus)
		}
		if current.FulfillmentStatus != FulfillmentStatusUnfulfilled {
			return fmt.Errorf("%w: cannot cancel an order that is %s", ErrInvalidTransition, current.FulfillmentStatus)
		}

		if err := releaseReservationsForOrderLocked(ctx, tx, sc, current.ID, current.OrderNumber); err != nil {
			return err
		}
		if r.paymentHook != nil {
			if err := r.paymentHook.HandleOrderCancelledInTx(ctx, tx, sc.TenantID, sc.StoreID, current.ID, sc.UserID); err != nil {
				return err
			}
		}
		if r.pricingHook != nil {
			if err := r.pricingHook.ReleaseOrderDiscountRedemptionsInTx(ctx, tx, current.ID); err != nil {
				return err
			}
		}

		refundReq := current.RefundRequired ||
			current.PaymentStatus == PaymentStatusPaid ||
			current.PaymentStatus == PaymentStatusPartiallyRefunded

		updated, err := scanOrderHeader(tx.QueryRow(ctx, `
			UPDATE public.orders
			SET order_status = 'cancelled',
			    fulfillment_status = 'unfulfilled',
			    refund_required = $2,
			    updated_at = NOW()
			WHERE id = $1::uuid
			RETURNING `+orderSelectCols,
			current.ID, refundReq,
		))
		if err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO public.order_status_history (
				tenant_id, store_id, order_id, actor_type, actor_user_id, event_type,
				previous_order_status, new_order_status, previous_fulfillment_status, new_fulfillment_status,
				reason, created_at
			)
			VALUES ($1::uuid, $2::uuid, $3::uuid, 'staff', $4::uuid, 'cancelled', $5, 'cancelled', $6, 'unfulfilled', $7, NOW())`,
			sc.TenantID, sc.StoreID, current.ID, sc.UserID,
			string(current.OrderStatus), string(current.FulfillmentStatus), reason,
		); err != nil {
			return err
		}

		full, err := hydrateOrder(ctx, tx, updated)
		if err != nil {
			return err
		}
		out = full
		return nil
	})
	if err != nil {
		return Order{}, "", err
	}
	return out, prevStatus, nil
}

func releaseReservationsForOrderLocked(
	ctx context.Context,
	tx pgx.Tx,
	sc middleware.StoreContext,
	orderID, orderNumber string,
) error {
	type resRow struct {
		ID              string
		InventoryItemID string
		ProductID       *string
		VariantID       *string
		Quantity        int
	}

	rows, err := tx.Query(ctx, `
		SELECT id::text, inventory_item_id::text, product_id::text, variant_id::text, quantity
		FROM public.inventory_reservations
		WHERE order_id = $1::uuid AND status = 'reserved'
		ORDER BY inventory_item_id ASC, id ASC
		FOR UPDATE`,
		orderID,
	)
	if err != nil {
		return err
	}
	var pending []resRow
	for rows.Next() {
		var r resRow
		if err := rows.Scan(&r.ID, &r.InventoryItemID, &r.ProductID, &r.VariantID, &r.Quantity); err != nil {
			rows.Close()
			return err
		}
		pending = append(pending, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for _, r := range pending {
		tag, err := tx.Exec(ctx, `
			UPDATE public.inventory_reservations
			SET status = 'released', released_at = NOW()
			WHERE id = $1::uuid AND status = 'reserved'`,
			r.ID,
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			continue
		}

		var stockBefore, reservedBefore int
		if err := tx.QueryRow(ctx, `
			SELECT stock_quantity, reserved_quantity
			FROM public.inventory_items
			WHERE id = $1::uuid
			FOR UPDATE`,
			r.InventoryItemID,
		).Scan(&stockBefore, &reservedBefore); err != nil {
			return err
		}

		var reservedAfter int
		if err := tx.QueryRow(ctx, `
			UPDATE public.inventory_items
			SET reserved_quantity = reserved_quantity - $2, updated_at = NOW()
			WHERE id = $1::uuid
			RETURNING reserved_quantity`,
			r.InventoryItemID, r.Quantity,
		).Scan(&reservedAfter); err != nil {
			return mapOrderPGError(err)
		}

		if r.ProductID != nil {
			// AUD-019: quantity_before/after strictly track stock_quantity; reserved_before/after track reserved_quantity.
			if _, err := tx.Exec(ctx, `
				INSERT INTO public.inventory_movements (
					tenant_id, store_id, inventory_item_id, product_id, variant_id,
					delta, quantity_before, quantity_after, reserved_before, reserved_after,
					movement_type, order_id, reason, performed_by, created_at
				)
				VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, $6, $7, $7, $8, $9, 'release', $10::uuid, $11, $12::uuid, NOW())`,
				sc.TenantID, sc.StoreID, r.InventoryItemID, *r.ProductID, r.VariantID,
				r.Quantity, stockBefore, reservedBefore, reservedAfter, orderID, "order_cancelled:"+orderNumber, sc.UserID,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

// fulfillReservationsForOrderLocked transitions reserved inventory rows to fulfilled atomically,
// decrementing both stock_quantity and reserved_quantity and writing immutable 'fulfill' movements
// (AUD-016 + AUD-019). Idempotent across repeated status updates.
func fulfillReservationsForOrderLocked(
	ctx context.Context,
	tx pgx.Tx,
	sc middleware.StoreContext,
	orderID, orderNumber string,
) error {
	type resRow struct {
		ID              string
		InventoryItemID string
		ProductID       *string
		VariantID       *string
		Quantity        int
	}

	rows, err := tx.Query(ctx, `
		SELECT id::text, inventory_item_id::text, product_id::text, variant_id::text, quantity
		FROM public.inventory_reservations
		WHERE order_id = $1::uuid AND status = 'reserved'
		ORDER BY inventory_item_id ASC, id ASC
		FOR UPDATE`,
		orderID,
	)
	if err != nil {
		return err
	}
	var pending []resRow
	for rows.Next() {
		var r resRow
		if err := rows.Scan(&r.ID, &r.InventoryItemID, &r.ProductID, &r.VariantID, &r.Quantity); err != nil {
			rows.Close()
			return err
		}
		pending = append(pending, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for _, r := range pending {
		tag, err := tx.Exec(ctx, `
			UPDATE public.inventory_reservations
			SET status = 'fulfilled', fulfilled_at = NOW()
			WHERE id = $1::uuid AND status = 'reserved'`,
			r.ID,
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			continue
		}

		var stockBefore, reservedBefore int
		if err := tx.QueryRow(ctx, `
			SELECT stock_quantity, reserved_quantity
			FROM public.inventory_items
			WHERE id = $1::uuid
			FOR UPDATE`,
			r.InventoryItemID,
		).Scan(&stockBefore, &reservedBefore); err != nil {
			return err
		}

		var stockAfter, reservedAfter int
		if err := tx.QueryRow(ctx, `
			UPDATE public.inventory_items
			SET stock_quantity = stock_quantity - $2,
			    reserved_quantity = reserved_quantity - $2,
			    updated_at = NOW()
			WHERE id = $1::uuid
			RETURNING stock_quantity, reserved_quantity`,
			r.InventoryItemID, r.Quantity,
		).Scan(&stockAfter, &reservedAfter); err != nil {
			return mapOrderPGError(err)
		}

		if r.ProductID != nil {
			if _, err := tx.Exec(ctx, `
				INSERT INTO public.inventory_movements (
					tenant_id, store_id, inventory_item_id, product_id, variant_id,
					delta, quantity_before, quantity_after, reserved_before, reserved_after,
					movement_type, order_id, reason, performed_by, created_at
				)
				VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, $6, $7, $8, $9, $10, 'fulfill', $11::uuid, $12, $13::uuid, NOW())`,
				sc.TenantID, sc.StoreID, r.InventoryItemID, *r.ProductID, r.VariantID,
				-r.Quantity, stockBefore, stockAfter, reservedBefore, reservedAfter, orderID, "order_fulfilled:"+orderNumber, sc.UserID,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func lockOrderHeader(ctx context.Context, tx pgx.Tx, orderID string) (Order, error) {
	rec, err := scanOrderHeader(tx.QueryRow(ctx, `
		SELECT `+orderSelectCols+`
		FROM public.orders
		WHERE id = $1::uuid
		FOR UPDATE`,
		orderID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Order{}, ErrNotFound
		}
		return Order{}, err
	}
	return rec, nil
}

func loadOrderFullLocked(ctx context.Context, tx pgx.Tx, orderID string) (Order, error) {
	rec, err := scanOrderHeader(tx.QueryRow(ctx, `
		SELECT `+orderSelectCols+`
		FROM public.orders
		WHERE id = $1::uuid`,
		orderID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Order{}, ErrNotFound
		}
		return Order{}, err
	}
	return hydrateOrder(ctx, tx, rec)
}

func hydrateOrder(ctx context.Context, tx pgx.Tx, rec Order) (Order, error) {
	items, err := fetchOrderItems(ctx, tx, rec.ID)
	if err != nil {
		return Order{}, err
	}
	addrs, err := fetchOrderAddresses(ctx, tx, rec.ID)
	if err != nil {
		return Order{}, err
	}
	hist, err := fetchOrderHistory(ctx, tx, rec.ID)
	if err != nil {
		return Order{}, err
	}
	rec.Items = items
	rec.Addresses = addrs
	rec.History = hist
	return rec, nil
}

func fetchOrderItems(ctx context.Context, tx pgx.Tx, orderID string) ([]OrderItem, error) {
	rows, err := tx.Query(ctx, `
		SELECT id::text, product_id::text, variant_id::text, product_name, sku,
		       variant_description, variant_options, image_url,
		       unit_price::text, currency_code, quantity, line_subtotal::text,
		       discount_amount::text, tax_rate_percent::text, tax_amount::text, created_at
		FROM public.order_items
		WHERE order_id = $1::uuid
		ORDER BY created_at ASC, sku ASC, id ASC`,
		orderID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []OrderItem
	for rows.Next() {
		var oi OrderItem
		var rawOpts []byte
		if err := rows.Scan(
			&oi.ID, &oi.ProductID, &oi.VariantID, &oi.ProductName, &oi.SKU,
			&oi.VariantDescription, &rawOpts, &oi.ImageURL,
			&oi.UnitPrice, &oi.CurrencyCode, &oi.Quantity, &oi.LineSubtotal,
			&oi.DiscountAmount, &oi.TaxRatePercent, &oi.TaxAmount, &oi.CreatedAt,
		); err != nil {
			return nil, err
		}
		oi.CurrencyCode = strings.TrimSpace(oi.CurrencyCode)
		if len(rawOpts) > 0 {
			if err := json.Unmarshal(rawOpts, &oi.VariantOptions); err != nil {
				return nil, err
			}
		}
		out = append(out, oi)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if out == nil {
		out = []OrderItem{}
	}
	return out, nil
}

func fetchOrderAddresses(ctx context.Context, tx pgx.Tx, orderID string) ([]OrderAddress, error) {
	rows, err := tx.Query(ctx, `
		SELECT address_type, full_name, phone, line1, line2, city, state_region, postal_code, country_code, instructions
		FROM public.order_addresses
		WHERE order_id = $1::uuid
		ORDER BY address_type DESC`,
		orderID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []OrderAddress
	for rows.Next() {
		var a OrderAddress
		if err := rows.Scan(
			&a.AddressType, &a.FullName, &a.Phone, &a.Line1, &a.Line2,
			&a.City, &a.StateRegion, &a.PostalCode, &a.CountryCode, &a.Instructions,
		); err != nil {
			return nil, err
		}
		a.CountryCode = strings.TrimSpace(a.CountryCode)
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if out == nil {
		out = []OrderAddress{}
	}
	return out, nil
}

func fetchOrderHistory(ctx context.Context, tx pgx.Tx, orderID string) ([]OrderStatusEvent, error) {
	rows, err := tx.Query(ctx, `
		SELECT id::text, actor_type, actor_user_id::text, event_type,
		       previous_order_status, new_order_status,
		       previous_fulfillment_status, new_fulfillment_status, reason, created_at
		FROM public.order_status_history
		WHERE order_id = $1::uuid
		ORDER BY created_at ASC, id ASC`,
		orderID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []OrderStatusEvent
	for rows.Next() {
		var ev OrderStatusEvent
		var actorType, newOrd string
		var prevOrd, prevFul, newFul *string
		if err := rows.Scan(
			&ev.ID, &actorType, &ev.ActorUserID, &ev.EventType,
			&prevOrd, &newOrd, &prevFul, &newFul, &ev.Reason, &ev.CreatedAt,
		); err != nil {
			return nil, err
		}
		ev.ActorType = ActorType(actorType)
		ev.NewOrderStatus = OrderStatus(newOrd)
		if prevOrd != nil {
			s := OrderStatus(*prevOrd)
			ev.PreviousOrderStatus = &s
		}
		if prevFul != nil {
			f := FulfillmentStatus(*prevFul)
			ev.PreviousFulfillmentStatus = &f
		}
		if newFul != nil {
			f := FulfillmentStatus(*newFul)
			ev.NewFulfillmentStatus = &f
		}
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if out == nil {
		out = []OrderStatusEvent{}
	}
	return out, nil
}

func scanOrderHeader(row pgx.Row) (Order, error) {
	var o Order
	var ordStatus, payStatus, fulStatus string
	var discSnapRaw, taxSnapRaw []byte
	err := row.Scan(
		&o.ID, &o.TenantID, &o.StoreID, &o.CartID, &o.OrderNumber,
		&o.CustomerName, &o.CustomerEmail, &o.CustomerPhone, &o.CurrencyCode,
		&o.Subtotal, &o.DiscountTotal, &o.TaxTotal, &o.ShippingTotal, &o.GrandTotal,
		&o.TaxInclusive, &o.ShippingMethodID, &o.ShippingMethodName, &discSnapRaw, &taxSnapRaw,
		&ordStatus, &payStatus, &fulStatus, &o.RefundRequired,
		&o.CustomerNote, &o.TrackingNumber, &o.ShippingCarrier, &o.FulfillmentNote,
		&o.CreatedAt, &o.UpdatedAt,
	)
	if err != nil {
		return Order{}, err
	}
	if len(discSnapRaw) > 0 {
		if err := json.Unmarshal(discSnapRaw, &o.AppliedDiscounts); err != nil {
			return Order{}, err
		}
	}
	if len(taxSnapRaw) > 0 {
		if err := json.Unmarshal(taxSnapRaw, &o.AppliedTaxes); err != nil {
			return Order{}, err
		}
	}
	o.OrderStatus = OrderStatus(ordStatus)
	o.PaymentStatus = PaymentStatus(payStatus)
	o.FulfillmentStatus = FulfillmentStatus(fulStatus)
	o.CurrencyCode = strings.TrimSpace(o.CurrencyCode)
	return o, nil
}

func nonNilDiscounts(in []pricing.AppliedDiscountSnapshot) []pricing.AppliedDiscountSnapshot {
	if in == nil {
		return []pricing.AppliedDiscountSnapshot{}
	}
	return in
}

func nonNilTaxes(in []pricing.AppliedTaxSnapshot) []pricing.AppliedTaxSnapshot {
	if in == nil {
		return []pricing.AppliedTaxSnapshot{}
	}
	return in
}

func mapOrderPricingErr(err error) error {
	switch {
	case errors.Is(err, pricing.ErrShippingUnavailable):
		return fmt.Errorf("%w: %v", ErrShippingUnavailable, err)
	case errors.Is(err, pricing.ErrMissingProductWeight):
		return fmt.Errorf("%w: %v", ErrMissingProductWeight, err)
	case errors.Is(err, pricing.ErrDiscountInvalid):
		return fmt.Errorf("%w: %v", ErrDiscountInvalid, err)
	case errors.Is(err, pricing.ErrDiscountUsageExceeded):
		return fmt.Errorf("%w: %v", ErrDiscountUsageExceeded, err)
	case errors.Is(err, pricing.ErrInvalidInput):
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	default:
		return err
	}
}

func toTenantContext(sc middleware.StoreContext) database.TenantContext {
	return database.TenantContext{
		TenantID: sc.TenantID,
		StoreID:  sc.StoreID,
		UserID:   sc.UserID,
	}
}

func likeSearchPattern(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + replacer.Replace(trimmed) + "%"
}

func mapOrderPGError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.Code {
	case "23505":
		switch pgErr.ConstraintName {
		case "orders_cart_unique":
			return fmt.Errorf("%w: cart has already been converted to an order", ErrConflict)
		case "orders_store_idempotency_unique":
			return fmt.Errorf("%w: concurrent duplicate order submission", ErrConflict)
		case "inventory_reservations_order_item_unique":
			return fmt.Errorf("%w: duplicate reservation detected", ErrConflict)
		}
		return fmt.Errorf("%w: duplicate order conflict", ErrConflict)
	case "23514":
		if pgErr.ConstraintName == "inventory_items_stock_bounds" {
			return fmt.Errorf("%w: insufficient available inventory", ErrInsufficientStock)
		}
	}
	return err
}
