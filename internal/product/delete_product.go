package product

import (
	"net/http"

	"github.com/setto-labs/partner-server/internal/auth"
	"github.com/setto-labs/partner-server/internal/response"
	pberr "github.com/setto-labs/setto-proto/gen/error"
	"github.com/setto-labs/server-modules-go/util"
)

// DeleteProduct handles DELETE /api/my/products/{product_id}
// Protected: 크리에이터가 자신의 상품 삭제
func (h *Handler) DeleteProduct(w http.ResponseWriter, r *http.Request) {
	userID := auth.GetUserID(r.Context())
	productID := r.PathValue("product_id")

	// 보안: Path Parameter 입력 검증 (Injection 방지)
	if !util.IsValidULID(productID) {
		response.Error(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_ID.String(), "Invalid product ID format")
		return
	}

	// 상품 조회
	existingProduct, err := h.repo.GetByID(r.Context(), productID)
	if err != nil {
		response.Error(w, http.StatusNotFound, pberr.ResourceError_RESOURCE_NOT_FOUND.String(), "Product not found")
		return
	}

	// 스토어 소유권 확인 (UserID로 검증)
	existingStore, err := h.storeRepo.GetByID(r.Context(), existingProduct.StoreID)
	if err != nil {
		response.Error(w, http.StatusNotFound, pberr.ResourceError_RESOURCE_NOT_FOUND.String(), "Store not found")
		return
	}
	if existingStore.UserID != userID {
		response.Error(w, http.StatusForbidden, pberr.ResourceError_RESOURCE_FORBIDDEN.String(), "You don't have access to this product")
		return
	}

	if err := h.repo.Delete(r.Context(), productID); err != nil {
		response.Error(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to delete product")
		return
	}

	response.NoContent(w)
}
