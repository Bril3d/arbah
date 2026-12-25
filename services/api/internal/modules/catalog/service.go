package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
)

// Service implements business rules and validation for catalog and public storefront endpoints.
type Service struct {
	repo               Repository
	resolver           StoreResolver
	mediaPublicBaseURL string
}

// NewService constructs a catalog Service.
func NewService(repo Repository, resolver StoreResolver) (*Service, error) {
	if repo == nil {
		return nil, errors.New("catalog: repository must not be nil")
	}
	if resolver == nil {
		return nil, errors.New("catalog: store resolver must not be nil")
	}
	return &Service{repo: repo, resolver: resolver}, nil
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

	return s.repo.CreateCategory(ctx, sc, CreateCategoryInput{
		ParentID:    parentID,
		Name:        name,
		Slug:        slug,
		Description: desc,
		ImageURL:    imageURL,
		SortOrder:   input.SortOrder,
		IsActive:    input.IsActive,
	})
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

	return s.repo.UpdateCategory(ctx, sc, normID, sanitized)
}

// ArchiveCategory deactivates a category safely.
func (s *Service) ArchiveCategory(ctx context.Context, sc middleware.StoreContext, categoryID string) error {
	normID, ok := stores.NormalizeUUID(categoryID)
	if !ok {
		return fmt.Errorf("%w: valid category id is required", ErrInvalidInput)
	}
	return s.repo.ArchiveCategory(ctx, sc, normID)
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

	return s.repo.CreateProduct(ctx, sc, CreateProductInput{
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

	return s.repo.UpdateProduct(ctx, sc, normID, sanitized)
}

// ArchiveProduct safely archives a product.
func (s *Service) ArchiveProduct(ctx context.Context, sc middleware.StoreContext, productID string) error {
	normID, ok := stores.NormalizeUUID(productID)
	if !ok {
		return fmt.Errorf("%w: valid product id is required", ErrInvalidInput)
	}
	return s.repo.ArchiveProduct(ctx, sc, normID)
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

	return s.repo.CreateVariant(ctx, sc, normProdID, CreateVariantInput{
		SKU:            sku,
		Price:          price,
		CompareAtPrice: compareAt,
		WeightGrams:    input.WeightGrams,
		Status:         string(status),
		InitialStock:   input.InitialStock,
		TrackInventory: input.TrackInventory,
		AllowNegative:  input.AllowNegative,
	}, optsJSON, optionSig)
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

	return s.repo.UpdateVariant(ctx, sc, normProdID, normVarID, sanitized, optsJSON, optionSig)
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
	return s.repo.ArchiveVariant(ctx, sc, normProdID, normVarID)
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
	return s.repo.DetachProductMedia(ctx, sc, normProdID, normMediaID)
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
	items, meta, err := s.repo.ListPublicProducts(ctx, tc, norm)
	if err != nil {
		return nil, PageMeta{}, err
	}
	for i := range items {
		s.qualifyPublicProduct(&items[i])
	}
	return items, meta, nil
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
	item, err := s.repo.GetPublicProductBySlug(ctx, tc, normSlug)
	if err != nil {
		return PublicProduct{}, err
	}
	s.qualifyPublicProduct(&item)
	return item, nil
}

// ListPublicCategories resolves the verified storefront host and returns active public categories.
func (s *Service) ListPublicCategories(ctx context.Context, host string) ([]PublicCategory, error) {
	tc, err := s.resolveTenantContext(ctx, host)
	if err != nil {
		return nil, err
	}
	return s.repo.ListPublicCategories(ctx, tc)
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
	items, meta, err := s.repo.ListPublicCategoryProducts(ctx, tc, normCatSlug, normFilter)
	if err != nil {
		return nil, PageMeta{}, err
	}
	for i := range items {
		s.qualifyPublicProduct(&items[i])
	}
	return items, meta, nil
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
