package image

import (
	"net/http"

	"github.com/setto-labs/partner-server/internal/auth"
	"github.com/setto-labs/partner-server/internal/contentconfig"
	pberr "github.com/setto-labs/setto-proto/gen/error"
	"github.com/setto-labs/server-modules-go/util"
)

// UploadProductMain handles POST /api/my/products/{product_id}/main-images
// Request: multipart/form-data
// - file: Image file (1024x1280 PNG/JPEG/GIF, 4:5 비율)
//
// 처리 순서:
// 1. 상품 소유권 확인
// 2. 이미지 개수 확인 (max 미만인지)
// 3. 파일 검증 (magic bytes, 정확한 크기 1024x1280)
// 4. S3 업로드
// 5. DB array에 append
// 6. 업데이트된 상품 반환
func (h *Handler) UploadProductMain(w http.ResponseWriter, r *http.Request) {
	userID := auth.GetUserID(r.Context())
	productID := r.PathValue("product_id")

	// 1. Validate product_id format (ULID)
	if !util.IsValidULID(productID) {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_ID.String(), "Invalid product ID format")
		return
	}

	// 2. Parse multipart form (max 5MB for product main)
	spec := contentconfig.ProductMainImageSpec()
	maxSize := int64(spec.MaxFileSizeMB) * 1024 * 1024
	if err := r.ParseMultipartForm(maxSize); err != nil {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_IMAGE_TOO_LARGE.String(), "Request too large")
		return
	}

	// 3. Get product and verify ownership
	productEntity, err := h.productRepo.GetByID(r.Context(), productID)
	if err != nil {
		writeError(w, http.StatusNotFound, pberr.ResourceError_RESOURCE_NOT_FOUND.String(), "Product not found")
		return
	}

	// 4. Verify store ownership (product's store)
	storeEntity, err := h.storeRepo.GetByID(r.Context(), productEntity.StoreID)
	if err != nil {
		writeError(w, http.StatusNotFound, pberr.ResourceError_RESOURCE_NOT_FOUND.String(), "Store not found")
		return
	}
	if storeEntity.UserID != userID {
		writeError(w, http.StatusForbidden, pberr.ResourceError_RESOURCE_FORBIDDEN.String(), "You don't have access to this product")
		return
	}

	// 5. Check image count limit
	maxImages := contentconfig.ProductMainImageURLsMax()
	if len(productEntity.MainImageURLs) >= maxImages {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_IMAGE_LIMIT_EXCEEDED.String(), "Maximum number of main images reached")
		return
	}

	// 6. Get uploaded file
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_REQUIRED_FIELD.String(), "File is required")
		return
	}
	defer file.Close()

	// 7. Validate file (magic bytes, exact dimensions 1024x1280)
	validationResult := ValidateProductMain(file, header)
	if !validationResult.Valid {
		writeError(w, http.StatusBadRequest, validationResult.ErrorCode, validationResult.ErrorMessage)
		return
	}

	// 8. Reset file pointer after validation
	file.Seek(0, 0)

	// 9. Generate S3 key and upload
	key := S3KeyProductMain(productEntity.StoreID, productID, header.Filename)
	uploadedKey, err := h.UploadToS3(r.Context(), key, validationResult.ContentType, file, header.Size)
	if err != nil {
		writeError(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to upload image")
		return
	}

	// 10. Append key to DB (key만 저장)
	updatedProduct, err := h.productRepo.AppendMainImageURL(r.Context(), productID, uploadedKey)
	if err != nil {
		// S3 업로드는 성공했지만 DB 업데이트 실패
		// TODO: 시스템 장애 대응 필요 - orphan 이미지 발생 가능
		h.deleteS3ByKeyWithLogging(r.Context(), uploadedKey)
		writeError(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to save image")
		return
	}

	// 11. Return updated product with full URLs
	writeJSON(w, h.productToResponse(updatedProduct))
}
