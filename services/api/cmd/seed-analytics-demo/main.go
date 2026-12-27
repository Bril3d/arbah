// Command seed-analytics-demo idempotently populates realistic development-only
// order, payment, and inventory-alert data for the local PULSE demo store so the
// merchant analytics dashboard can be inspected with real PostgreSQL aggregates.
// It refuses to run when APP_ENV=production.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/config"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "seed-analytics-demo failed: %v\n", err)
		os.Exit(1)
	}
}

func shaHex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

type seedOrderSpec struct {
	orderNumber string
	daysAgo     int
	hourUTC     int
	status      string
	payStatus   string
	productIdx  int
	qty         int
	discount    float64
	shipping    float64
	refunded    float64
}

func run() error {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("APP_ENV")), "production") {
		return fmt.Errorf("refusing to seed demo analytics data in production")
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	dbURL := strings.TrimSpace(os.Getenv("MIGRATION_DATABASE_URL"))
	if dbURL == "" {
		dbURL = cfg.Database.URL
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	db, err := database.New(ctx, database.Config{
		URL: dbURL, MaxConns: 4, MinConns: 1,
		MaxConnLifetime: 10 * time.Minute, MaxConnIdleTime: 5 * time.Minute, HealthCheckPeriod: 30 * time.Second,
	})
	if err != nil {
		return err
	}
	defer db.Close()

	// Locate the PULSE demo store created by seed-pulse-demo.
	var tenantID, storeID, currency string
	err = db.Pool().QueryRow(ctx, `
		SELECT s.tenant_id::text, s.id::text, s.currency_code
		FROM public.stores s
		JOIN public.tenants t ON t.id = s.tenant_id
		WHERE t.slug = 'pulse-demo'
		LIMIT 1
	`).Scan(&tenantID, &storeID, &currency)
	if err != nil {
		return fmt.Errorf("pulse-demo store not found (run seed-pulse-demo first): %w", err)
	}

	type prodRow struct {
		id        string
		variantID *string
		name      string
		sku       string
		price     float64
	}
	rows, err := db.Pool().Query(ctx, `
		SELECT
			p.id::text,
			pv.id::text,
			p.name,
			COALESCE(pv.sku, p.sku, 'DEMO-SKU'),
			COALESCE(pv.price, p.price, 99.00)::float8
		FROM public.products p
		LEFT JOIN LATERAL (
			SELECT id, sku, price FROM public.product_variants
			WHERE product_id = p.id AND store_id = p.store_id AND status = 'active'
			ORDER BY sku ASC LIMIT 1
		) pv ON TRUE
		WHERE p.store_id = $1::uuid AND p.status = 'active'
		ORDER BY p.name ASC
		LIMIT 10
	`, storeID)
	if err != nil {
		return err
	}
	var products []prodRow
	for rows.Next() {
		var p prodRow
		if err := rows.Scan(&p.id, &p.variantID, &p.name, &p.sku, &p.price); err != nil {
			rows.Close()
			return err
		}
		products = append(products, p)
	}
	rows.Close()
	if len(products) == 0 {
		return fmt.Errorf("no active products found in pulse-demo store")
	}

	// Covers current 30d window, previous 30d window, empty gaps, paid COD, pending COD, partial refund, and cancelled orders.
	specs := []seedOrderSpec{
		// Previous period (32–52 days ago) for realistic comparison metrics
		{"DEMO-AN-001", 52, 11, "delivered", "paid", 0, 1, 0, 8, 0},
		{"DEMO-AN-002", 48, 15, "delivered", "paid", 1, 2, 10, 8, 0},
		{"DEMO-AN-003", 41, 10, "delivered", "paid", 2, 1, 0, 8, 0},
		{"DEMO-AN-004", 36, 17, "cancelled", "unpaid", 3, 1, 0, 0, 0},
		{"DEMO-AN-005", 33, 12, "delivered", "paid", 0, 1, 0, 8, 0},
		// Current 30-day window (intentionally leaving empty days for zero-filled chart testing!)
		{"DEMO-AN-006", 26, 9, "delivered", "paid", 0, 2, 20, 8, 0},
		{"DEMO-AN-007", 24, 14, "delivered", "paid", 1, 1, 0, 8, 0},
		{"DEMO-AN-008", 21, 16, "delivered", "partially_refunded", 2, 2, 0, 8, 30},
		{"DEMO-AN-009", 18, 10, "shipped", "pending", 3, 1, 0, 8, 0},
		{"DEMO-AN-010", 14, 13, "delivered", "paid", 4, 2, 15, 8, 0},
		{"DEMO-AN-011", 11, 18, "cancelled", "unpaid", 1, 1, 0, 0, 0},
		{"DEMO-AN-012", 8, 11, "delivered", "paid", 0, 1, 0, 8, 0},
		{"DEMO-AN-013", 6, 15, "confirmed", "pending", 5, 2, 0, 8, 0},
		{"DEMO-AN-014", 4, 9, "delivered", "paid", 2, 1, 0, 8, 0},
		{"DEMO-AN-015", 3, 19, "processing", "pending", 6, 1, 0, 8, 0},
		{"DEMO-AN-016", 2, 12, "pending", "pending", 0, 1, 0, 8, 0},
		{"DEMO-AN-017", 1, 16, "confirmed", "paid", 1, 2, 20, 8, 0},
		{"DEMO-AN-018", 0, 10, "pending", "pending", 3, 1, 0, 8, 0},
	}

	now := time.Now().UTC()
	inserted := 0
	for _, sp := range specs {
		prod := products[sp.productIdx%len(products)]
		createdAt := time.Date(now.Year(), now.Month(), now.Day(), sp.hourUTC, 15, 0, 0, time.UTC).AddDate(0, 0, -sp.daysAgo)
		if createdAt.After(now) {
			createdAt = now.Add(-15 * time.Minute)
		}
		subtotal := prod.price * float64(sp.qty)
		grand := subtotal - sp.discount + sp.shipping
		if grand < 0 {
			grand = 0
		}

		err := db.WithTenantTx(ctx, database.TenantContext{TenantID: tenantID, StoreID: storeID}, func(ctx context.Context, tx pgx.Tx) error {
			var existingID string
			if err := tx.QueryRow(ctx, `SELECT id::text FROM public.orders WHERE store_id = $1::uuid AND order_number = $2`, storeID, sp.orderNumber).Scan(&existingID); err == nil {
				return nil // Already seeded
			}

			var cartID string
			if err := tx.QueryRow(ctx, `
				INSERT INTO public.carts (tenant_id, store_id, token_hash, status, currency_code, expires_at, created_at, updated_at)
				VALUES ($1::uuid, $2::uuid, $3, 'converted', $4, $5, $6, $6)
				RETURNING id::text
			`, tenantID, storeID, shaHex("seed-cart-"+sp.orderNumber), currency, createdAt.Add(24*time.Hour), createdAt).Scan(&cartID); err != nil {
				return err
			}

			var orderID string
			if err := tx.QueryRow(ctx, `
				INSERT INTO public.orders (
					tenant_id, store_id, cart_id, order_number, customer_name, customer_email, customer_phone,
					currency_code, subtotal, discount_total, tax_total, shipping_total, grand_total,
					order_status, payment_status, fulfillment_status, guest_access_token_hash, created_at, updated_at
				) VALUES (
					$1::uuid, $2::uuid, $3::uuid, $4, $5, $6, '+21620000000',
					$7, $8::numeric, $9::numeric, 0, $10::numeric, $11::numeric,
					$12, $13, CASE WHEN $12 IN ('shipped','delivered') THEN 'fulfilled' ELSE 'unfulfilled' END,
					$14, $15, $15
				) RETURNING id::text
			`, tenantID, storeID, cartID, sp.orderNumber,
				"Demo Customer "+sp.orderNumber[len(sp.orderNumber)-3:],
				strings.ToLower(sp.orderNumber)+"@demo.pulse.local",
				currency,
				fmt.Sprintf("%.2f", subtotal),
				fmt.Sprintf("%.2f", sp.discount),
				fmt.Sprintf("%.2f", sp.shipping),
				fmt.Sprintf("%.2f", grand),
				sp.status, sp.payStatus,
				shaHex("seed-guest-"+sp.orderNumber),
				createdAt,
			).Scan(&orderID); err != nil {
				return err
			}

			if _, err := tx.Exec(ctx, `
				INSERT INTO public.order_items (
					tenant_id, store_id, order_id, product_id, variant_id, product_name, sku,
					unit_price, currency_code, quantity, line_subtotal, discount_amount, created_at
				) VALUES (
					$1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, $6, $7,
					$8::numeric, $9, $10, $11::numeric, $12::numeric, $13
				)
			`, tenantID, storeID, orderID, prod.id, prod.variantID, prod.name, prod.sku,
				fmt.Sprintf("%.2f", prod.price), currency, sp.qty,
				fmt.Sprintf("%.2f", subtotal), fmt.Sprintf("%.2f", sp.discount), createdAt,
			); err != nil {
				return err
			}

			if _, err := tx.Exec(ctx, `
				INSERT INTO public.order_status_history (
					tenant_id, store_id, order_id, actor_type, event_type, new_order_status, created_at
				) VALUES ($1::uuid, $2::uuid, $3::uuid, 'customer', 'created', $4, $5)
			`, tenantID, storeID, orderID, sp.status, createdAt); err != nil {
				return err
			}

			if sp.status != "cancelled" {
				pStatus := "pending"
				var collectedAt *time.Time
				switch sp.payStatus {
				case "paid":
					pStatus = "paid"
					ct := createdAt.Add(3 * time.Hour)
					collectedAt = &ct
				case "partially_refunded":
					pStatus = "partially_refunded"
					ct := createdAt.Add(3 * time.Hour)
					collectedAt = &ct
				}
				var payID string
				if err := tx.QueryRow(ctx, `
					INSERT INTO public.payments (
						tenant_id, store_id, order_id, provider, payment_method, amount, refunded_amount,
						currency_code, status, collected_at, created_at, updated_at
					) VALUES (
						$1::uuid, $2::uuid, $3::uuid, 'cod', 'cod', $4::numeric, $5::numeric,
						$6, $7, $8, $9, $9
					) RETURNING id::text
				`, tenantID, storeID, orderID, fmt.Sprintf("%.2f", grand), fmt.Sprintf("%.2f", sp.refunded), currency, pStatus, collectedAt, createdAt).Scan(&payID); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO public.payment_events (tenant_id, store_id, payment_id, event_type, created_at)
					VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5)
				`, tenantID, storeID, payID, pStatus, createdAt); err != nil {
					return err
				}
			}

			inserted++
			return nil
		})
		if err != nil {
			return fmt.Errorf("seed order %s: %w", sp.orderNumber, err)
		}
	}

	fmt.Printf("seed-analytics-demo: inserted %d new demo orders for PULSE store (%s)\n", inserted, storeID)
	return nil
}
