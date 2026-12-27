package catalog

import (
	"context"
	"net/http"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/gin-gonic/gin"
)

// GetCategoryTranslations returns localized copy for one authorized store category.
func (s *Service) GetCategoryTranslations(ctx context.Context, sc middleware.StoreContext, categoryID string) (map[string]CategoryTranslation, error) {
	id, ok := stores.NormalizeUUID(categoryID)
	if !ok {
		return nil, ErrInvalidInput
	}
	return s.repo.GetCategoryTranslations(ctx, sc, id)
}

// UpdateCategoryTranslations validates and saves localized copy for a category without mutating other fields.
func (s *Service) UpdateCategoryTranslations(ctx context.Context, sc middleware.StoreContext, categoryID string, raw map[string]CategoryTranslation) (map[string]CategoryTranslation, error) {
	id, ok := stores.NormalizeUUID(categoryID)
	if !ok {
		return nil, ErrInvalidInput
	}
	normalized, err := NormalizeCategoryTranslations(raw)
	if err != nil {
		return nil, err
	}
	updated, err := s.repo.UpdateCategoryTranslations(ctx, sc, id, normalized)
	if err != nil {
		return nil, err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
	if s.cacheHelper != nil && s.cacheHelper.Enabled() {
		_ = s.cacheHelper.BumpVersion(ctx, categoriesCacheName, sc.StoreID, catalogCacheScope)
	}
	return updated, nil
}

// GetProductTranslations returns localized copy for one authorized store product.
func (s *Service) GetProductTranslations(ctx context.Context, sc middleware.StoreContext, productID string) (map[string]ProductTranslation, error) {
	id, ok := stores.NormalizeUUID(productID)
	if !ok {
		return nil, ErrInvalidInput
	}
	return s.repo.GetProductTranslations(ctx, sc, id)
}

// UpdateProductTranslations validates and saves localized copy for a product without mutating SKU, price, stock, or media.
func (s *Service) UpdateProductTranslations(ctx context.Context, sc middleware.StoreContext, productID string, raw map[string]ProductTranslation) (map[string]ProductTranslation, error) {
	id, ok := stores.NormalizeUUID(productID)
	if !ok {
		return nil, ErrInvalidInput
	}
	normalized, err := NormalizeProductTranslations(raw)
	if err != nil {
		return nil, err
	}
	updated, err := s.repo.UpdateProductTranslations(ctx, sc, id, normalized)
	if err != nil {
		return nil, err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
	if s.cacheHelper != nil && s.cacheHelper.Enabled() {
		_ = s.cacheHelper.BumpVersion(ctx, productDetailCacheName, sc.StoreID, catalogCacheScope)
	}
	return updated, nil
}

type updateCategoryTranslationsRequest struct {
	Translations map[string]CategoryTranslation `json:"translations"`
}

type updateProductTranslationsRequest struct {
	Translations map[string]ProductTranslation `json:"translations"`
}

func (h *Handler) handleGetCategoryTranslations(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	tr, err := h.svc.GetCategoryTranslations(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"translations": tr, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleUpdateCategoryTranslations(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req updateCategoryTranslationsRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	tr, err := h.svc.UpdateCategoryTranslations(c.Request.Context(), sc, c.Param("id"), req.Translations)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"translations": tr, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleGetProductTranslations(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	tr, err := h.svc.GetProductTranslations(c.Request.Context(), sc, c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"translations": tr, "request_id": middleware.RequestIDFromGin(c)})
}

func (h *Handler) handleUpdateProductTranslations(c *gin.Context) {
	sc, ok := middleware.StoreContextFromGin(c)
	if !ok {
		middleware.WriteError(c, http.StatusForbidden, "forbidden", "access denied")
		return
	}
	var req updateProductTranslationsRequest
	if !middleware.DecodeStrictJSON(c, &req) {
		return
	}
	tr, err := h.svc.UpdateProductTranslations(c.Request.Context(), sc, c.Param("id"), req.Translations)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"translations": tr, "request_id": middleware.RequestIDFromGin(c)})
}
