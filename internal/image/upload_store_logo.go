package image

import (
	"net/http"

	"github.com/setto-labs/partner-server/internal/auth"
	"github.com/setto-labs/partner-server/internal/contentconfig"
	"github.com/setto-labs/partner-server/internal/store"
	pberr "github.com/setto-labs/setto-proto/gen/error"
	"github.com/setto-labs/server-modules-go/util"
)

// UploadStoreLogo handles POST /api/my/stores/{store_id}/logo
// Request: multipart/form-data
// - file: Image file (512x512 PNG/JPEG/GIF)
//
// 처리 순서:
// 1. 스토어 소유권 확인
// 2. 파일 검증 (magic bytes, 정확한 크기 512x512)
// 3. S3 업로드
// 4. DB에 logo_url 업데이트 (덮어쓰기)
// 5. 기존 로고 S3에서 삭제
func (h *Handler) UploadStoreLogo(w http.ResponseWriter, r *http.Request) {
	userID := auth.GetUserID(r.Context())
	storeID := r.PathValue("store_id")

	// 1. Validate store_id format (ULID)
	if !util.IsValidULID(storeID) {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_ID.String(), "Invalid store ID format")
		return
	}

	// 2. Parse multipart form (max 2MB for logo)
	spec := contentconfig.StoreLogoImageSpec()
	maxSize := int64(spec.MaxFileSizeMB) * 1024 * 1024
	if err := r.ParseMultipartForm(maxSize); err != nil {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_IMAGE_TOO_LARGE.String(), "Request too large")
		return
	}

	// 3. Verify store ownership
	storeEntity, err := h.storeRepo.GetByID(r.Context(), storeID)
	if err != nil {
		writeError(w, http.StatusNotFound, pberr.ResourceError_RESOURCE_NOT_FOUND.String(), "Store not found")
		return
	}
	if storeEntity.UserID != userID {
		writeError(w, http.StatusForbidden, pberr.ResourceError_RESOURCE_FORBIDDEN.String(), "You don't have access to this store")
		return
	}

	// 4. Get uploaded file
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_REQUIRED_FIELD.String(), "File is required")
		return
	}
	defer file.Close()

	// 5. Validate file (magic bytes, exact dimensions 512x512)
	validationResult := ValidateStoreLogo(file, header)
	if !validationResult.Valid {
		writeError(w, http.StatusBadRequest, validationResult.ErrorCode, validationResult.ErrorMessage)
		return
	}

	// 6. Reset file pointer after validation
	file.Seek(0, 0)

	// 7. Generate S3 key and upload
	key := S3KeyStoreLogo(storeID, header.Filename)
	uploadedKey, err := h.UploadToS3(r.Context(), key, validationResult.ContentType, file, header.Size)
	if err != nil {
		writeError(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to upload image")
		return
	}

	// 8. 기존 로고 key 저장 (삭제용)
	oldLogoKey := storeEntity.LogoURL // DB에는 key만 저장됨

	// 9. DB에 logo_url(key) 업데이트 (덮어쓰기)
	_, err = h.storeRepo.Update(r.Context(), storeID, &store.UpdateStoreRequest{
		LogoURL: &uploadedKey,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to save image URL")
		return
	}

	// 10. 기존 로고 S3에서 삭제 (DB 업데이트 성공 후)
	if oldLogoKey != "" {
		// 삭제 실패해도 응답은 성공으로 처리 (orphan 이미지는 나중에 정리)
		_ = h.DeleteFromS3ByKey(r.Context(), oldLogoKey)
	}

	// 11. Return the full URL (DB에는 key만 저장, 응답에는 full URL)
	writeJSON(w, UploadResponse{URL: h.KeyToURL(uploadedKey)})
}
