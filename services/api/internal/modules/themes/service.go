package themes

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/cache"
)

const (
	defaultPreviewCodeTTL    = 60 * time.Second
	defaultPreviewSessionTTL = 15 * time.Minute
	themeCacheName           = "theme"
	themeCacheScope          = "theme"
)

// ServiceConfig tunes theme resolution caching, preview session lifetimes, and clock injection.
type ServiceConfig struct {
	CacheTTL          time.Duration
	PreviewCodeTTL    time.Duration
	PreviewSessionTTL time.Duration
	Clock             func() time.Time
}

// Service implements business rules for storefront themes, publishing, concurrency,
// authenticated draft preview sessions, and cached public theme resolution.
type Service struct {
	repo              Repository
	storeResolver     PublicStoreResolver
	registry          *ThemeRegistry
	cache             *ThemeCache
	cacheHelper       *cache.Helper
	cacheTTL          time.Duration
	previewCodeTTL    time.Duration
	previewSessionTTL time.Duration
	now               func() time.Time
}

// NewService constructs a Service using the production DefaultRegistry.
func NewService(repo Repository, storeResolver PublicStoreResolver, cfg ServiceConfig) (*Service, error) {
	return NewServiceWithRegistry(repo, storeResolver, DefaultRegistry(), cfg)
}

// NewServiceWithRegistry constructs a Service with an explicit ThemeRegistry (useful for testing).
func NewServiceWithRegistry(
	repo Repository,
	storeResolver PublicStoreResolver,
	registry *ThemeRegistry,
	cfg ServiceConfig,
) (*Service, error) {
	if repo == nil {
		return nil, errors.New("themes: repository must not be nil")
	}
	if storeResolver == nil {
		return nil, errors.New("themes: store resolver must not be nil")
	}
	if registry == nil {
		return nil, errors.New("themes: registry must not be nil")
	}
	if cfg.CacheTTL <= 0 {
		cfg.CacheTTL = time.Minute
	}
	if cfg.PreviewCodeTTL <= 0 {
		cfg.PreviewCodeTTL = defaultPreviewCodeTTL
	}
	if cfg.PreviewSessionTTL <= 0 {
		cfg.PreviewSessionTTL = defaultPreviewSessionTTL
	}
	if cfg.Clock == nil {
		cfg.Clock = func() time.Time { return time.Now().UTC() }
	}

	return &Service{
		repo:              repo,
		storeResolver:     storeResolver,
		registry:          registry,
		cache:             NewThemeCache(cfg.CacheTTL, cfg.Clock),
		cacheTTL:          cfg.CacheTTL,
		previewCodeTTL:    cfg.PreviewCodeTTL,
		previewSessionTTL: cfg.PreviewSessionTTL,
		now:               cfg.Clock,
	}, nil
}

// SetCache configures a shared Redis-backed cache helper for published theme resolution.
// When enabled, the process-local ThemeCache is bypassed to avoid dual-cache inconsistency.
func (s *Service) SetCache(helper *cache.Helper, ttl time.Duration) {
	s.cacheHelper = helper
	if ttl > 0 {
		s.cacheTTL = ttl
	}
}

// GetStoreThemes lists registered themes and the store's active/draft/published theme states.
func (s *Service) GetStoreThemes(ctx context.Context, sc middleware.StoreContext, storeID string) (StoreThemesOverview, error) {
	normStoreID, ok := stores.NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return StoreThemesOverview{}, ErrForbidden
	}

	bundle, err := s.repo.GetStoreThemeBundle(ctx, sc)
	if err != nil {
		return StoreThemesOverview{}, err
	}

	activeKey := ThemeKeyMoto
	selectionRev := 0
	if bundle.Selection != nil {
		activeKey = bundle.Selection.ActiveThemeKey
		selectionRev = bundle.Selection.Revision
	}

	regList := s.registry.List()
	configs := make([]StoreThemeConfig, 0, len(regList))
	for _, meta := range regList {
		stored, exists := bundle.Configs[meta.Key]
		cfg, err := s.buildStoreThemeConfig(meta, bundle.StoreName, bundle.LegacyPublicSettings, stored, exists, meta.Key == activeKey)
		if err != nil {
			return StoreThemesOverview{}, err
		}
		configs = append(configs, cfg)
	}

	return StoreThemesOverview{
		ActiveThemeKey:    activeKey,
		SelectionRevision: selectionRev,
		HasPreviewed:      bundle.HasPreviewed,
		Registry:          regList,
		Configs:           configs,
	}, nil
}

