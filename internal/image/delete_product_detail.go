package image

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/setto-labs/partner-server/internal/auth"
	"github.com/setto-labs/partner-server/internal/product"
	pberr "github.com/setto-labs/setto-proto/gen/error"
	"github.com/setto-labs/server-modules-go/util"
)

// DeleteProductDetailImage handles DELETE /api/my/products/{product_id}/detail-images
// Request: JSON { "indexes": [0, 2, 3] }
//
// 처리 순서:
// 1. 상품 소유권 확인
// 2. 인덱스 유효성 검증
// 3. DB array에서 제거 (URL 반환)
// 4. S3에서 삭제 (실패해도 DB는 이미 반영, 로그만 남김)
// 5. 업데이트된 상품 반환
func (h *Handler) DeleteProductDetailImage(w http.ResponseWriter, r *http.Request) {
	userID := auth.GetUserID(r.Context())
	productID := r.PathValue("product_id")

	// 1. Validate product_id format (ULID)
	if !util.IsValidULID(productID) {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_ID.String(), "Invalid product ID format")
		return
	}

	// 2. Parse request body
	var req DeleteImagesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_REQUEST.String(), "Invalid request body")
		return
	}

	// 3. Basic validation
	if len(req.Indexes) == 0 {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_REQUEST.String(), "At least one index is required")
		return
	}
	for _, index := range req.Indexes {
		if index < 0 {
			writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_REQUEST.String(), "Invalid index value")
			return
		}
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

	// 6. Remove from DB (returns removed keys for S3 deletion)
	removedKeys, updatedProduct, err := h.productRepo.RemoveDetailsByIndexes(r.Context(), productID, req.Indexes)
	if err != nil {
		if err == product.ErrInvalidImageIndex {
			writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_REQUEST.String(), "Invalid image index")
			return
		}
		writeError(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to remove images")
		return
	}

	// 7. Delete from S3 (best effort - log errors but don't fail)
	// TODO: 시스템 장애 대응 필요 - S3 삭제 실패 시 orphan 이미지 발생
	for _, key := range removedKeys {
		if err := h.DeleteFromS3ByKey(r.Context(), key); err != nil {
			log.Printf("[ERROR] Failed to delete S3 object: key=%s, err=%v", key, err)
		}
	}

	// 8. Return updated product with full URLs
	writeJSON(w, h.productToResponse(updatedProduct))
}
