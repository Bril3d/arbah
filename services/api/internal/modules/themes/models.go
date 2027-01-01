// Package themes implements the multi-tenant storefront theme registry,
// strict configuration validation, draft/publish lifecycle, optimistic concurrency,
// authenticated draft preview sessions, and cached public published-theme resolution.
package themes

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
)

var (
	// ErrInvalidInput indicates malformed or disallowed theme configuration, URL, or parameter input.
	ErrInvalidInput = errors.New("invalid input")
	// ErrNotFound indicates the requested store, theme, or resource does not exist in scope.
	ErrNotFound = errors.New("not found")
	// ErrConflict indicates an optimistic concurrency revision mismatch or state conflict.
	ErrConflict = errors.New("conflict")
	// ErrForbidden indicates the caller lacks permission for the requested store operation.
	ErrForbidden = errors.New("forbidden")
	// ErrUnauthorized indicates missing, expired, revoked, or invalid preview credentials.
	ErrUnauthorized = errors.New("unauthorized")
)

// ThemeKey identifies a registered storefront theme template.
type ThemeKey string

const (
	ThemeKeyMoto    ThemeKey = "moto"
	ThemeKeyPulse   ThemeKey = "pulse"
	ThemeKeyVolt    ThemeKey = "volt"
	ThemeKeyAtelier ThemeKey = "atelier"
	ThemeKeyMaison  ThemeKey = "maison"
	ThemeKeyMotion  ThemeKey = "motion"
)

// ThemeStatus describes the availability of a registered theme.
type ThemeStatus string

const (
	ThemeStatusImplemented ThemeStatus = "implemented"
	ThemeStatusPlanned     ThemeStatus = "planned"
)

// SectionType identifies an allowlisted storefront page section.
type SectionType string

const (
	SectionTypeHeroShowcase     SectionType = "hero_showcase"
	SectionTypeCategoryGrid     SectionType = "category_grid"
	SectionTypeFeaturedProducts SectionType = "featured_products"
	SectionTypeFeatureStrip     SectionType = "feature_strip"
	SectionTypePromoBanner      SectionType = "promo_banner"
	SectionTypeBrandStory       SectionType = "brand_story"
	SectionTypeFAQOrNotices     SectionType = "faq_or_notices"
)

// PageKey identifies a configurable storefront page.
type PageKey string

const (
	PageKeyHome    PageKey = "home"
	PageKeyCatalog PageKey = "catalog"
	PageKeyProduct PageKey = "product"
)

// PublicStoreResolver resolves a verified public storefront host to store metadata.
type PublicStoreResolver interface {
	ResolvePublicStore(ctx context.Context, host string) (stores.PublicStoreResolution, error)
}

// ThemeMetadata describes a registered theme's capabilities and allowlists.
type ThemeMetadata struct {
	Key             ThemeKey             `json:"key"`
	Name            string               `json:"name"`
	Version         string               `json:"version"`
	Description     string               `json:"description"`
	Status          ThemeStatus          `json:"status"`
	Selectable      bool                 `json:"selectable"`
	FontPresets     []string             `json:"font_presets"`
	RadiusPresets   []string             `json:"radius_presets"`
	AllowedSections map[PageKey][]string `json:"allowed_sections"`
}

// ThemeRegistry holds the allowlist of registered storefront themes.
type ThemeRegistry struct {
	order  []ThemeKey
	themes map[ThemeKey]ThemeMetadata
}

// ThemeConfigDocument is the typed, persisted JSON configuration for a store theme.
type ThemeConfigDocument struct {
	GlobalSettings GlobalSettings                    `json:"global_settings"`
	Pages          PagesConfig                       `json:"pages"`
	Translations   map[string]ThemeLocaleTranslation `json:"translations,omitempty"`
}

// GlobalSettings defines store-wide branding, design tokens, header, footer, and SEO defaults.
type GlobalSettings struct {
	Branding ThemeBranding       `json:"branding"`
	Tokens   ThemeTokens         `json:"tokens"`
	Header   ThemeHeaderSettings `json:"header"`
	Footer   ThemeFooterSettings `json:"footer"`
	SEO      ThemeSEOSettings    `json:"seo"`
}

// ThemeBranding configures merchant storefront identity.
type ThemeBranding struct {
	BrandName    string  `json:"brand_name"`
	Tagline      string  `json:"tagline"`
	LogoURL      *string `json:"logo_url"`
	Announcement *string `json:"announcement"`
}

// ThemeTokens defines controlled color, font, and radius tokens.
type ThemeTokens struct {
	PalettePreset  string `json:"palette_preset"`
	BgCanvas       string `json:"bg_canvas"`
	BgSurface      string `json:"bg_surface"`
	BgMuted        string `json:"bg_muted"`
	HeaderBg       string `json:"header_bg"`
	TextInk        string `json:"text_ink"`
	TextMuted      string `json:"text_muted"`
	BorderHairline string `json:"border_hairline"`
	AccentPrimary  string `json:"accent_primary"`
	AccentSecond   string `json:"accent_secondary"`
	FontPreset     string `json:"font_preset"`
	RadiusPreset   string `json:"radius_preset"`
}

// ThemeHeaderSettings configures compact storefront header features.
type ThemeHeaderSettings struct {
	ShowSearch        bool   `json:"show_search"`
	SearchPlaceholder string `json:"search_placeholder"`
	ShowOrderLookup   bool   `json:"show_order_lookup"`
}

// ThemeFooterSettings configures storefront footer details.
type ThemeFooterSettings struct {
	SupportNote   string `json:"support_note"`
	ShowStoreMeta bool   `json:"show_store_meta"`
}

