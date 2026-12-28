package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/cache"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
)

const (
	catalogCacheScope        = "catalog"
	categoriesCacheName      = "categories"
	productDetailCacheName   = "product_detail"
	productListCacheName     = "product_list"
	maxCachedSearchLength    = 64
	maxCachedPaginationDepth = 10
)

// CacheTTLs configures expiration windows for public catalog cache namespaces.
type CacheTTLs struct {
	CategoriesTTL    time.Duration
	ProductDetailTTL time.Duration
	ProductListTTL   time.Duration
}

type cachedProductPage struct {
	Items []PublicProduct `json:"items"`
	Meta  PageMeta        `json:"meta"`
}

// Service implements business rules and validation for catalog and public storefront endpoints.
type Service struct {
	repo               Repository
	resolver           StoreResolver
	mediaPublicBaseURL string
	cacheHelper        *cache.Helper
	cacheTTLs          CacheTTLs
}

// NewService constructs a catalog Service.
func NewService(repo Repository, resolver StoreResolver) (*Service, error) {
	if repo == nil {
		return nil, errors.New("catalog: repository must not be nil")
	}
	if resolver == nil {
		return nil, errors.New("catalog: store resolver must not be nil")
	}
	return &Service{
		repo:     repo,
		resolver: resolver,
		cacheTTLs: CacheTTLs{
			CategoriesTTL:    3 * time.Minute,
			ProductDetailTTL: 60 * time.Second,
			ProductListTTL:   30 * time.Second,
		},
	}, nil
}

// SetCache configures the disposable Redis-backed cache helper for public storefront catalog reads.
func (s *Service) SetCache(helper *cache.Helper, ttls CacheTTLs) {
	s.cacheHelper = helper
	if ttls.CategoriesTTL > 0 {
		s.cacheTTLs.CategoriesTTL = ttls.CategoriesTTL
	}
	if ttls.ProductDetailTTL > 0 {
		s.cacheTTLs.ProductDetailTTL = ttls.ProductDetailTTL
	}
	if ttls.ProductListTTL > 0 {
		s.cacheTTLs.ProductListTTL = ttls.ProductListTTL
	}
}

func (s *Service) invalidateCatalogCache(ctx context.Context, storeID string) {
	if s.cacheHelper != nil && s.cacheHelper.Enabled() {
		_ = s.cacheHelper.BumpVersion(ctx, productListCacheName, storeID, catalogCacheScope)
		_ = s.cacheHelper.BumpVersion(ctx, productDetailCacheName, storeID, catalogCacheScope)
		_ = s.cacheHelper.BumpVersion(ctx, categoriesCacheName, storeID, catalogCacheScope)
	}
}

// SetMediaPublicBaseURL configures an optional origin prepended to /api/v1/public/media/{id} URLs.
func (s *Service) SetMediaPublicBaseURL(baseURL string) {
	s.mediaPublicBaseURL = strings.TrimSuffix(strings.TrimSpace(baseURL), "/")
}

func (s *Service) qualifyProductMedia(items []ProductMedia) {
	if s.mediaPublicBaseURL == "" {
		return
	}
	for i := range items {
		if strings.HasPrefix(items[i].URL, "/") {
			items[i].URL = s.mediaPublicBaseURL + items[i].URL
		}
		for j := range items[i].Variants {
			if strings.HasPrefix(items[i].Variants[j].URL, "/") {
				items[i].Variants[j].URL = s.mediaPublicBaseURL + items[i].Variants[j].URL
			}
		}
	}
}

func (s *Service) qualifyPublicProduct(p *PublicProduct) {
	if s.mediaPublicBaseURL == "" {
		return
	}
	if p.ImageURL != nil && strings.HasPrefix(*p.ImageURL, "/") {
		full := s.mediaPublicBaseURL + *p.ImageURL
		p.ImageURL = &full
	}
	for i := range p.ImageVariants {
		if strings.HasPrefix(p.ImageVariants[i].URL, "/") {
			p.ImageVariants[i].URL = s.mediaPublicBaseURL + p.ImageVariants[i].URL
		}
	}
	s.qualifyProductMedia(p.Images)
}

