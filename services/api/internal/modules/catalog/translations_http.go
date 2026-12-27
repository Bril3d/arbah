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

// UpdateCategoryTranslations validates and merges localized copy for a category under a row lock
// without modifying other fields or erasing omitted locales.
func (s *Service) UpdateCategoryTranslations(ctx context.Context, sc middleware.StoreContext, categoryID string, raw map[string]CategoryTranslation) (map[string]CategoryTranslation, error) {
	id, ok := stores.NormalizeUUID(categoryID)
	if !ok {
		return nil, ErrInvalidInput
	}
	// Validate upfront before taking a DB lock; MergeCategoryTranslations inside the FOR UPDATE tx
	// preserves omitted locales and deletes locales explicitly sent as all-blank.
	if _, err := NormalizeCategoryTranslations(raw); err != nil {
		return nil, err
	}
	updated, err := s.repo.UpdateCategoryTranslations(ctx, sc, id, raw)
	if err != nil {
		return nil, err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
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

// UpdateProductTranslations validates and merges localized copy for a product under a row lock
// without modifying SKU, price, stock, media, or erasing omitted locales.
func (s *Service) UpdateProductTranslations(ctx context.Context, sc middleware.StoreContext, productID string, raw map[string]ProductTranslation) (map[string]ProductTranslation, error) {
	id, ok := stores.NormalizeUUID(productID)
	if !ok {
		return nil, ErrInvalidInput
	}
	if _, err := NormalizeProductTranslations(raw); err != nil {
		return nil, err
	}
	updated, err := s.repo.UpdateProductTranslations(ctx, sc, id, raw)
	if err != nil {
		return nil, err
	}
	s.invalidateCatalogCache(ctx, sc.StoreID)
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