// GetStoreTheme returns the store's configuration and active status for a single registered theme.
func (s *Service) GetStoreTheme(ctx context.Context, sc middleware.StoreContext, storeID, rawThemeKey string) (StoreThemeConfig, error) {
	normStoreID, ok := stores.NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return StoreThemeConfig{}, ErrForbidden
	}
	meta, err := ParseThemeKey(s.registry, rawThemeKey)
	if err != nil {
		return StoreThemeConfig{}, err
	}

	bundle, err := s.repo.GetStoreThemeBundle(ctx, sc)
	if err != nil {
		return StoreThemeConfig{}, err
	}

	activeKey := ThemeKeyMoto
	if bundle.Selection != nil {
		activeKey = bundle.Selection.ActiveThemeKey
	}
	stored, exists := bundle.Configs[meta.Key]
	return s.buildStoreThemeConfig(meta, bundle.StoreName, bundle.LegacyPublicSettings, stored, exists, meta.Key == activeKey)
}

// SaveDraft validates and persists a draft theme configuration using optimistic revision concurrency.
func (s *Service) SaveDraft(
	ctx context.Context,
	sc middleware.StoreContext,
	storeID, rawThemeKey string,
	expectedRevision int,
	config ThemeConfigDocument,
) (StoreThemeConfig, error) {
	normStoreID, ok := stores.NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return StoreThemeConfig{}, ErrForbidden
	}
	meta, err := ParseThemeKey(s.registry, rawThemeKey)
	if err != nil {
		return StoreThemeConfig{}, err
	}
	if !meta.Selectable {
		return StoreThemeConfig{}, fmt.Errorf("%w: theme %q is not yet selectable", ErrInvalidInput, meta.Key)
	}
	if expectedRevision < 0 {
		return StoreThemeConfig{}, fmt.Errorf("%w: expected_revision must be >= 0", ErrInvalidInput)
	}

	_, draftJSON, err := ValidateThemeConfig(s.registry, meta.Key, config)
	if err != nil {
		return StoreThemeConfig{}, err
	}

	stored, err := s.repo.SaveDraft(ctx, sc, meta.Key, meta.Version, expectedRevision, draftJSON)
	if err != nil {
		return StoreThemeConfig{}, err
	}

	bundle, err := s.repo.GetStoreThemeBundle(ctx, sc)
	if err != nil {
		return StoreThemeConfig{}, err
	}
	activeKey := ThemeKeyMoto
	if bundle.Selection != nil {
		activeKey = bundle.Selection.ActiveThemeKey
	}
	return s.buildStoreThemeConfig(meta, bundle.StoreName, bundle.LegacyPublicSettings, stored, true, meta.Key == activeKey)
}

// PublishTheme atomically promotes draft_config to published_config (initializing from defaults if no draft exists)
// and invalidates the store's public theme cache.
func (s *Service) PublishTheme(
	ctx context.Context,
	sc middleware.StoreContext,
	storeID, rawThemeKey string,
	expectedRevision *int,
	activate bool,
) (StoreThemeConfig, ThemeKey, error) {
	normStoreID, ok := stores.NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return StoreThemeConfig{}, "", ErrForbidden
	}
	meta, err := ParseThemeKey(s.registry, rawThemeKey)
	if err != nil {
		return StoreThemeConfig{}, "", err
	}
	if !meta.Selectable {
		return StoreThemeConfig{}, "", fmt.Errorf("%w: theme %q is not yet selectable", ErrInvalidInput, meta.Key)
	}
	if expectedRevision != nil && *expectedRevision < 0 {
		return StoreThemeConfig{}, "", fmt.Errorf("%w: expected_revision must be >= 0", ErrInvalidInput)
	}

	stored, sel, err := s.repo.PublishTheme(ctx, sc, meta.Key, meta.Version, expectedRevision, activate, s.defaultBuilderFor(meta))
	if err != nil {
		return StoreThemeConfig{}, "", err
	}
	s.invalidateStoreCache(ctx, normStoreID)

	cfg, err := s.buildStoreThemeConfig(meta, "", nil, stored, true, sel.ActiveThemeKey == meta.Key)
	if err != nil {
		return StoreThemeConfig{}, "", err
	}
	return cfg, sel.ActiveThemeKey, nil
}

