// Command seed-pulse-demo idempotently seeds the development-only PULSE streetwear clothing
// ecommerce demo store and dedicated manual testing owner account.
//
// Safety guarantees:
//   - Hard-refuses to execute when APP_ENV indicates production or staging.
//   - Never modifies or deletes unrelated tenants, stores, or users (including MotoZone).
//   - Generates a random password hashed via Argon2id and writes it solely to a
//     gitignored local credentials file (mode 0600); never prints passwords to stdout.
package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/catalog"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/Bril3d/arbah/services/api/internal/modules/payments"
	"github.com/Bril3d/arbah/services/api/internal/modules/pricing"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/modules/tenants"
	"github.com/Bril3d/arbah/services/api/internal/modules/themes"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

const (
	demoPulseTenantSlug = "pulse-demo"
	demoPulseStoreSlug  = "pulse"
	demoPulseStoreName  = "PULSE"
	demoPulseDomain     = "pulse.localhost"
	demoCurrency        = "TND"
	demoTimeZone        = "Africa/Tunis"

	accountPulseOwner = "pulse.owner@arbah.test"
)

func main() {
	credsFile := flag.String("credentials-file", "tmp/pulse-demo-credentials.local", "local gitignored path where generated dev credentials are written")
	flag.Parse()

	if err := enforceDevEnvironment(); err != nil {
		fmt.Fprintf(os.Stderr, "REFUSED: %v\n", err)
		os.Exit(1)
	}

	appURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	migURL := strings.TrimSpace(os.Getenv("MIGRATION_DATABASE_URL"))
	if appURL == "" || migURL == "" {
		fmt.Fprintln(os.Stderr, "ERROR: DATABASE_URL and MIGRATION_DATABASE_URL are required")
		os.Exit(1)
	}
	if strings.Contains(strings.ToLower(appURL), "prod") || strings.Contains(strings.ToLower(migURL), "prod") {
		fmt.Fprintln(os.Stderr, "REFUSED: database URL appears to target a production environment")
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	appDB, err := database.New(ctx, database.Config{
		URL: appURL, MaxConns: 6, MinConns: 1,
		MaxConnLifetime: 15 * time.Minute, MaxConnIdleTime: 5 * time.Minute, HealthCheckPeriod: 30 * time.Second,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: connect DATABASE_URL: %v\n", err)
		os.Exit(1)
	}
	defer appDB.Close()

	ownerDB, err := database.New(ctx, database.Config{
		URL: migURL, MaxConns: 2, MinConns: 1,
		MaxConnLifetime: 15 * time.Minute, MaxConnIdleTime: 5 * time.Minute, HealthCheckPeriod: 30 * time.Second,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: connect MIGRATION_DATABASE_URL: %v\n", err)
		os.Exit(1)
	}
	defer ownerDB.Close()

	var rolSuper, rolBypass bool
	if err := appDB.Pool().QueryRow(ctx, `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&rolSuper, &rolBypass); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: verify runtime role: %v\n", err)
		os.Exit(1)
	}
	if rolSuper || rolBypass {
		fmt.Fprintln(os.Stderr, "REFUSED: DATABASE_URL must not use a superuser or BYPASSRLS role")
		os.Exit(1)
	}

	if err := runSeed(ctx, appDB, ownerDB, *credsFile); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: seed pulse-demo failed: %v\n", err)
		os.Exit(1)
	}
}

func enforceDevEnvironment() error {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	switch env {
	case "", "development", "dev", "local", "test":
		return nil
	default:
		return fmt.Errorf("seed-pulse-demo is disabled for APP_ENV=%q", env)
	}
}

func runSeed(ctx context.Context, appDB, ownerDB *database.DB, credsPath string) error {
	idRepo, _ := identity.NewPostgresRepository(appDB)
	idSvc, err := identity.NewService(idRepo, identity.NewPasswordHasher(nil), identity.ServiceConfig{
		SessionTTL: 24 * time.Hour, SessionActivityWindow: 5 * time.Minute,
	})
	if err != nil {
		return err
	}
	tenantsRepo, _ := tenants.NewPostgresRepository(appDB)
	tenantsSvc, _ := tenants.NewService(tenantsRepo)
	storesRepo, _ := stores.NewPostgresRepository(appDB)
	storesSvc, _ := stores.NewService(storesRepo, stores.NewNetDNSResolver(), stores.ServiceConfig{})
	catalogRepo, _ := catalog.NewPostgresRepository(appDB)
	catalogSvc, _ := catalog.NewService(catalogRepo, storesSvc)
	pricingRepo, _ := pricing.NewPostgresRepository(appDB)
	pricingSvc, _ := pricing.NewService(pricingRepo, storesSvc)
	paymentsRepo, _ := payments.NewPostgresRepository(appDB)
	paymentsReg, _ := payments.NewProviderRegistry(payments.NewCODProvider())
	paymentsSvc, _ := payments.NewService(paymentsRepo, storesSvc, paymentsReg)
	themesRepo, _ := themes.NewPostgresRepository(appDB)
	themesSvc, err := themes.NewService(themesRepo, storesSvc, themes.ServiceConfig{})
	if err != nil {
		return err
	}

	// 1. Ensure Pulse owner account exists.
	var ownerID string
	createdUser := false
	err = ownerDB.Pool().QueryRow(ctx, `SELECT id::text FROM public.users WHERE email = $1`, accountPulseOwner).Scan(&ownerID)
	if errors.Is(err, pgx.ErrNoRows) {
		pw, err := generateStrongPassword()
		if err != nil {
			return err
		}
		user, err := idSvc.Register(ctx, identity.RegisterInput{
			Email:    accountPulseOwner,
			Name:     "Pulse Store Owner",
			Password: pw,
		})
		if err != nil {
			return fmt.Errorf("register %s: %w", accountPulseOwner, err)
		}
		ownerID = user.ID
		createdUser = true
		if err := writeCredsFile(credsPath, accountPulseOwner, pw); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}

	// 2. Ensure Pulse tenant & store exist.
	var tenantID, storeID string
	err = ownerDB.Pool().QueryRow(ctx, `
		SELECT t.id::text, s.id::text
		FROM public.tenants t
		INNER JOIN public.stores s ON s.tenant_id = t.id
		WHERE t.slug = $1 AND s.slug = $2`,
		demoPulseTenantSlug, demoPulseStoreSlug,
	).Scan(&tenantID, &storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		res, err := tenantsSvc.Onboard(ctx, ownerID, tenants.OnboardInput{
			TenantName:   "Pulse Studio Tunisia",
			TenantSlug:   demoPulseTenantSlug,
			StoreName:    demoPulseStoreName,
			StoreSlug:    demoPulseStoreSlug,
			CurrencyCode: demoCurrency,
			TimeZone:     demoTimeZone,
		})
		if err != nil {
			return fmt.Errorf("onboard PULSE: %w", err)
		}
		tenantID = res.Tenant.ID
		storeID = res.Store.ID
	} else if err != nil {
		return err
	}

	ownerSC := middleware.StoreContext{
		TenantID: tenantID,
		StoreID:  storeID,
		UserID:   ownerID,
		Role:     string(identity.RoleOwner),
	}

	// 3. Register & verify local-only pulse.localhost domain.
	domains, err := storesSvc.ListDomains(ctx, ownerSC, storeID)
	if err != nil {
		return fmt.Errorf("list domains: %w", err)
	}
	var domainID string
	var domainVerified bool
	for _, d := range domains {
		if d.Domain == demoPulseDomain {
			domainID = d.ID
			domainVerified = d.VerificationStatus == "verified"
			break
		}
	}
	if domainID == "" {
		regRes, err := storesSvc.RegisterDomain(ctx, ownerSC, storeID, stores.RegisterDomainInput{
			Domain: demoPulseDomain,
		})
		if err != nil {
			return fmt.Errorf("register domain %s: %w", demoPulseDomain, err)
		}
		domainID = regRes.Domain.ID
	}
	if !domainVerified {
		if _, err := ownerDB.Pool().Exec(ctx, `
			UPDATE public.store_domains
			SET verification_status = 'verified', is_primary = TRUE, verified_at = NOW(), updated_at = NOW()
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid AND domain = $4`,
			domainID, tenantID, storeID, demoPulseDomain,
		); err != nil {
			return fmt.Errorf("verify local demo domain: %w", err)
		}
	}

	// 4. Categories (idempotent by slug).
	existingCats, err := catalogSvc.ListCategories(ctx, ownerSC, nil)
	if err != nil {
		return fmt.Errorf("list categories: %w", err)
	}
	catBySlug := map[string]string{}
	for _, c := range existingCats {
		catBySlug[c.Slug] = c.ID
	}
	createdCats := 0
	for _, c := range pulseDemoCategories {
		if _, ok := catBySlug[c.Slug]; ok {
			continue
		}
		isActive := true
		created, err := catalogSvc.CreateCategory(ctx, ownerSC, catalog.CreateCategoryInput{
			Name:        c.Name,
			Slug:        c.Slug,
			Description: c.Description,
			SortOrder:   c.SortOrder,
			IsActive:    &isActive,
		})
		if err != nil {
			return fmt.Errorf("create category %s: %w", c.Slug, err)
		}
		catBySlug[c.Slug] = created.ID
		createdCats++
	}

	// 5. Products & variants (idempotent by slug).
	existingProds, _, err := catalogSvc.ListProducts(ctx, ownerSC, catalog.ProductFilter{Page: 1, Limit: 100})
	if err != nil {
		return fmt.Errorf("list products: %w", err)
	}
	prodBySlug := map[string]bool{}
	for _, p := range existingProds {
		prodBySlug[p.Slug] = true
	}
	createdProds := 0
	createdVars := 0
	for _, p := range pulseDemoProducts {
		if prodBySlug[p.Slug] {
			continue
		}
		var catIDs []string
		if cid := catBySlug[p.CategorySlug]; cid != "" {
			catIDs = []string{cid}
		}
		brand := p.Brand
		track := true
		input := catalog.CreateProductInput{
			Name:             p.Name,
			Slug:             p.Slug,
			ShortDescription: p.ShortDescription,
			Description:      p.Description,
			Status:           string(catalog.ProductStatusActive),
			ProductType:      p.ProductType,
			Brand:            &brand,
			CategoryIDs:      catIDs,
			TrackInventory:   &track,
		}
		if p.ProductType == "simple" {
			sku := p.SKU
			price := p.Price
			w := p.WeightGrams
			input.SKU = &sku
			input.Price = &price
			input.InitialStock = p.Stock
			input.WeightGrams = &w
			if p.CompareAtPrice != "" {
				cp := p.CompareAtPrice
				input.CompareAtPrice = &cp
			}
		}
		prod, err := catalogSvc.CreateProduct(ctx, ownerSC, input)
		if err != nil {
			return fmt.Errorf("create product %s: %w", p.Slug, err)
		}
		createdProds++

		for _, v := range p.Variants {
			w := v.WeightGrams
			vInput := catalog.CreateVariantInput{
				SKU:            v.SKU,
				Price:          v.Price,
				WeightGrams:    &w,
				Status:         string(catalog.VariantStatusActive),
				Options:        v.Options,
				InitialStock:   v.Stock,
				TrackInventory: &track,
			}
			if v.CompareAtPrice != "" {
				cp := v.CompareAtPrice
				vInput.CompareAtPrice = &cp
			}
			if _, err := catalogSvc.CreateVariant(ctx, ownerSC, prod.ID, vInput); err != nil {
				return fmt.Errorf("create variant %s on %s: %w", v.SKU, p.Slug, err)
			}
			createdVars++
		}
	}

	// 6. Shipping zone & flat-rate delivery method for Tunisia (idempotent).
	zones, err := pricingSvc.ListShippingZones(ctx, ownerSC)
	if err != nil {
		return fmt.Errorf("list shipping zones: %w", err)
	}
	if len(zones) == 0 {
		enabled := true
		zone, err := pricingSvc.CreateShippingZone(ctx, ownerSC, pricing.CreateShippingZoneInput{
			Name:      "Tunisia National",
			Countries: []string{"TN"},
			Priority:  10,
			Enabled:   &enabled,
		})
		if err != nil {
			return fmt.Errorf("create shipping zone: %w", err)
		}
		if _, err := pricingSvc.CreateShippingMethod(ctx, ownerSC, pricing.CreateShippingMethodInput{
			ZoneID:      zone.ID,
			Name:        "Standard Courier Delivery",
			Description: "2–4 business days across Tunisia",
			MethodType:  pricing.MethodFlatRate,
			Price:       "8.00",
			Enabled:     &enabled,
			SortOrder:   1,
		}); err != nil {
			return fmt.Errorf("create shipping method: %w", err)
		}
	}

	// 7. Enable Cash on Delivery (idempotent).
	methods, err := paymentsSvc.ListPaymentMethods(ctx, ownerSC)
	if err != nil {
		return fmt.Errorf("list payment methods: %w", err)
	}
	hasCOD := false
	for _, m := range methods {
		if m.Provider == "cod" {
			hasCOD = true
			break
		}
	}
	if !hasCOD {
		if _, err := paymentsSvc.CreatePaymentMethod(ctx, ownerSC, payments.CreatePaymentMethodInput{
			Provider:    "cod",
			MethodType:  "cod",
			DisplayName: "Cash on Delivery",
			Enabled:     true,
			SortOrder:   1,
		}); err != nil {
			return fmt.Errorf("create COD payment method: %w", err)
		}
	}

	// 8. Save & publish Pulse Streetwear theme and activate it on the store.
	pulseDoc := themes.DefaultThemeConfig(themes.ThemeKeyPulse, demoPulseStoreName, nil)
	ann := "LIMITED DROP: CITY REBELS — LIVE NOW"
	pulseDoc.GlobalSettings.Branding.Announcement = &ann

	overview, err := themesSvc.GetStoreThemes(ctx, ownerSC, storeID)
	if err != nil {
		return fmt.Errorf("get store themes: %w", err)
	}
	rev := 0
	for _, cfg := range overview.Configs {
		if cfg.ThemeKey == themes.ThemeKeyPulse {
			rev = cfg.Revision
			break
		}
	}
	saved, err := themesSvc.SaveDraft(ctx, ownerSC, storeID, string(themes.ThemeKeyPulse), rev, pulseDoc)
	if err != nil {
		return fmt.Errorf("save pulse draft theme: %w", err)
	}
	pubRev := saved.Revision
	if _, _, err := themesSvc.PublishTheme(ctx, ownerSC, storeID, string(themes.ThemeKeyPulse), &pubRev, true); err != nil {
		return fmt.Errorf("publish pulse theme: %w", err)
	}

	fmt.Printf("PULSE clothing demo store seeded successfully.\n")
	fmt.Printf("  Tenant:      %s (%s)\n", demoPulseTenantSlug, tenantID)
	fmt.Printf("  Store:       %s (%s)\n", demoPulseStoreName, storeID)
	fmt.Printf("  Domain:      %s (verified, primary)\n", demoPulseDomain)
	fmt.Printf("  Theme:       pulse (published & active)\n")
	fmt.Printf("  Categories:  +%d created (%d total configured)\n", createdCats, len(pulseDemoCategories))
	fmt.Printf("  Products:    +%d created, +%d variants (%d total configured)\n", createdProds, createdVars, len(pulseDemoProducts))
	if createdUser {
		fmt.Printf("  Owner creds: written to %s (gitignored)\n", credsPath)
	} else {
		fmt.Printf("  Owner email: %s (already existed; password unchanged)\n", accountPulseOwner)
	}
	fmt.Printf("  Storefront:  http://%s:4321/\n", demoPulseDomain)
	return nil
}

func generateStrongPassword() (string, error) {
	b := make([]byte, 18)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func writeCredsFile(path, email, password string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	content := fmt.Sprintf("# Local development credentials for PULSE clothing demo store (DO NOT COMMIT)\nPULSE_OWNER_EMAIL=%s\nPULSE_OWNER_PASSWORD=%s\nPULSE_DOMAIN=%s\n",
		email, password, demoPulseDomain)
	return os.WriteFile(path, []byte(content), 0o600)
}
