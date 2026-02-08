package image

import (
	"encoding/json"
	"net/http"

	"github.com/setto-labs/partner-server/internal/auth"
	"github.com/setto-labs/partner-server/internal/product"
	pberr "github.com/setto-labs/setto-proto/gen/error"
	"github.com/setto-labs/server-modules-go/util"
)

// ReorderProductDetailImages handles PATCH /api/my/products/{product_id}/detail-images
// Request: JSON { "urls": ["url1", "url2", "url3"] }
//
// 처리 순서:
// 1. 상품 소유권 확인
// 2. URL 유효성 검증 (모든 URL이 현재 상품에 존재하는지)
// 3. DB array를 새 순서로 덮어쓰기
// 4. 업데이트된 상품 반환
func (h *Handler) ReorderProductDetailImages(w http.ResponseWriter, r *http.Request) {
	userID := auth.GetUserID(r.Context())
	productID := r.PathValue("product_id")

	// 1. Validate product_id format (ULID)
	if !util.IsValidULID(productID) {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_ID.String(), "Invalid product ID format")
		return
	}

	// 2. Parse request body
	var req ReorderImagesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_REQUEST.String(), "Invalid request body")
		return
	}

	// 3. Basic validation
	if len(req.URLs) == 0 {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_REQUEST.String(), "At least one URL is required")
		return
	}

	// 4. Get product and verify ownership
	productEntity, err := h.productRepo.GetByID(r.Context(), productID)
	if err != nil {
		writeError(w, http.StatusNotFound, pberr.ResourceError_RESOURCE_NOT_FOUND.String(), "Product not found")
		return
	}

	// 5. Verify store ownership
	storeEntity, err := h.storeRepo.GetByID(r.Context(), productEntity.StoreID)
	if err != nil {
		writeError(w, http.StatusNotFound, pberr.ResourceError_RESOURCE_NOT_FOUND.String(), "Store not found")
		return
	}
	if storeEntity.UserID != userID {
		writeError(w, http.StatusForbidden, pberr.ResourceError_RESOURCE_FORBIDDEN.String(), "You don't have access to this product")
		return
	}

	// 6. Convert URLs to keys (클라이언트는 full URL을 보냄)
	keys := h.URLsToKeys(req.URLs)

	// 7. Set new order in DB (validates keys internally)
	updatedProduct, err := h.productRepo.SetDetailURLs(r.Context(), productID, keys)
	if err != nil {
		if err == product.ErrInvalidImageURL {
			writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_IMAGE_URL_INVALID.String(), "URL not found in product images")
			return
		}
		if err == product.ErrDuplicateURL {
			writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_REQUEST.String(), "Duplicate URL in request")
			return
		}
		writeError(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to reorder images")
		return
	}

	// 8. Return updated product with full URLs
	writeJSON(w, h.productToResponse(updatedProduct))
}