// UnpublishTheme removes published_config from the specified theme and immediately
// invalidates the store's public theme cache so public visitors can no longer access it.
func (s *Service) UnpublishTheme(
	ctx context.Context,
	sc middleware.StoreContext,
	storeID, rawThemeKey string,
	expectedRevision *int,
) (StoreThemeConfig, error) {
	normStoreID, ok := stores.NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return StoreThemeConfig{}, ErrForbidden
	}
	meta, err := ParseThemeKey(s.registry, rawThemeKey)
	if err != nil {
		return StoreThemeConfig{}, err
	}
	if expectedRevision != nil && *expectedRevision < 0 {
		return StoreThemeConfig{}, fmt.Errorf("%w: expected_revision must be >= 0", ErrInvalidInput)
	}

	stored, err := s.repo.UnpublishTheme(ctx, sc, meta.Key, expectedRevision)
	if err != nil {
		return StoreThemeConfig{}, err
	}
	s.invalidateStoreCache(ctx, normStoreID)

	bundle, err := s.repo.GetStoreThemeBundle(ctx, sc)
	if err != nil {
		return StoreThemeConfig{}, err
	}
	activeKey := ThemeKeyMoto
	if bundle.Selection != nil {
		activeKey = bundle.Selection.ActiveThemeKey
	}
	return s.buildStoreThemeConfig(meta, bundle.StoreName, bundle.LegacyPublicSettings, stored, true, meta.Key == activeKey)
}

// ResetDraftToPublished restores draft_config from published_config (or defaults if never published).
func (s *Service) ResetDraftToPublished(
	ctx context.Context,
	sc middleware.StoreContext,
	storeID, rawThemeKey string,
	expectedRevision int,
) (StoreThemeConfig, error) {
	normStoreID, ok := stores.NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return StoreThemeConfig{}, ErrForbidden
	}
	meta, err := ParseThemeKey(s.registry, rawThemeKey)
	if err != nil {
		return StoreThemeConfig{}, err
	}
	if !meta.Selectable {
		return StoreThemeConfig{}, fmt.Errorf("%w: theme %q is not yet selectable", ErrInvalidInput, meta.Key)
	}
	if expectedRevision < 0 {
		return StoreThemeConfig{}, fmt.Errorf("%w: expected_revision must be >= 0", ErrInvalidInput)
	}

	stored, err := s.repo.ResetDraftToPublished(ctx, sc, meta.Key, meta.Version, expectedRevision, s.defaultBuilderFor(meta))
	if err != nil {
		return StoreThemeConfig{}, err
	}

	bundle, err := s.repo.GetStoreThemeBundle(ctx, sc)
	if err != nil {
		return StoreThemeConfig{}, err
	}
	activeKey := ThemeKeyMoto
	if bundle.Selection != nil {
		activeKey = bundle.Selection.ActiveThemeKey
	}
	return s.buildStoreThemeConfig(meta, bundle.StoreName, bundle.LegacyPublicSettings, stored, true, meta.Key == activeKey)
}

