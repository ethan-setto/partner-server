package store

import (
	"encoding/json"
	"net/http"
	"unicode/utf8"

	"github.com/setto-labs/partner-server/internal/auth"
	"github.com/setto-labs/partner-server/internal/contentconfig"
	"github.com/setto-labs/partner-server/internal/response"
	pberr "github.com/setto-labs/setto-proto/gen/error"
	"github.com/setto-labs/server-modules-go/util"
)

// UpdateStore handles PUT /api/stores/{store_id}
func (h *Handler) UpdateStore(w http.ResponseWriter, r *http.Request) {
	partnerUserID := auth.GetUserID(r.Context()) // Partner user_id (소유자)
	storeID := r.PathValue("store_id")

	// 보안: Path Parameter 입력 검증 (Injection 방지)
	if !util.IsValidULID(storeID) {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_ID.String(), "Invalid store ID format")
		return
	}

	// 소유권 확인: Store.UserID == Partner user_id
	existingStore, err := h.repo.GetByID(r.Context(), storeID)
	if err != nil {
		writeError(w, http.StatusNotFound, pberr.ResourceError_RESOURCE_NOT_FOUND.String(), "Store not found")
		return
	}
	if existingStore.UserID != partnerUserID {
		writeError(w, http.StatusForbidden, pberr.ResourceError_RESOURCE_FORBIDDEN.String(), "You don't have access to this store")
		return
	}

	var req UpdateStoreRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_REQUEST.String(), "Invalid request body")
		return
	}

	// ===== 입력값 검증 (해킹 방지: 모든 필드 길이 제한) =====
	// Note: utf8.RuneCountInString()으로 문자 수 계산 (바이트 수가 아닌 유니코드 문자 수)
	limits := contentconfig.Limits()
	if req.Name != nil {
		nameLen := utf8.RuneCountInString(*req.Name)
		if nameLen < limits.Store.Name.Min {
			writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_NAME_TOO_SHORT.String(), "Store name too short")
			return
		}
		if nameLen > limits.Store.Name.Max {
			writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_NAME_TOO_LONG.String(), "Store name too long")
			return
		}
	}
	if req.Description != nil && utf8.RuneCountInString(*req.Description) > limits.Store.Description.Max {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_DESCRIPTION_TOO_LONG.String(), "Description too long")
		return
	}
	if req.Category != nil && utf8.RuneCountInString(*req.Category) > limits.Store.Category.Max {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_CATEGORY_TOO_LONG.String(), "Category too long")
		return
	}
	// URL은 ASCII만 허용되므로 len() 사용 가능 (바이트 = 문자)
	if req.LogoURL != nil && len(*req.LogoURL) > limits.URL.Max {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_URL_TOO_LONG.String(), "Logo URL too long")
		return
	}
	if req.BannerURL != nil && len(*req.BannerURL) > limits.URL.Max {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_URL_TOO_LONG.String(), "Banner URL too long")
		return
	}

	// URL prefix 검증 (우리 S3 도메인인지 확인)
	if req.LogoURL != nil && !h.cfg.ValidateImageURL(*req.LogoURL) {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_IMAGE_URL_INVALID.String(), "Invalid logo URL")
		return
	}
	if req.BannerURL != nil && !h.cfg.ValidateImageURL(*req.BannerURL) {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_IMAGE_URL_INVALID.String(), "Invalid banner URL")
		return
	}

	store, err := h.repo.Update(r.Context(), storeID, &req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to update store")
		return
	}

	response.OK(w, h.storeToResponse(store))
}
