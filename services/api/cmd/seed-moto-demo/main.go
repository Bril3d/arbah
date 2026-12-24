// Command seed-moto-demo idempotently seeds (or explicitly resets) the development-only
// MotoZone motorcycle ecommerce demo store and dedicated manual testing accounts.
//
// Safety guarantees:
//   - Hard-refuses to execute when APP_ENV indicates production or staging.
//   - Never modifies or deletes unrelated tenants, stores, or users.
//   - Requires both -reset and -confirm-reset to wipe the demo tenants.
//   - Generates random passwords hashed via Argon2id and writes them solely to a
//     gitignored local credentials file (mode 0600); never commits or hardcodes passwords.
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
	demoPlatformTenantSlug = "arbah-platform-demo"
	demoPlatformStoreSlug  = "arbah-sandbox-store"
	demoMotoTenantSlug     = "motozone-demo"
	demoMotoStoreSlug      = "motozone"
	demoMotoStoreName      = "MotoZone"
	demoMotoDomain         = "motozone.localhost"
	demoCurrency           = "TND"
	demoTimeZone           = "Africa/Tunis"

	accountPlatformOwner = "owner@arbah.test"
	accountMotoOwner     = "moto.owner@arbah.test"
	accountMotoManager   = "moto.manager@arbah.test"
	accountMotoStaff     = "moto.staff@arbah.test"
)