// SwitchActiveTheme switches the store's active theme non-destructively while preserving all prior configs.
func (s *Service) SwitchActiveTheme(
	ctx context.Context,
	sc middleware.StoreContext,
	storeID, rawThemeKey string,
	expectedSelectionRevision *int,
) (ThemeKey, int, StoreThemeConfig, error) {
	normStoreID, ok := stores.NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return "", 0, StoreThemeConfig{}, ErrForbidden
	}
	meta, err := ParseThemeKey(s.registry, rawThemeKey)
	if err != nil {
		return "", 0, StoreThemeConfig{}, err
	}
	if !meta.Selectable {
		return "", 0, StoreThemeConfig{}, fmt.Errorf("%w: theme %q is not yet selectable", ErrInvalidInput, meta.Key)
	}
	if expectedSelectionRevision != nil && *expectedSelectionRevision < 0 {
		return "", 0, StoreThemeConfig{}, fmt.Errorf("%w: expected_selection_revision must be >= 0", ErrInvalidInput)
	}

	sel, stored, err := s.repo.SwitchActiveTheme(ctx, sc, meta.Key, meta.Version, expectedSelectionRevision, s.defaultBuilderFor(meta))
	if err != nil {
		return "", 0, StoreThemeConfig{}, err
	}
	s.invalidateStoreCache(ctx, normStoreID)

	cfg, err := s.buildStoreThemeConfig(meta, "", nil, stored, true, true)
	if err != nil {
		return "", 0, StoreThemeConfig{}, err
	}
	return sel.ActiveThemeKey, sel.Revision, cfg, nil
}

// GetAdminDraftPreview returns the draft theme resolution for an authenticated merchant viewer.
func (s *Service) GetAdminDraftPreview(ctx context.Context, sc middleware.StoreContext, storeID, rawThemeKey string) (PublicThemeResolution, error) {
	normStoreID, ok := stores.NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return PublicThemeResolution{}, ErrForbidden
	}
	meta, err := ParseThemeKey(s.registry, rawThemeKey)
	if err != nil {
		return PublicThemeResolution{}, err
	}

	bundle, err := s.repo.GetStoreThemeBundle(ctx, sc)
	if err != nil {
		return PublicThemeResolution{}, err
	}

	stored, exists := bundle.Configs[meta.Key]
	var doc ThemeConfigDocument
	rev := 0
	version := meta.Version
	if exists {
		if err := json.Unmarshal(stored.DraftConfigRaw, &doc); err != nil {
			return PublicThemeResolution{}, fmt.Errorf("themes: decode draft config: %w", err)
		}
		rev = stored.Revision
		version = stored.ThemeVersion
	} else {
		doc = DefaultThemeConfig(meta.Key, bundle.StoreName, bundle.LegacyPublicSettings)
	}

	return PublicThemeResolution{
		StoreID:      sc.StoreID,
		StoreName:    bundle.StoreName,
		ThemeKey:     meta.Key,
		ThemeVersion: version,
		Revision:     rev,
		PublishedAt:  nil,
		IsDraft:      true,
		Locale:       stores.ParsePublicLocaleSettings(bundle.LegacyPublicSettings),
		Config:       doc,
	}, nil
}

// CreatePreviewSession creates a single-use short-lived exchange code for storefront draft preview.
func (s *Service) CreatePreviewSession(ctx context.Context, sc middleware.StoreContext, storeID, rawThemeKey string) (PreviewSessionCreated, error) {
	normStoreID, ok := stores.NormalizeUUID(storeID)
	if !ok || normStoreID != sc.StoreID {
		return PreviewSessionCreated{}, ErrForbidden
	}
	meta, err := ParseThemeKey(s.registry, rawThemeKey)
	if err != nil {
		return PreviewSessionCreated{}, err
	}
	if !meta.Selectable {
		return PreviewSessionCreated{}, fmt.Errorf("%w: theme %q is not yet selectable", ErrInvalidInput, meta.Key)
	}

	exchangeCode, codeHash, err := generateOpaqueToken()
	if err != nil {
		return PreviewSessionCreated{}, err
	}
	now := s.now()
	codeExpiresAt := now.Add(s.previewCodeTTL)
	expiresAt := now.Add(s.previewSessionTTL)

	domains, err := s.repo.CreatePreviewSession(ctx, sc, meta.Key, codeHash, now, codeExpiresAt, expiresAt)
	if err != nil {
		return PreviewSessionCreated{}, err
	}

	return PreviewSessionCreated{
		ExchangeCode:   exchangeCode,
		ExpiresAt:      expiresAt,
		PreviewDomains: domains,
	}, nil
}