// ThemeSEOSettings configures default title and meta description.
type ThemeSEOSettings struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// PagesConfig groups page-specific section lists and page behavior settings.
type PagesConfig struct {
	Home    HomePageConfig    `json:"home"`
	Catalog CatalogPageConfig `json:"catalog"`
	Product ProductPageConfig `json:"product"`
}

// HomePageConfig holds ordered homepage sections.
type HomePageConfig struct {
	Sections []PageSection `json:"sections"`
}

// CatalogPageConfig holds catalog sections and display options.
type CatalogPageConfig struct {
	Sections []PageSection       `json:"sections"`
	Settings CatalogPageSettings `json:"settings"`
}

// CatalogPageSettings controls product listing presentation.
type CatalogPageSettings struct {
	GridColumns       int  `json:"grid_columns"`
	ShowSKUOnCards    bool `json:"show_sku_on_cards"`
	ShowStockBadge    bool `json:"show_stock_badge"`
	ShowCategoryPills bool `json:"show_category_pills"`
}

// ProductPageConfig holds product detail supplementary sections and display options.
type ProductPageConfig struct {
	Sections []PageSection       `json:"sections"`
	Settings ProductPageSettings `json:"settings"`
}

// ProductPageSettings controls product detail presentation.
type ProductPageSettings struct {
	ShowSpecsTable          bool `json:"show_specs_table"`
	ShowWeight              bool `json:"show_weight"`
	ShowCompatibilityNotice bool `json:"show_compatibility_notice"`
}

// PageSection represents one typed, ordered section within a storefront page.
type PageSection struct {
	ID       string         `json:"id"`
	Type     SectionType    `json:"type"`
	Enabled  bool           `json:"enabled"`
	Settings map[string]any `json:"settings"`
}

// StoreThemeConfig represents a store's draft and published state for a single theme.
type StoreThemeConfig struct {
	ThemeKey              ThemeKey             `json:"theme_key"`
	ThemeVersion          string               `json:"theme_version"`
	DraftConfig           ThemeConfigDocument  `json:"draft_config"`
	PublishedConfig       *ThemeConfigDocument `json:"published_config"`
	Revision              int                  `json:"revision"`
	PublishedRevision     *int                 `json:"published_revision"`
	HasUnpublishedChanges bool                 `json:"has_unpublished_changes"`
	PublishedAt           *time.Time           `json:"published_at"`
	UpdatedAt             *time.Time           `json:"updated_at"`
	Active                bool                 `json:"active"`
}

// StoreThemesOverview aggregates the store's active theme selection, registry, and theme configs.
type StoreThemesOverview struct {
	ActiveThemeKey    ThemeKey           `json:"active_theme_key"`
	SelectionRevision int                `json:"selection_revision"`
	HasPreviewed      bool               `json:"has_previewed"`
	Registry          []ThemeMetadata    `json:"registry"`
	Configs           []StoreThemeConfig `json:"configs"`
}

// PublicThemeResolution represents the safe storefront theme payload for published or preview rendering.
type PublicThemeResolution struct {
	StoreID      string                `json:"store_id"`
	StoreName    string                `json:"store_name"`
	StoreSlug    string                `json:"store_slug"`
	CurrencyCode string                `json:"currency_code"`
	TimeZone     string                `json:"time_zone"`
	Domain       string                `json:"domain"`
	ThemeKey     ThemeKey              `json:"theme_key"`
	ThemeVersion string                `json:"theme_version"`
	Revision     int                   `json:"revision"`
	PublishedAt  *time.Time            `json:"published_at"`
	IsDraft      bool                  `json:"is_draft"`
	Locale       stores.LocaleSettings `json:"locale"`
	Config       ThemeConfigDocument   `json:"config"`
}

// PreviewSessionCreated contains the short-lived single-use code returned to an authorized merchant.
type PreviewSessionCreated struct {
	ExchangeCode   string    `json:"exchange_code"`
	ExpiresAt      time.Time `json:"expires_at"`
	PreviewDomains []string  `json:"preview_domains"`
}

// PreviewExchangeResult contains the preview session token returned to the storefront BFF.
type PreviewExchangeResult struct {
	PreviewToken string    `json:"preview_token"`
	ThemeKey     ThemeKey  `json:"theme_key"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// PublishedThemeLookupRow mirrors the output of public.resolve_published_store_theme_by_domain.
type PublishedThemeLookupRow struct {
	StoreID              string
	TenantID             string
	StoreName            string
	StoreSlug            string
	CurrencyCode         string
	TimeZone             string
	Domain               string
	ThemeKey             ThemeKey
	ThemeVersion         string
	PublishedRevision    *int
	PublishedAt          *time.Time
	PublishedConfigRaw   json.RawMessage
	LegacyPublicSettings json.RawMessage
}

// StoredThemeSelection represents a persisted row in store_theme_selections.
type StoredThemeSelection struct {
	ActiveThemeKey ThemeKey
	Revision       int
	SwitchedAt     time.Time
	UpdatedAt      time.Time
}

// StoredThemeConfig represents a persisted row in store_theme_configs.
type StoredThemeConfig struct {
	ID                 string
	ThemeKey           ThemeKey
	ThemeVersion       string
	DraftConfigRaw     json.RawMessage
	PublishedConfigRaw json.RawMessage
	Revision           int
	PublishedRevision  *int
	PublishedAt        *time.Time
	UpdatedAt          time.Time
}

// StoreThemeBundle holds persisted selection, configs, and store metadata needed by admin endpoints.
type StoreThemeBundle struct {
	StoreName            string
	LegacyPublicSettings json.RawMessage
	Selection            *StoredThemeSelection
	Configs              map[ThemeKey]StoredThemeConfig
	HasPreviewed         bool
}