func main() {
	resetFlag := flag.Bool("reset", false, "delete and recreate ONLY the moto-demo and arbah-platform-demo tenants")
	confirmReset := flag.Bool("confirm-reset", false, "required confirmation flag when using -reset")
	credsFile := flag.String("credentials-file", "tmp/moto-demo-credentials.local", "local gitignored path where generated dev credentials are written")
	flag.Parse()

	if err := enforceDevEnvironment(); err != nil {
		fmt.Fprintf(os.Stderr, "REFUSED: %v\n", err)
		os.Exit(1)
	}
	if *resetFlag && !*confirmReset {
		fmt.Fprintln(os.Stderr, "REFUSED: -reset requires explicit -confirm-reset flag to prevent accidental data loss")
		os.Exit(1)
	}

	appURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	migURL := strings.TrimSpace(os.Getenv("MIGRATION_DATABASE_URL"))
	if appURL == "" {
		fmt.Fprintln(os.Stderr, "ERROR: DATABASE_URL is required (must use restricted arbah_app runtime role)")
		os.Exit(1)
	}
	if migURL == "" {
		fmt.Fprintln(os.Stderr, "ERROR: MIGRATION_DATABASE_URL is required for local .localhost domain verification and explicit -reset")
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

	// Confirm runtime pool obeys RLS.
	var rolSuper, rolBypass bool
	if err := appDB.Pool().QueryRow(ctx, `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&rolSuper, &rolBypass); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: verify runtime role: %v\n", err)
		os.Exit(1)
	}
	if rolSuper || rolBypass {
		fmt.Fprintln(os.Stderr, "REFUSED: DATABASE_URL must not use a superuser or BYPASSRLS role")
		os.Exit(1)
	}

	if *resetFlag {
		if err := resetDemoTenants(ctx, ownerDB); err != nil {
			fmt.Fprintf(os.Stderr, "ERROR: reset demo tenants: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Reset complete: removed only moto-demo and arbah-platform-demo tenants and accounts.")
	}

	if err := runSeed(ctx, appDB, ownerDB, *credsFile, *resetFlag); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: seed moto-demo failed: %v\n", err)
		os.Exit(1)
	}
}

func enforceDevEnvironment() error {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	switch env {
	case "", "development", "dev", "local", "test":
		return nil
	default:
		return fmt.Errorf("seed-moto-demo is disabled for APP_ENV=%q (allowed: development, dev, local, test)", env)
	}
}

func resetDemoTenants(ctx context.Context, ownerDB *database.DB) error {
	tx, err := ownerDB.Pool().Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Delete ONLY explicitly named demo tenants and their cascaded records.
	for _, slug := range []string{demoMotoTenantSlug, demoPlatformTenantSlug} {
		var tid string
		err := tx.QueryRow(ctx, `SELECT id::text FROM public.tenants WHERE slug = $1`, slug).Scan(&tid)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM public.stores WHERE tenant_id = $1::uuid`, tid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM public.tenants WHERE id = $1::uuid`, tid); err != nil {
			return err
		}
	}

	for _, email := range []string{accountPlatformOwner, accountMotoOwner, accountMotoManager, accountMotoStaff} {
		if _, err := tx.Exec(ctx, `DELETE FROM public.users WHERE email = $1`, email); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func runSeed(ctx context.Context, appDB, ownerDB *database.DB, credsPath string, forceFreshCreds bool) error {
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

	// 1. Load or generate strong random dev passwords for our 4 dedicated accounts.
	accounts := []struct {
		Email string
		Name  string
		Role  string
		Desc  string
	}{
		{accountPlatformOwner, "Arbah Platform Owner", "owner (sandbox tenant)", "Tenant onboarding, store creation, store switching"},
		{accountMotoOwner, "MotoZone Owner", "owner (MotoZone)", "Full MotoZone administration including ownership actions"},
		{accountMotoManager, "MotoZone Manager", "admin (MotoZone)", "Store management excluding ownership-sensitive actions"},
		{accountMotoStaff, "MotoZone Staff", "staff (MotoZone)", "Restricted operational access (read + fulfillment/COD)"},
	}

	creds := map[string]string{}
	if !forceFreshCreds {
		creds = loadExistingCreds(credsPath)
	}
	newlyGenerated := false
	userIDs := map[string]string{}
	for _, acc := range accounts {
		var existingID string
		err := ownerDB.Pool().QueryRow(ctx, `SELECT id::text FROM public.users WHERE email = $1`, acc.Email).Scan(&existingID)
		if err == nil {
			userIDs[acc.Email] = existingID
			if creds[acc.Email] == "" {
				creds[acc.Email] = "(already existed — run with -reset -confirm-reset to rotate)"
			}
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		pw, err := generateStrongPassword()
		if err != nil {
			return err
		}
		user, err := idSvc.Register(ctx, identity.RegisterInput{
			Email:    acc.Email,
			Name:     acc.Name,
			Password: pw,
		})
		if err != nil {
			return fmt.Errorf("register %s: %w", acc.Email, err)
		}
		userIDs[acc.Email] = user.ID
		creds[acc.Email] = pw
		newlyGenerated = true
	}

	if newlyGenerated || forceFreshCreds {
		if err := writeCredsFile(credsPath, accounts, creds); err != nil {
			return err
		}
	}

	// 2. Ensure Platform Owner sandbox tenant exists (independent of MotoZone).
	var platTenantID string
	err = ownerDB.Pool().QueryRow(ctx, `SELECT id::text FROM public.tenants WHERE slug = $1`, demoPlatformTenantSlug).Scan(&platTenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		if _, err := tenantsSvc.Onboard(ctx, userIDs[accountPlatformOwner], tenants.OnboardInput{
			TenantName:   "Arbah Sandbox Org",
			TenantSlug:   demoPlatformTenantSlug,
			StoreName:    "Arbah Sandbox Store",
			StoreSlug:    demoPlatformStoreSlug,
			CurrencyCode: "USD",
			TimeZone:     "UTC",
		}); err != nil {
			return fmt.Errorf("onboard sandbox tenant: %w", err)
		}
	} else if err != nil {
		return err
	}

	// 3. Ensure MotoZone tenant & store exist.
	var motoTenantID, motoStoreID string
	err = ownerDB.Pool().QueryRow(ctx, `
		SELECT t.id::text, s.id::text
		FROM public.tenants t
		INNER JOIN public.stores s ON s.tenant_id = t.id
		WHERE t.slug = $1 AND s.slug = $2`,
		demoMotoTenantSlug, demoMotoStoreSlug,
	).Scan(&motoTenantID, &motoStoreID)
	if errors.Is(err, pgx.ErrNoRows) {
		res, err := tenantsSvc.Onboard(ctx, userIDs[accountMotoOwner], tenants.OnboardInput{
			TenantName:   "MotoZone Tunisia",
			TenantSlug:   demoMotoTenantSlug,
			StoreName:    demoMotoStoreName,
			StoreSlug:    demoMotoStoreSlug,
			CurrencyCode: demoCurrency,
			TimeZone:     demoTimeZone,
		})
		if err != nil {
			return fmt.Errorf("onboard MotoZone: %w", err)
		}
		motoTenantID = res.Tenant.ID
		motoStoreID = res.Store.ID
	} else if err != nil {
		return err
	}

	ownerSC := middleware.StoreContext{
		TenantID: motoTenantID,
		StoreID:  motoStoreID,
		UserID:   userIDs[accountMotoOwner],
		Role:     string(identity.RoleOwner),
	}

	// 4. Add manager (admin role) and staff memberships idempotently.
	existingMembers, err := storesSvc.ListMembers(ctx, ownerSC, motoStoreID)
	if err != nil {
		return fmt.Errorf("list members: %w", err)
	}
	memberEmails := map[string]bool{}
	for _, m := range existingMembers {
		memberEmails[strings.ToLower(m.Email)] = true
	}
	if !memberEmails[accountMotoManager] {
		if _, err := storesSvc.AddMember(ctx, ownerSC, motoStoreID, stores.AddMemberInput{
			Email: accountMotoManager, Role: string(identity.RoleAdmin),
		}); err != nil {
			return fmt.Errorf("add manager member: %w", err)
		}
	}
	if !memberEmails[accountMotoStaff] {
		if _, err := storesSvc.AddMember(ctx, ownerSC, motoStoreID, stores.AddMemberInput{
			Email: accountMotoStaff, Role: string(identity.RoleStaff),
		}); err != nil {
			return fmt.Errorf("add staff member: %w", err)
		}
	}

	// 5. Register & mark verified the local-only motozone.localhost domain.
	domains, err := storesSvc.ListDomains(ctx, ownerSC, motoStoreID)
	if err != nil {
		return fmt.Errorf("list domains: %w", err)
	}
	var domainID string
	var domainVerified bool
	for _, d := range domains {
		if d.Domain == demoMotoDomain {
			domainID = d.ID
			domainVerified = d.VerificationStatus == "verified"
			break
		}
	}
	if domainID == "" {
		regRes, err := storesSvc.RegisterDomain(ctx, ownerSC, motoStoreID, stores.RegisterDomainInput{
			Domain: demoMotoDomain,
		})
		if err != nil {
			return fmt.Errorf("register domain %s: %w", demoMotoDomain, err)
		}
		domainID = regRes.Domain.ID
	}
	if !domainVerified {
		// Local .localhost domains cannot serve public DNS TXT records; verify ONLY this dev demo domain.
		if _, err := ownerDB.Pool().Exec(ctx, `
			UPDATE public.store_domains
			SET verification_status = 'verified', is_primary = TRUE, verified_at = NOW(), updated_at = NOW()
			WHERE id = $1::uuid AND tenant_id = $2::uuid AND store_id = $3::uuid AND domain = $4`,
			domainID, motoTenantID, motoStoreID, demoMotoDomain,
		); err != nil {
			return fmt.Errorf("verify local demo domain: %w", err)
		}
	}

	// 6. Categories (idempotent by slug).
	existingCats, err := catalogSvc.ListCategories(ctx, ownerSC, nil)
	if err != nil {
		return fmt.Errorf("list categories: %w", err)
	}
	catBySlug := map[string]string{}
	for _, c := range existingCats {
		catBySlug[c.Slug] = c.ID
	}
	createdCats := 0
	for _, c := range motoDemoCategories {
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
		catBySlug[created.Slug] = created.ID
		createdCats++
	}

	// 7. Products + variants + initial inventory (idempotent by slug).
	existingProds, _, err := catalogSvc.ListProducts(ctx, ownerSC, catalog.ProductFilter{Page: 1, Limit: 100})
	if err != nil {
		return fmt.Errorf("list products: %w", err)
	}
	prodBySlug := map[string]catalog.Product{}
	for _, p := range existingProds {
		prodBySlug[p.Slug] = p
	}
	createdProds := 0
	createdVars := 0
	for _, sp := range motoDemoProducts {
		if _, exists := prodBySlug[sp.Slug]; exists {
			continue
		}
		catID := catBySlug[sp.CategorySlug]
		var catIDs []string
		if catID != "" {
			catIDs = []string{catID}
		}
		brand := sp.Brand
		track := true
		allowNeg := false

		in := catalog.CreateProductInput{
			Name:             sp.Name,
			Slug:             sp.Slug,
			Description:      sp.Description,
			ShortDescription: sp.ShortDescription,
			Status:           string(catalog.ProductStatusActive),
			ProductType:      sp.ProductType,
			Brand:            &brand,
			SEOTitle:         sp.SEOTitle,
			SEODescription:   sp.SEODescription,
			CategoryIDs:      catIDs,
			TrackInventory:   &track,
			AllowNegative:    &allowNeg,
		}
		if sp.ProductType == "simple" {
			sku := sp.SKU
			price := sp.Price
			w := sp.WeightGrams
			in.SKU = &sku
			in.Price = &price
			if sp.CompareAtPrice != "" {
				cp := sp.CompareAtPrice
				in.CompareAtPrice = &cp
			}
			in.WeightGrams = &w
			in.InitialStock = sp.Stock
		}

		created, err := catalogSvc.CreateProduct(ctx, ownerSC, in)
		if err != nil {
			return fmt.Errorf("create product %s: %w", sp.Slug, err)
		}
		createdProds++

		if sp.ProductType == "variable" {
			for _, sv := range sp.Variants {
				w := sv.WeightGrams
				vIn := catalog.CreateVariantInput{
					SKU:            sv.SKU,
					Price:          sv.Price,
					WeightGrams:    &w,
					Status:         string(catalog.VariantStatusActive),
					Options:        sv.Options,
					InitialStock:   sv.Stock,
					TrackInventory: &track,
					AllowNegative:  &allowNeg,
				}
				if sv.CompareAtPrice != "" {
					cp := sv.CompareAtPrice
					vIn.CompareAtPrice = &cp
				}
				if _, err := catalogSvc.CreateVariant(ctx, ownerSC, created.ID, vIn); err != nil {
					return fmt.Errorf("create variant %s for %s: %w", sv.SKU, sp.Slug, err)
				}
				createdVars++
			}
		}
	}

	// 8. Shipping zone & methods (Tunisia, TND), sample VAT rule, discount code MOTO10, and COD payment method.
	zones, err := pricingSvc.ListShippingZones(ctx, ownerSC)
	if err != nil {
		return fmt.Errorf("list shipping zones: %w", err)
	}
	if len(zones) == 0 {
		enabled := true
		zone, err := pricingSvc.CreateShippingZone(ctx, ownerSC, pricing.CreateShippingZoneInput{
			Name:      "Tunisia National Delivery",
			Countries: []string{"TN"},
			Priority:  10,
			Enabled:   &enabled,
		})
		if err != nil {
			return fmt.Errorf("create shipping zone: %w", err)
		}
		if _, err := pricingSvc.CreateShippingMethod(ctx, ownerSC, pricing.CreateShippingMethodInput{
			ZoneID:      zone.ID,
			Name:        "Standard Courier (24–72h)",
			Description: "Door-to-door courier delivery across Tunisia.",
			MethodType:  pricing.MethodFlatRate,
			Price:       "9.00",
			SortOrder:   1,
			Enabled:     &enabled,
		}); err != nil {
			return fmt.Errorf("create flat shipping method: %w", err)
		}
		if _, err := pricingSvc.CreateShippingMethod(ctx, ownerSC, pricing.CreateShippingMethodInput{
			ZoneID:      zone.ID,
			Name:        "Free Delivery over 300 TND",
			Description: "Complimentary standard shipping on qualifying parts and gear orders.",
			MethodType:  pricing.MethodMinOrderFree,
			Price:       "0.00",
			Conditions:  pricing.ShippingConditions{MinOrderAmount: "300.00", RequireMinimum: true},
			SortOrder:   2,
			Enabled:     &enabled,
		}); err != nil {
			return fmt.Errorf("create free shipping method: %w", err)
		}
	}

	taxes, err := pricingSvc.ListTaxRules(ctx, ownerSC)
	if err != nil {
		return fmt.Errorf("list tax rules: %w", err)
	}
	if len(taxes) == 0 {
		enabled := true
		if _, err := pricingSvc.CreateTaxRule(ctx, ownerSC, pricing.CreateTaxRuleInput{
			Name:        "TVA Sample (19%)",
			RatePercent: "19.0000",
			CountryCode: "TN",
			AppliesTo:   pricing.TaxAppliesAll,
			Priority:    1,
			Enabled:     &enabled,
		}); err != nil {
			return fmt.Errorf("create tax rule: %w", err)
		}
	}

	discounts, err := pricingSvc.ListDiscounts(ctx, ownerSC)
	if err != nil {
		return fmt.Errorf("list discounts: %w", err)
	}
	if len(discounts) == 0 {
		code := "MOTO10"
		minOrder := "150.00"
		active := true
		if _, err := pricingSvc.CreateDiscount(ctx, ownerSC, pricing.CreateDiscountInput{
			Code:           &code,
			Description:    "10% off orders over 150.00 TND",
			DiscountType:   pricing.DiscountPercentage,
			Value:          "10.00",
			MinOrderAmount: &minOrder,
			IsActive:       &active,
		}); err != nil {
			return fmt.Errorf("create MOTO10 discount: %w", err)
		}
	}

	methods, err := paymentsSvc.ListPaymentMethods(ctx, ownerSC)
	if err != nil {
		return fmt.Errorf("list payment methods: %w", err)
	}
	if len(methods) == 0 {
		if _, err := paymentsSvc.CreatePaymentMethod(ctx, ownerSC, payments.CreatePaymentMethodInput{
			Provider:      payments.ProviderCOD,
			MethodType:    payments.MethodTypeCOD,
			DisplayName:   "Cash on Delivery",
			Enabled:       true,
			Configuration: map[string]any{"instructions": "Pay cash to the courier upon delivery."},
			SortOrder:     1,
		}); err != nil {
			return fmt.Errorf("create COD payment method: %w", err)
		}
	}

	// 9. Configure & publish MotoZone's Moto theme idempotently (only when not yet customized/published).
	motoTheme, err := themesSvc.GetStoreTheme(ctx, ownerSC, motoStoreID, string(themes.ThemeKeyMoto))
	if err != nil {
		return fmt.Errorf("get moto theme: %w", err)
	}
	if motoTheme.Revision == 0 {
		doc := themes.DefaultThemeConfig(themes.ThemeKeyMoto, demoMotoStoreName, nil)
		announcement := "Free delivery over 300 TND across Tunisia · Use code MOTO10 for 10% off orders over 150 TND"
		doc.GlobalSettings.Branding.BrandName = demoMotoStoreName
		doc.GlobalSettings.Branding.Tagline = "Motorcycle, scooter parts, riding gear, and workshop essentials."
		doc.GlobalSettings.Branding.Announcement = &announcement
		doc.GlobalSettings.SEO.Title = "MotoZone — Motorcycle & Scooter Parts, Gear & Bikes"
		doc.GlobalSettings.SEO.Description = "Shop motorcycles, scooters, ECE helmets, riding jackets, tires, brakes, batteries, and maintenance parts with TND pricing and COD."
		doc.GlobalSettings.Header.SearchPlaceholder = "Search bikes, helmets, SKUs, or brands"
		doc.GlobalSettings.Footer.SupportNote = "Workshop support Mon–Sat · Cash on Delivery across Tunisia"

		doc.Pages.Home.Sections = []themes.PageSection{
			{
				ID:      "hero-main",
				Type:    themes.SectionTypeHeroShowcase,
				Enabled: true,
				Settings: map[string]any{
					"heading":             "Parts, gear & machines built for every ride.",
					"subheading":          "Genuine riding equipment, tires, brakes, and workshop spares stocked in TND with clear inventory counts and Cash on Delivery.",
					"primary_cta_label":   "Shop catalog",
					"primary_cta_href":    "/products",
					"secondary_cta_label": "Track order",
					"secondary_cta_href":  "/orders/lookup",
					"image_url":           nil,
					"image_alt":           "MotoZone custom street motorcycle",
					"show_search_bar":     true,
					"highlights":          []string{"Live stock counts", "SKU search", "Cash on Delivery"},
				},
			},
			{
				ID:      "categories-main",
				Type:    themes.SectionTypeCategoryGrid,
				Enabled: true,
				Settings: map[string]any{
					"heading":    "Shop by department",
					"subheading": "Browse motorcycles, protective gear, tires, brakes, and maintenance essentials.",
					"max_items":  10,
					"layout":     "grid",
				},
			},
			{
				ID:      "featured-arrivals",
				Type:    themes.SectionTypeFeaturedProducts,
				Enabled: true,
				Settings: map[string]any{
					"heading":       "In-stock arrivals",
					"subheading":    "Ready for immediate dispatch from our Tunis workshop.",
					"filter":        "newest",
					"category_slug": nil,
					"limit":         8,
					"columns":       4,
				},
			},
			{
				ID:      "workshop-standards",
				Type:    themes.SectionTypeFeatureStrip,
				Enabled: true,
				Settings: map[string]any{
					"heading": "Why riders order from MotoZone",
					"items": []map[string]any{
						{"title": "Verified stock counts", "description": "Every SKU tracks live on-hand and reserved quantities.", "icon": "gauge"},
						{"title": "Cash on Delivery", "description": "Pay securely on delivery with transparent courier fees.", "icon": "truck"},
						{"title": "Fitment support", "description": "Message our team with your part code or bike model before ordering.", "icon": "wrench"},
					},
				},
			},
			{
				ID:      "moto10-promo",
				Type:    themes.SectionTypePromoBanner,
				Enabled: true,
				Settings: map[string]any{
					"label":       "Seasonal offer",
					"title":       "Save 10% on gear & service kits with MOTO10",
					"description": "Applies at checkout on eligible orders over 150.00 TND. Free standard shipping activates over 300.00 TND.",
					"cta_label":   "Browse all parts",
					"cta_href":    "/products",
					"tone":        "dark",
				},
			},
			{
				ID:      "brand-story",
				Type:    themes.SectionTypeBrandStory,
				Enabled: true,
				Settings: map[string]any{
					"heading":   "Built around riders and working garages",
					"body":      "MotoZone pairs complete motorcycles and commuter scooters with the everyday service parts, certified helmets, and protective gear needed to keep them running safely.\n\nAll totals, shipping zones, tax calculations, and discount rules are enforced server-side with honest stock tracking.",
					"image_url": nil,
					"image_alt": "MotoZone mechanic workshop bay",
					"callouts": []map[string]any{
						{"label": "Departments", "value": "10 categories"},
						{"label": "Currency", "value": "TND (COD ready)"},
						{"label": "Support", "value": "Mon–Sat workshop"},
					},
				},
			},
		}

		saved, err := themesSvc.SaveDraft(ctx, ownerSC, motoStoreID, string(themes.ThemeKeyMoto), 0, doc)
		if err != nil {
			return fmt.Errorf("save MotoZone theme draft: %w", err)
		}
		rev := saved.Revision
		if _, _, err := themesSvc.PublishTheme(ctx, ownerSC, motoStoreID, string(themes.ThemeKeyMoto), &rev, true); err != nil {
			return fmt.Errorf("publish MotoZone theme: %w", err)
		}
	}

	fmt.Printf("Seed complete:\n")
	fmt.Printf("  Store:      %s (%s) — domain http://%s:4321\n", demoMotoStoreName, motoStoreID, demoMotoDomain)
	fmt.Printf("  Tenant:     %s (%s)\n", demoMotoTenantSlug, motoTenantID)
	fmt.Printf("  Currency:   %s | TimeZone: %s\n", demoCurrency, demoTimeZone)
	fmt.Printf("  Categories: %d created (%d total configured)\n", createdCats, len(motoDemoCategories))
	fmt.Printf("  Products:   %d created (%d total configured)\n", createdProds, len(motoDemoProducts))
	fmt.Printf("  Variants:   %d created\n", createdVars)
	fmt.Printf("  Creds file: %s (gitignored, mode 0600)\n", credsPath)
	return nil
}

func generateStrongPassword() (string, error) {
	buf := make([]byte, 18)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "Mz!" + base64.RawURLEncoding.EncodeToString(buf) + "#9", nil
}

func loadExistingCreds(path string) map[string]string {
	out := map[string]string{}
	data, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			out[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
		}
	}
	return out
}

func writeCredsFile(path string, accounts []struct {
	Email string
	Name  string
	Role  string
	Desc  string
}, creds map[string]string) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	var b strings.Builder
	b.WriteString("# LOCAL DEVELOPMENT ONLY — NEVER COMMIT THIS FILE\n")
	b.WriteString("# Generated by: go run ./cmd/seed-moto-demo\n\n")
	for _, acc := range accounts {
		fmt.Fprintf(&b, "# %s — %s\n%s=%s\n\n", acc.Role, acc.Desc, acc.Email, creds[acc.Email])
	}
	return os.WriteFile(path, []byte(b.String()), 0o600)
}