// ResolvePublicTheme resolves the published storefront theme for host.
// It always validates host through storeResolver first so deleted/unverified domains fail closed.
func (s *Service) ResolvePublicTheme(ctx context.Context, host string) (PublicThemeResolution, string, error) {
	storeRes, err := s.storeResolver.ResolvePublicStore(ctx, host)
	if err != nil {
		return PublicThemeResolution{}, "", mapStoreResolverError(err)
	}

	metaHash := ComputeStoreMetaHash(storeRes.StoreName, storeRes.StoreSlug, storeRes.CurrencyCode, storeRes.TimeZone)
	legacyHash := ComputeRawBytesHash(storeRes.PublicSettings)

	// When Redis cache is enabled, use it as the sole theme cache (singleflight + generation counter)
	// rather than maintaining a second process-local cache that can drift across instances.
	if s.cacheHelper != nil && s.cacheHelper.Enabled() {
		ver, _ := s.cacheHelper.GetVersion(ctx, themeCacheName, storeRes.StoreID, themeCacheScope)
		canonical := fmt.Sprintf("meta=%s|legacy=%s", metaHash, legacyHash)
		cacheKey, keyErr := cache.StoreDataKey(s.cacheHelper.Prefix(), storeRes.StoreID, themeCacheScope, ver, canonical)
		cached, _, loadErr := cache.GetOrLoad(ctx, s.cacheHelper, themeCacheName, cacheKey, s.cacheTTL, keyErr != nil, func(loadCtx context.Context) (CachedPublicTheme, error) {
			return s.loadPublishedThemeFromDB(loadCtx, storeRes.Domain)
		})
		if loadErr != nil {
			return PublicThemeResolution{}, "", loadErr
		}
		cached.Resolution.Domain = storeRes.Domain
		return cached.Resolution, cached.ETag, nil
	}

	if cached, ok := s.cache.Get(storeRes.StoreID, metaHash, legacyHash, storeRes.Domain); ok {
		return cached.Resolution, cached.ETag, nil
	}

	entry, err := s.loadPublishedThemeFromDB(ctx, storeRes.Domain)
	if err != nil {
		return PublicThemeResolution{}, "", err
	}

	s.cache.Set(entry.Resolution.StoreID, entry)
	return entry.Resolution, entry.ETag, nil
}

func (s *Service) loadPublishedThemeFromDB(ctx context.Context, domain string) (CachedPublicTheme, error) {
	row, err := s.repo.ResolvePublishedThemeByDomain(ctx, domain)
	if err != nil {
		return CachedPublicTheme{}, err
	}

	var doc ThemeConfigDocument
	rev := 0
	if len(row.PublishedConfigRaw) > 0 {
		if err := json.Unmarshal(row.PublishedConfigRaw, &doc); err != nil {
			return CachedPublicTheme{}, fmt.Errorf("themes: decode published config: %w", err)
		}
		if row.PublishedRevision != nil {
			rev = *row.PublishedRevision
		}
	} else {
		doc = DefaultThemeConfig(row.ThemeKey, row.StoreName, row.LegacyPublicSettings)
	}

	version := row.ThemeVersion
	if meta, ok := s.registry.Lookup(row.ThemeKey); ok && version == "" {
		version = meta.Version
	}
	if version == "" {
		version = defaultMotoVersion
	}

	res := PublicThemeResolution{
		StoreID:      row.StoreID,
		StoreName:    row.StoreName,
		StoreSlug:    row.StoreSlug,
		CurrencyCode: row.CurrencyCode,
		TimeZone:     row.TimeZone,
		Domain:       row.Domain,
		ThemeKey:     row.ThemeKey,
		ThemeVersion: version,
		Revision:     rev,
		PublishedAt:  row.PublishedAt,
		IsDraft:      false,
		Locale:       stores.ParsePublicLocaleSettings(row.LegacyPublicSettings),
		Config:       doc,
	}

	rowMetaHash := ComputeStoreMetaHash(row.StoreName, row.StoreSlug, row.CurrencyCode, row.TimeZone)
	rowLegacyHash := ComputeRawBytesHash(row.LegacyPublicSettings)
	etag := BuildPublicThemeETag(row.StoreID, row.ThemeKey, row.PublishedRevision, rowMetaHash+"-"+rowLegacyHash[:min(6, len(rowLegacyHash))])

	return CachedPublicTheme{
		Resolution:         res,
		ETag:               etag,
		MetaHash:           rowMetaHash,
		LegacySettingsHash: rowLegacyHash,
	}, nil
}

