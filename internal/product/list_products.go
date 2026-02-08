package product

import (
	"net/http"

	"github.com/setto-labs/partner-server/internal/auth"
	"github.com/setto-labs/partner-server/internal/response"
	pberr "github.com/setto-labs/setto-proto/gen/error"
	"github.com/setto-labs/server-modules-go/util"
)

// toProductResponses converts products to API responses with image URLs resolved.
func (h *Handler) toProductResponses(products []*Product) []ProductResponse {
	result := make([]ProductResponse, len(products))
	for i, p := range products {
		result[i] = ProductResponse{
			ProductID:     p.ProductID,
			StoreID:       p.StoreID,
			Name:          p.Name,
			Description:   p.Description,
			Price:         p.Price,
			MainImageURLs: h.keysToURLs(p.MainImageURLs),
			DetailURLs:    h.keysToURLs(p.DetailURLs),
			Tag:           p.Tag,
			Category:      p.Category,
			Stock:         p.Stock,
			Status:        p.Status,
			CreatedAt:     p.CreatedAt,
			UpdatedAt:     p.UpdatedAt,
		}
	}
	return result
}

// ListByStore handles GET /api/store/{store_id}/products
// Public: 고객이 스토어의 상품 목록을 조회 (active만)
func (h *Handler) ListByStore(w http.ResponseWriter, r *http.Request) {
	storeID := r.PathValue("store_id")

	// 보안: Path Parameter 입력 검증 (Injection 방지)
	if !util.IsValidULID(storeID) {
		response.Error(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_ID.String(), "Invalid store ID format")
		return
	}

	// store_id로 스토어 존재 확인
	_, err := h.storeRepo.GetByID(r.Context(), storeID)
	if err != nil {
		response.Error(w, http.StatusNotFound, pberr.ResourceError_RESOURCE_NOT_FOUND.String(), "Store not found")
		return
	}

	products, err := h.repo.ListByStoreID(r.Context(), storeID, false)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to list products")
		return
	}

	// 가격 정보 포함하여 응답
	productsWithPrice := h.toProductResponses(products)
	response.OK(w, productsWithPrice)
}

// ListMyProducts handles GET /api/my/stores/{store_id}/products
// Protected: 크리에이터가 자신의 스토어 상품 목록 조회 (active + inactive)
func (h *Handler) ListMyProducts(w http.ResponseWriter, r *http.Request) {
	userID := auth.GetUserID(r.Context())
	storeID := r.PathValue("store_id")

	// 보안: Path Parameter 입력 검증 (Injection 방지)
	if !util.IsValidULID(storeID) {
		response.Error(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_ID.String(), "Invalid store ID format")
		return
	}

	// 스토어 소유권 확인
	existingStore, err := h.storeRepo.GetByID(r.Context(), storeID)
	if err != nil {
		response.Error(w, http.StatusNotFound, pberr.ResourceError_RESOURCE_NOT_FOUND.String(), "Store not found")
		return
	}
	if existingStore.UserID != userID {
		response.Error(w, http.StatusForbidden, pberr.ResourceError_RESOURCE_FORBIDDEN.String(), "You don't have access to this store")
		return
	}

	products, err := h.repo.ListByStoreID(r.Context(), storeID, true)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to list products")
		return
	}

	// 가격 정보 포함하여 응답
	productsWithPrice := h.toProductResponses(products)
	response.OK(w, productsWithPrice)
}