// CreateCategory validates and creates a category in the authorized store.
func (s *Service) CreateCategory(ctx context.Context, sc middleware.StoreContext, input CreateCategoryInput) (Category, error) {
	name, err := stores.NormalizeName(input.Name, "name")
	if err != nil {
		return Category{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	slug, err := stores.NormalizeSlug(input.Slug, "slug")
	if err != nil {
		return Category{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	desc, err := normalizeOptionalText(input.Description, "description", maxDescLength)
	if err != nil {
		return Category{}, err
	}

	var parentID *string
	if input.ParentID != nil && strings.TrimSpace(*input.ParentID) != "" {
		pid, ok := stores.NormalizeUUID(*input.ParentID)
		if !ok {
			return Category{}, fmt.Errorf("%w: valid parent_id is required", ErrInvalidInput)
		}
		parentID = &pid
	}

	var imageURL *string
	if input.ImageURL != nil && strings.TrimSpace(*input.ImageURL) != "" {
		u, err := NormalizeImageURL(*input.ImageURL)
		if err != nil {
			return Category{}, err
		}
		imageURL = &u
	}

	cat, err := s.repo.CreateCategory(ctx, sc, CreateCategoryInput{
		ParentID:    parentID,
		Name:        name,
		Slug:        slug,
		Description: desc,
		ImageURL:    imageURL,
		SortOrder:   input.SortOrder,
		IsActive:    input.IsActive,
	})
	if err != nil {
		return Category{}, err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
	return cat, nil
}

// ListCategories returns store-scoped categories.
func (s *Service) ListCategories(ctx context.Context, sc middleware.StoreContext, activeOnly *bool) ([]Category, error) {
	return s.repo.ListCategories(ctx, sc, activeOnly)
}

// GetCategory returns a single store-scoped category.
func (s *Service) GetCategory(ctx context.Context, sc middleware.StoreContext, categoryID string) (Category, error) {
	normID, ok := stores.NormalizeUUID(categoryID)
	if !ok {
		return Category{}, fmt.Errorf("%w: valid category id is required", ErrInvalidInput)
	}
	return s.repo.GetCategory(ctx, sc, normID)
}

// UpdateCategory validates and updates a category in the authorized store.
func (s *Service) UpdateCategory(ctx context.Context, sc middleware.StoreContext, categoryID string, input UpdateCategoryInput) (Category, error) {
	normID, ok := stores.NormalizeUUID(categoryID)
	if !ok {
		return Category{}, fmt.Errorf("%w: valid category id is required", ErrInvalidInput)
	}
	if !input.ClearParent && input.ParentID == nil && input.Name == nil && input.Slug == nil &&
		input.Description == nil && !input.ClearImage && input.ImageURL == nil && input.SortOrder == nil && input.IsActive == nil {
		return Category{}, fmt.Errorf("%w: at least one updatable field is required", ErrInvalidInput)
	}

	var sanitized UpdateCategoryInput
	sanitized.ClearParent = input.ClearParent
	sanitized.ClearImage = input.ClearImage
	sanitized.SortOrder = input.SortOrder
	sanitized.IsActive = input.IsActive

	if !input.ClearParent && input.ParentID != nil {
		pid, ok := stores.NormalizeUUID(*input.ParentID)
		if !ok {
			return Category{}, fmt.Errorf("%w: valid parent_id is required", ErrInvalidInput)
		}
		sanitized.ParentID = &pid
	}
	if input.Name != nil {
		v, err := stores.NormalizeName(*input.Name, "name")
		if err != nil {
			return Category{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		sanitized.Name = &v
	}
	if input.Slug != nil {
		v, err := stores.NormalizeSlug(*input.Slug, "slug")
		if err != nil {
			return Category{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		sanitized.Slug = &v
	}
	if input.Description != nil {
		v, err := normalizeOptionalText(*input.Description, "description", maxDescLength)
		if err != nil {
			return Category{}, err
		}
		sanitized.Description = &v
	}
	if !input.ClearImage && input.ImageURL != nil {
		v, err := NormalizeImageURL(*input.ImageURL)
		if err != nil {
			return Category{}, err
		}
		sanitized.ImageURL = &v
	}

	cat, err := s.repo.UpdateCategory(ctx, sc, normID, sanitized)
	if err != nil {
		return Category{}, err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
	return cat, nil
}

// ArchiveCategory deactivates a category safely.
func (s *Service) ArchiveCategory(ctx context.Context, sc middleware.StoreContext, categoryID string) error {
	normID, ok := stores.NormalizeUUID(categoryID)
	if !ok {
		return fmt.Errorf("%w: valid category id is required", ErrInvalidInput)
	}
	if err := s.repo.ArchiveCategory(ctx, sc, normID); err != nil {
		return err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
	return nil
}

// CreateProduct validates simple/variable product rules, pricing, SKU, and initial stock.
func (s *Service) CreateProduct(ctx context.Context, sc middleware.StoreContext, input CreateProductInput) (Product, error) {
	name, err := stores.NormalizeName(input.Name, "name")
	if err != nil {
		return Product{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	slug, err := stores.NormalizeSlug(input.Slug, "slug")
	if err != nil {
		return Product{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	desc, err := normalizeOptionalText(input.Description, "description", maxDescLength)
	if err != nil {
		return Product{}, err
	}
	shortDesc, err := normalizeOptionalText(input.ShortDescription, "short_description", maxShortDescLength)
	if err != nil {
		return Product{}, err
	}
	seoTitle, err := normalizeOptionalText(input.SEOTitle, "seo_title", maxSEOTitleLength)
	if err != nil {
		return Product{}, err
	}
	seoDesc, err := normalizeOptionalText(input.SEODescription, "seo_description", maxSEODescLength)
	if err != nil {
		return Product{}, err
	}

	status := ProductStatusDraft
	if strings.TrimSpace(input.Status) != "" {
		status, err = NormalizeProductStatus(input.Status)
		if err != nil {
			return Product{}, err
		}
	}

	pType, err := NormalizeProductType(input.ProductType)
	if err != nil {
		return Product{}, err
	}

	brand, err := normalizeOptionalPointer(input.Brand, "brand", maxBrandLength)
	if err != nil {
		return Product{}, err
	}
	categoryIDs, err := normalizeCategoryIDs(input.CategoryIDs)
	if err != nil {
		return Product{}, err
	}

	var sku, price, compareAt *string
	switch pType {
	case ProductTypeSimple:
		if input.SKU == nil {
			return Product{}, fmt.Errorf("%w: sku is required for simple products", ErrInvalidInput)
		}
		normSKU, err := NormalizeSKU(*input.SKU)
		if err != nil {
			return Product{}, err
		}
		sku = &normSKU

		if input.Price == nil {
			return Product{}, fmt.Errorf("%w: price is required for simple products", ErrInvalidInput)
		}
		normPrice, _, err := ParseDecimalPrice(*input.Price, "price")
		if err != nil {
			return Product{}, err
		}
		price = &normPrice

		if input.CompareAtPrice != nil && strings.TrimSpace(*input.CompareAtPrice) != "" {
			normCompare, err := ValidateCompareAtPrice(normPrice, *input.CompareAtPrice)
			if err != nil {
				return Product{}, err
			}
			compareAt = &normCompare
		}

		allowNeg := input.AllowNegative != nil && *input.AllowNegative
		if !allowNeg && input.InitialStock < 0 {
			return Product{}, fmt.Errorf("%w: initial_stock cannot be negative unless allow_negative is enabled", ErrInvalidInput)
		}
		if input.WeightGrams != nil && *input.WeightGrams < 0 {
			return Product{}, fmt.Errorf("%w: weight_grams must be non-negative", ErrInvalidInput)
		}

	case ProductTypeVariable:
		if (input.SKU != nil && strings.TrimSpace(*input.SKU) != "") ||
			(input.Price != nil && strings.TrimSpace(*input.Price) != "") ||
			(input.CompareAtPrice != nil && strings.TrimSpace(*input.CompareAtPrice) != "") ||
			input.WeightGrams != nil {
			return Product{}, fmt.Errorf("%w: variable products must define SKU, pricing, and weight on variants, not at product level", ErrInvalidInput)
		}
		if input.InitialStock != 0 {
			return Product{}, fmt.Errorf("%w: variable products must configure initial_stock per variant", ErrInvalidInput)
		}
	}

	prod, err := s.repo.CreateProduct(ctx, sc, CreateProductInput{
		Name:             name,
		Slug:             slug,
		Description:      desc,
		ShortDescription: shortDesc,
		Status:           string(status),
		ProductType:      string(pType),
		Brand:            brand,
		SKU:              sku,
		Price:            price,
		CompareAtPrice:   compareAt,
		WeightGrams:      input.WeightGrams,
		SEOTitle:         seoTitle,
		SEODescription:   seoDesc,
		CategoryIDs:      categoryIDs,
		InitialStock:     input.InitialStock,
		TrackInventory:   input.TrackInventory,
		AllowNegative:    input.AllowNegative,
	})
	if err != nil {
		return Product{}, err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
	return prod, nil
}

// ListProducts returns filtered paginated products for the authorized store.
func (s *Service) ListProducts(ctx context.Context, sc middleware.StoreContext, filter ProductFilter) ([]Product, PageMeta, error) {
	norm, err := NormalizeProductFilter(filter, true)
	if err != nil {
		return nil, PageMeta{}, err
	}
	items, meta, err := s.repo.ListProducts(ctx, sc, norm)
	if err != nil {
		return nil, PageMeta{}, err
	}
	for i := range items {
		s.qualifyProductMedia(items[i].Images)
	}
	return items, meta, nil
}

// GetProduct returns one store-scoped product with categories, variants, and attached images.
func (s *Service) GetProduct(ctx context.Context, sc middleware.StoreContext, productID string) (Product, error) {
	normID, ok := stores.NormalizeUUID(productID)
	if !ok {
		return Product{}, fmt.Errorf("%w: valid product id is required", ErrInvalidInput)
	}
	p, err := s.repo.GetProduct(ctx, sc, normID)
	if err != nil {
		return Product{}, err
	}
	s.qualifyProductMedia(p.Images)
	return p, nil
}

// UpdateProduct validates and applies partial updates to a store-scoped product.
func (s *Service) UpdateProduct(ctx context.Context, sc middleware.StoreContext, productID string, input UpdateProductInput) (Product, error) {
	normID, ok := stores.NormalizeUUID(productID)
	if !ok {
		return Product{}, fmt.Errorf("%w: valid product id is required", ErrInvalidInput)
	}
	if input.Name == nil && input.Slug == nil && input.Description == nil && input.ShortDescription == nil &&
		input.Status == nil && input.Brand == nil && !input.ClearBrand && input.SKU == nil && input.Price == nil &&
		input.CompareAtPrice == nil && !input.ClearCompareAtPrice && input.WeightGrams == nil && !input.ClearWeight &&
		input.SEOTitle == nil && input.SEODescription == nil &&
		!input.ReplaceCategories {
		return Product{}, fmt.Errorf("%w: at least one updatable field is required", ErrInvalidInput)
	}

	sanitized := UpdateProductInput{
		ClearBrand:          input.ClearBrand,
		ClearCompareAtPrice: input.ClearCompareAtPrice,
		ClearWeight:         input.ClearWeight,
		ReplaceCategories:   input.ReplaceCategories,
	}

	if input.Name != nil {
		v, err := stores.NormalizeName(*input.Name, "name")
		if err != nil {
			return Product{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		sanitized.Name = &v
	}
	if input.Slug != nil {
		v, err := stores.NormalizeSlug(*input.Slug, "slug")
		if err != nil {
			return Product{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		sanitized.Slug = &v
	}
	if input.Description != nil {
		v, err := normalizeOptionalText(*input.Description, "description", maxDescLength)
		if err != nil {
			return Product{}, err
		}
		sanitized.Description = &v
	}
	if input.ShortDescription != nil {
		v, err := normalizeOptionalText(*input.ShortDescription, "short_description", maxShortDescLength)
		if err != nil {
			return Product{}, err
		}
		sanitized.ShortDescription = &v
	}
	if input.Status != nil {
		st, err := NormalizeProductStatus(*input.Status)
		if err != nil {
			return Product{}, err
		}
		v := string(st)
		sanitized.Status = &v
	}
	if !input.ClearBrand && input.Brand != nil {
		v, err := normalizeOptionalPointer(input.Brand, "brand", maxBrandLength)
		if err != nil {
			return Product{}, err
		}
		sanitized.Brand = v
	}
	if input.SKU != nil {
		v, err := NormalizeSKU(*input.SKU)
		if err != nil {
			return Product{}, err
		}
		sanitized.SKU = &v
	}
	if input.Price != nil {
		v, _, err := ParseDecimalPrice(*input.Price, "price")
		if err != nil {
			return Product{}, err
		}
		sanitized.Price = &v
	}
	if !input.ClearCompareAtPrice && input.CompareAtPrice != nil {
		v, _, err := ParseDecimalPrice(*input.CompareAtPrice, "compare_at_price")
		if err != nil {
			return Product{}, err
		}
		sanitized.CompareAtPrice = &v
	}
	if !input.ClearWeight && input.WeightGrams != nil {
		if *input.WeightGrams < 0 {
			return Product{}, fmt.Errorf("%w: weight_grams must be non-negative", ErrInvalidInput)
		}
		sanitized.WeightGrams = input.WeightGrams
	}
	if input.SEOTitle != nil {
		v, err := normalizeOptionalText(*input.SEOTitle, "seo_title", maxSEOTitleLength)
		if err != nil {
			return Product{}, err
		}
		sanitized.SEOTitle = &v
	}
	if input.SEODescription != nil {
		v, err := normalizeOptionalText(*input.SEODescription, "seo_description", maxSEODescLength)
		if err != nil {
			return Product{}, err
		}
		sanitized.SEODescription = &v
	}
	if input.ReplaceCategories {
		cats, err := normalizeCategoryIDs(input.CategoryIDs)
		if err != nil {
			return Product{}, err
		}
		sanitized.CategoryIDs = cats
	}

	prod, err := s.repo.UpdateProduct(ctx, sc, normID, sanitized)
	if err != nil {
		return Product{}, err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
	return prod, nil
}

// ArchiveProduct safely archives a product.
func (s *Service) ArchiveProduct(ctx context.Context, sc middleware.StoreContext, productID string) error {
	normID, ok := stores.NormalizeUUID(productID)
	if !ok {
		return fmt.Errorf("%w: valid product id is required", ErrInvalidInput)
	}
	if err := s.repo.ArchiveProduct(ctx, sc, normID); err != nil {
		return err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
	return nil
}

// CreateVariant validates variant options, pricing, SKU, and initial stock before creation.
func (s *Service) CreateVariant(ctx context.Context, sc middleware.StoreContext, productID string, input CreateVariantInput) (ProductVariant, error) {
	normProdID, ok := stores.NormalizeUUID(productID)
	if !ok {
		return ProductVariant{}, fmt.Errorf("%w: valid product id is required", ErrInvalidInput)
	}
	sku, err := NormalizeSKU(input.SKU)
	if err != nil {
		return ProductVariant{}, err
	}
	price, _, err := ParseDecimalPrice(input.Price, "price")
	if err != nil {
		return ProductVariant{}, err
	}
	var compareAt *string
	if input.CompareAtPrice != nil && strings.TrimSpace(*input.CompareAtPrice) != "" {
		normCompare, err := ValidateCompareAtPrice(price, *input.CompareAtPrice)
		if err != nil {
			return ProductVariant{}, err
		}
		compareAt = &normCompare
	}
	if input.WeightGrams != nil && *input.WeightGrams < 0 {
		return ProductVariant{}, fmt.Errorf("%w: weight_grams must be non-negative", ErrInvalidInput)
	}
	status := VariantStatusActive
	if strings.TrimSpace(input.Status) != "" {
		status, err = NormalizeVariantStatus(input.Status)
		if err != nil {
			return ProductVariant{}, err
		}
	}
	optsJSON, optionSig, err := NormalizeVariantOptions(input.Options)
	if err != nil {
		return ProductVariant{}, err
	}
	allowNeg := input.AllowNegative != nil && *input.AllowNegative
	if !allowNeg && input.InitialStock < 0 {
		return ProductVariant{}, fmt.Errorf("%w: initial_stock cannot be negative unless allow_negative is enabled", ErrInvalidInput)
	}

	v, err := s.repo.CreateVariant(ctx, sc, normProdID, CreateVariantInput{
		SKU:            sku,
		Price:          price,
		CompareAtPrice: compareAt,
		WeightGrams:    input.WeightGrams,
		Status:         string(status),
		InitialStock:   input.InitialStock,
		TrackInventory: input.TrackInventory,
		AllowNegative:  input.AllowNegative,
	}, optsJSON, optionSig)
	if err != nil {
		return ProductVariant{}, err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
	return v, nil
}

// ListVariants returns all variants for a variable product.
func (s *Service) ListVariants(ctx context.Context, sc middleware.StoreContext, productID string) ([]ProductVariant, error) {
	normProdID, ok := stores.NormalizeUUID(productID)
	if !ok {
		return nil, fmt.Errorf("%w: valid product id is required", ErrInvalidInput)
	}
	return s.repo.ListVariants(ctx, sc, normProdID)
}

// GetVariant returns one variant of a variable product.
func (s *Service) GetVariant(ctx context.Context, sc middleware.StoreContext, productID, variantID string) (ProductVariant, error) {
	normProdID, ok := stores.NormalizeUUID(productID)
	if !ok {
		return ProductVariant{}, fmt.Errorf("%w: valid product id is required", ErrInvalidInput)
	}
	normVarID, ok := stores.NormalizeUUID(variantID)
	if !ok {
		return ProductVariant{}, fmt.Errorf("%w: valid variant id is required", ErrInvalidInput)
	}
	return s.repo.GetVariant(ctx, sc, normProdID, normVarID)
}

// UpdateVariant validates and updates one variant of a variable product.
func (s *Service) UpdateVariant(ctx context.Context, sc middleware.StoreContext, productID, variantID string, input UpdateVariantInput) (ProductVariant, error) {
	normProdID, ok := stores.NormalizeUUID(productID)
	if !ok {
		return ProductVariant{}, fmt.Errorf("%w: valid product id is required", ErrInvalidInput)
	}
	normVarID, ok := stores.NormalizeUUID(variantID)
	if !ok {
		return ProductVariant{}, fmt.Errorf("%w: valid variant id is required", ErrInvalidInput)
	}
	if input.SKU == nil && input.Price == nil && input.CompareAtPrice == nil && !input.ClearCompareAtPrice &&
		input.WeightGrams == nil && !input.ClearWeight && input.Status == nil && input.Options == nil {
		return ProductVariant{}, fmt.Errorf("%w: at least one updatable field is required", ErrInvalidInput)
	}

	sanitized := UpdateVariantInput{
		ClearCompareAtPrice: input.ClearCompareAtPrice,
		ClearWeight:         input.ClearWeight,
	}
	if input.SKU != nil {
		v, err := NormalizeSKU(*input.SKU)
		if err != nil {
			return ProductVariant{}, err
		}
		sanitized.SKU = &v
	}
	if input.Price != nil {
		v, _, err := ParseDecimalPrice(*input.Price, "price")
		if err != nil {
			return ProductVariant{}, err
		}
		sanitized.Price = &v
	}
	if !input.ClearCompareAtPrice && input.CompareAtPrice != nil {
		v, _, err := ParseDecimalPrice(*input.CompareAtPrice, "compare_at_price")
		if err != nil {
			return ProductVariant{}, err
		}
		sanitized.CompareAtPrice = &v
	}
	if !input.ClearWeight && input.WeightGrams != nil {
		if *input.WeightGrams < 0 {
			return ProductVariant{}, fmt.Errorf("%w: weight_grams must be non-negative", ErrInvalidInput)
		}
		sanitized.WeightGrams = input.WeightGrams
	}
	if input.Status != nil {
		st, err := NormalizeVariantStatus(*input.Status)
		if err != nil {
			return ProductVariant{}, err
		}
		v := string(st)
		sanitized.Status = &v
	}
	var optsJSON []byte
	var optionSig string
	if input.Options != nil {
		var err error
		optsJSON, optionSig, err = NormalizeVariantOptions(input.Options)
		if err != nil {
			return ProductVariant{}, err
		}
	}

	v, err := s.repo.UpdateVariant(ctx, sc, normProdID, normVarID, sanitized, optsJSON, optionSig)
	if err != nil {
		return ProductVariant{}, err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
	return v, nil
}

// ArchiveVariant safely archives a product variant.
func (s *Service) ArchiveVariant(ctx context.Context, sc middleware.StoreContext, productID, variantID string) error {
	normProdID, ok := stores.NormalizeUUID(productID)
	if !ok {
		return fmt.Errorf("%w: valid product id is required", ErrInvalidInput)
	}
	normVarID, ok := stores.NormalizeUUID(variantID)
	if !ok {
		return fmt.Errorf("%w: valid variant id is required", ErrInvalidInput)
	}
	if err := s.repo.ArchiveVariant(ctx, sc, normProdID, normVarID); err != nil {
		return err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
	return nil
}

// ListProductMedia returns verified media assets attached to productID.
func (s *Service) ListProductMedia(ctx context.Context, sc middleware.StoreContext, productID string) ([]ProductMedia, error) {
	normProdID, ok := stores.NormalizeUUID(productID)
	if !ok {
		return nil, fmt.Errorf("%w: valid product id is required", ErrInvalidInput)
	}
	items, err := s.repo.ListProductMedia(ctx, sc, normProdID)
	if err != nil {
		return nil, err
	}
	s.qualifyProductMedia(items)
	return items, nil
}

// AttachProductMedia attaches a ready store media record to productID.
func (s *Service) AttachProductMedia(ctx context.Context, sc middleware.StoreContext, productID string, input AttachProductMediaInput) (ProductMedia, error) {
	normProdID, ok := stores.NormalizeUUID(productID)
	if !ok {
		return ProductMedia{}, fmt.Errorf("%w: valid product id is required", ErrInvalidInput)
	}
	normMediaID, ok := stores.NormalizeUUID(input.MediaID)
	if !ok {
		return ProductMedia{}, fmt.Errorf("%w: valid media_id is required", ErrInvalidInput)
	}
	if input.Position != nil && *input.Position < 0 {
		return ProductMedia{}, fmt.Errorf("%w: position must be non-negative", ErrInvalidInput)
	}
	pm, err := s.repo.AttachProductMedia(ctx, sc, normProdID, AttachProductMediaInput{
		MediaID:   normMediaID,
		Position:  input.Position,
		IsPrimary: input.IsPrimary,
	})
	if err != nil {
		return ProductMedia{}, err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
	slice := []ProductMedia{pm}
	s.qualifyProductMedia(slice)
	return slice[0], nil
}

// UpdateProductMedia updates position or primary flag on an attached product media record.
func (s *Service) UpdateProductMedia(ctx context.Context, sc middleware.StoreContext, productID, mediaID string, input UpdateProductMediaInput) (ProductMedia, error) {
	normProdID, ok := stores.NormalizeUUID(productID)
	if !ok {
		return ProductMedia{}, fmt.Errorf("%w: valid product id is required", ErrInvalidInput)
	}
	normMediaID, ok := stores.NormalizeUUID(mediaID)
	if !ok {
		return ProductMedia{}, fmt.Errorf("%w: valid media id is required", ErrInvalidInput)
	}
	if input.Position == nil && input.IsPrimary == nil {
		return ProductMedia{}, fmt.Errorf("%w: at least one of position or is_primary is required", ErrInvalidInput)
	}
	if input.Position != nil && *input.Position < 0 {
		return ProductMedia{}, fmt.Errorf("%w: position must be non-negative", ErrInvalidInput)
	}
	pm, err := s.repo.UpdateProductMedia(ctx, sc, normProdID, normMediaID, input)
	if err != nil {
		return ProductMedia{}, err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
	slice := []ProductMedia{pm}
	s.qualifyProductMedia(slice)
	return slice[0], nil
}

// DetachProductMedia removes a product-media link without deleting the library asset.
func (s *Service) DetachProductMedia(ctx context.Context, sc middleware.StoreContext, productID, mediaID string) error {
	normProdID, ok := stores.NormalizeUUID(productID)
	if !ok {
		return fmt.Errorf("%w: valid product id is required", ErrInvalidInput)
	}
	normMediaID, ok := stores.NormalizeUUID(mediaID)
	if !ok {
		return fmt.Errorf("%w: valid media id is required", ErrInvalidInput)
	}
	if err := s.repo.DetachProductMedia(ctx, sc, normProdID, normMediaID); err != nil {
		return err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
	return nil
}

func (s *Service) canonicalFilterKey(prefix string, f ProductFilter) string {
	minP, maxP := "", ""
	if f.MinPrice != nil {
		minP = *f.MinPrice
	}
	if f.MaxPrice != nil {
		maxP = *f.MaxPrice
	}
	return fmt.Sprintf("%s|base=%s|p=%d|l=%d|q=%s|c=%s|s=%s|min=%s|max=%s",
		prefix, s.mediaPublicBaseURL, f.Page, f.Limit, f.Search, f.CategorySlug, f.Sort, minP, maxP)
}

func shouldSkipListCache(f ProductFilter) bool {
	if len([]rune(f.Search)) > maxCachedSearchLength {
		return true
	}
	if f.Page > maxCachedPaginationDepth {
		return true
	}
	return false
}

// ListPublicProducts resolves the verified storefront host and returns active public products.
func (s *Service) ListPublicProducts(ctx context.Context, host string, filter ProductFilter) ([]PublicProduct, PageMeta, error) {
	tc, err := s.resolveTenantContext(ctx, host)
	if err != nil {
		return nil, PageMeta{}, err
	}
	norm, err := NormalizeProductFilter(filter, false)
	if err != nil {
		return nil, PageMeta{}, err
	}
	skip := shouldSkipListCache(norm)
	var cacheKey string
	if s.cacheHelper != nil && s.cacheHelper.Enabled() && !skip {
		ver, _ := s.cacheHelper.GetVersion(ctx, productListCacheName, tc.StoreID, catalogCacheScope)
		cacheKey, _ = cache.StoreDataKey(s.cacheHelper.Prefix(), tc.StoreID, catalogCacheScope, ver, s.canonicalFilterKey("products", norm))
	}
	page, _, err := cache.GetOrLoad(ctx, s.cacheHelper, productListCacheName, cacheKey, s.cacheTTLs.ProductListTTL, skip, func(loadCtx context.Context) (cachedProductPage, error) {
		items, meta, dbErr := s.repo.ListPublicProducts(loadCtx, tc, norm)
		if dbErr != nil {
			return cachedProductPage{}, dbErr
		}
		for i := range items {
			s.qualifyPublicProduct(&items[i])
		}
		return cachedProductPage{Items: items, Meta: meta}, nil
	})
	if err != nil {
		return nil, PageMeta{}, err
	}
	return page.Items, page.Meta, nil
}

// GetPublicProductBySlug resolves the verified storefront host and returns one active public product.
func (s *Service) GetPublicProductBySlug(ctx context.Context, host, slug string) (PublicProduct, error) {
	tc, err := s.resolveTenantContext(ctx, host)
	if err != nil {
		return PublicProduct{}, err
	}
	normSlug, err := stores.NormalizeSlug(slug, "slug")
	if err != nil {
		return PublicProduct{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	var cacheKey string
	if s.cacheHelper != nil && s.cacheHelper.Enabled() {
		ver, _ := s.cacheHelper.GetVersion(ctx, productDetailCacheName, tc.StoreID, catalogCacheScope)
		canonical := fmt.Sprintf("product|base=%s|slug=%s", s.mediaPublicBaseURL, normSlug)
		cacheKey, _ = cache.StoreDataKey(s.cacheHelper.Prefix(), tc.StoreID, catalogCacheScope, ver, canonical)
	}
	item, _, err := cache.GetOrLoad(ctx, s.cacheHelper, productDetailCacheName, cacheKey, s.cacheTTLs.ProductDetailTTL, false, func(loadCtx context.Context) (PublicProduct, error) {
		p, dbErr := s.repo.GetPublicProductBySlug(loadCtx, tc, normSlug)
		if dbErr != nil {
			return PublicProduct{}, dbErr
		}
		s.qualifyPublicProduct(&p)
		return p, nil
	})
	if err != nil {
		return PublicProduct{}, err
	}
	return item, nil
}

// ListPublicCategories resolves the verified storefront host and returns active public categories.
func (s *Service) ListPublicCategories(ctx context.Context, host string) ([]PublicCategory, error) {
	tc, err := s.resolveTenantContext(ctx, host)
	if err != nil {
		return nil, err
	}
	var cacheKey string
	if s.cacheHelper != nil && s.cacheHelper.Enabled() {
		ver, _ := s.cacheHelper.GetVersion(ctx, categoriesCacheName, tc.StoreID, catalogCacheScope)
		canonical := fmt.Sprintf("categories|base=%s", s.mediaPublicBaseURL)
		cacheKey, _ = cache.StoreDataKey(s.cacheHelper.Prefix(), tc.StoreID, catalogCacheScope, ver, canonical)
	}
	cats, _, err := cache.GetOrLoad(ctx, s.cacheHelper, categoriesCacheName, cacheKey, s.cacheTTLs.CategoriesTTL, false, func(loadCtx context.Context) ([]PublicCategory, error) {
		return s.repo.ListPublicCategories(loadCtx, tc)
	})
	if err != nil {
		return nil, err
	}
	return cats, nil
}

// ListPublicCategoryProducts resolves the verified storefront host and returns active products for categorySlug.
func (s *Service) ListPublicCategoryProducts(ctx context.Context, host, categorySlug string, filter ProductFilter) ([]PublicProduct, PageMeta, error) {
	tc, err := s.resolveTenantContext(ctx, host)
	if err != nil {
		return nil, PageMeta{}, err
	}
	normCatSlug, err := stores.NormalizeSlug(categorySlug, "slug")
	if err != nil {
		return nil, PageMeta{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	normFilter, err := NormalizeProductFilter(filter, false)
	if err != nil {
		return nil, PageMeta{}, err
	}
	skip := shouldSkipListCache(normFilter)
	var cacheKey string
	if s.cacheHelper != nil && s.cacheHelper.Enabled() && !skip {
		ver, _ := s.cacheHelper.GetVersion(ctx, productListCacheName, tc.StoreID, catalogCacheScope)
		cacheKey, _ = cache.StoreDataKey(s.cacheHelper.Prefix(), tc.StoreID, catalogCacheScope, ver, s.canonicalFilterKey("cat:"+normCatSlug, normFilter))
	}
	page, _, err := cache.GetOrLoad(ctx, s.cacheHelper, productListCacheName, cacheKey, s.cacheTTLs.ProductListTTL, skip, func(loadCtx context.Context) (cachedProductPage, error) {
		items, meta, dbErr := s.repo.ListPublicCategoryProducts(loadCtx, tc, normCatSlug, normFilter)
		if dbErr != nil {
			return cachedProductPage{}, dbErr
		}
		for i := range items {
			s.qualifyPublicProduct(&items[i])
		}
		return cachedProductPage{Items: items, Meta: meta}, nil
	})
	if err != nil {
		return nil, PageMeta{}, err
	}
	return page.Items, page.Meta, nil
}

func (s *Service) resolveTenantContext(ctx context.Context, host string) (database.TenantContext, error) {
	resolved, err := s.resolver.ResolvePublicStore(ctx, host)
	if err != nil {
		switch {
		case errors.Is(err, stores.ErrInvalidInput):
			return database.TenantContext{}, fmt.Errorf("%w: valid Host header is required", ErrInvalidInput)
		case errors.Is(err, stores.ErrNotFound):
			return database.TenantContext{}, ErrNotFound
		default:
			return database.TenantContext{}, err
		}
	}
	return database.TenantContext{
		TenantID: resolved.TenantID,
		StoreID:  resolved.StoreID,
	}, nil
}