// ExchangePreviewCode verifies host and atomically exchanges a single-use code for a preview token.
func (s *Service) ExchangePreviewCode(ctx context.Context, host, rawCode string) (PreviewExchangeResult, error) {
	storeRes, err := s.storeResolver.ResolvePublicStore(ctx, host)
	if err != nil {
		return PreviewExchangeResult{}, mapStoreResolverError(err)
	}

	code := strings.TrimSpace(rawCode)
	if code == "" || len(code) > 256 {
		return PreviewExchangeResult{}, ErrUnauthorized
	}

	codeHash := sha256Hex(code)
	previewToken, tokenHash, err := generateOpaqueToken()
	if err != nil {
		return PreviewExchangeResult{}, err
	}

	themeKey, expiresAt, err := s.repo.ExchangePreviewCode(ctx, storeRes.TenantID, storeRes.StoreID, codeHash, tokenHash, s.now())
	if err != nil {
		return PreviewExchangeResult{}, err
	}

	return PreviewExchangeResult{
		PreviewToken: previewToken,
		ThemeKey:     themeKey,
		ExpiresAt:    expiresAt,
	}, nil
}

// ResolvePreviewByToken verifies host, preview token, and active store membership,
// returning the draft configuration for preview rendering.
func (s *Service) ResolvePreviewByToken(ctx context.Context, host, rawToken string) (PublicThemeResolution, error) {
	storeRes, err := s.storeResolver.ResolvePublicStore(ctx, host)
	if err != nil {
		return PublicThemeResolution{}, mapStoreResolverError(err)
	}

	token := strings.TrimSpace(rawToken)
	if token == "" || len(token) > 256 {
		return PublicThemeResolution{}, ErrUnauthorized
	}
	tokenHash := sha256Hex(token)

	themeKey, version, rev, draftRaw, err := s.repo.ResolvePreviewByToken(ctx, storeRes.TenantID, storeRes.StoreID, tokenHash, s.now())
	if err != nil {
		return PublicThemeResolution{}, err
	}

	var doc ThemeConfigDocument
	if len(draftRaw) > 0 {
		if err := json.Unmarshal(draftRaw, &doc); err != nil {
			return PublicThemeResolution{}, fmt.Errorf("themes: decode preview draft config: %w", err)
		}
	} else {
		doc = DefaultThemeConfig(themeKey, storeRes.StoreName, storeRes.PublicSettings)
	}

	if meta, ok := s.registry.Lookup(themeKey); ok && version == "" {
		version = meta.Version
	}

	return PublicThemeResolution{
		StoreID:      storeRes.StoreID,
		StoreName:    storeRes.StoreName,
		StoreSlug:    storeRes.StoreSlug,
		CurrencyCode: storeRes.CurrencyCode,
		TimeZone:     storeRes.TimeZone,
		Domain:       storeRes.Domain,
		ThemeKey:     themeKey,
		ThemeVersion: version,
		Revision:     rev,
		PublishedAt:  nil,
		IsDraft:      true,
		Locale:       stores.ParsePublicLocaleSettings(storeRes.PublicSettings),
		Config:       doc,
	}, nil
}

// RevokePreviewToken revokes an active preview token for the resolved storefront.
func (s *Service) RevokePreviewToken(ctx context.Context, host, rawToken string) error {
	storeRes, err := s.storeResolver.ResolvePublicStore(ctx, host)
	if err != nil {
		return mapStoreResolverError(err)
	}

	token := strings.TrimSpace(rawToken)
	if token == "" || len(token) > 256 {
		return nil
	}
	return s.repo.RevokePreviewToken(ctx, storeRes.TenantID, storeRes.StoreID, sha256Hex(token), s.now())
}

// InvalidateStoreCache evicts any cached public theme for storeID.
func (s *Service) InvalidateStoreCache(storeID string) {
	s.invalidateStoreCache(context.Background(), storeID)
}

func (s *Service) invalidateStoreCache(ctx context.Context, storeID string) {
	s.cache.InvalidateStore(storeID)
	if s.cacheHelper != nil && s.cacheHelper.Enabled() {
		_ = s.cacheHelper.BumpVersion(ctx, themeCacheName, storeID, themeCacheScope)
	}
}

func (s *Service) defaultBuilderFor(meta ThemeMetadata) DefaultConfigBuilder {
	return func(storeName string, legacyPublicSettings json.RawMessage) ([]byte, error) {
		doc := DefaultThemeConfig(meta.Key, storeName, legacyPublicSettings)
		_, raw, err := ValidateThemeConfig(s.registry, meta.Key, doc)
		return raw, err
	}
}

func (s *Service) buildStoreThemeConfig(
	meta ThemeMetadata,
	storeName string,
	legacySettings json.RawMessage,
	stored StoredThemeConfig,
	exists bool,
	active bool,
) (StoreThemeConfig, error) {
	if !exists {
		return StoreThemeConfig{
			ThemeKey:              meta.Key,
			ThemeVersion:          meta.Version,
			DraftConfig:           DefaultThemeConfig(meta.Key, storeName, legacySettings),
			PublishedConfig:       nil,
			Revision:              0,
			PublishedRevision:     nil,
			HasUnpublishedChanges: false,
			PublishedAt:           nil,
			UpdatedAt:             nil,
			Active:                active,
		}, nil
	}

	var draft ThemeConfigDocument
	if err := json.Unmarshal(stored.DraftConfigRaw, &draft); err != nil {
		return StoreThemeConfig{}, fmt.Errorf("themes: decode stored draft config: %w", err)
	}

	var pubPtr *ThemeConfigDocument
	hasChanges := true
	if len(stored.PublishedConfigRaw) > 0 {
		var pub ThemeConfigDocument
		if err := json.Unmarshal(stored.PublishedConfigRaw, &pub); err != nil {
			return StoreThemeConfig{}, fmt.Errorf("themes: decode stored published config: %w", err)
		}
		pubPtr = &pub

		draftCanon, err1 := json.Marshal(draft)
		pubCanon, err2 := json.Marshal(pub)
		if err1 == nil && err2 == nil {
			hasChanges = !bytes.Equal(draftCanon, pubCanon)
		}
	}

	updatedAt := stored.UpdatedAt
	return StoreThemeConfig{
		ThemeKey:              stored.ThemeKey,
		ThemeVersion:          stored.ThemeVersion,
		DraftConfig:           draft,
		PublishedConfig:       pubPtr,
		Revision:              stored.Revision,
		PublishedRevision:     stored.PublishedRevision,
		HasUnpublishedChanges: hasChanges,
		PublishedAt:           stored.PublishedAt,
		UpdatedAt:             &updatedAt,
		Active:                active,
	}, nil
}

func generateOpaqueToken() (raw string, hash string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("themes: generate random token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	return raw, sha256Hex(raw), nil
}

func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func mapStoreResolverError(err error) error {
	switch {
	case errors.Is(err, stores.ErrInvalidInput):
		return ErrInvalidInput
	case errors.Is(err, stores.ErrNotFound):
		return ErrNotFound
	default:
		return err
	}
}
