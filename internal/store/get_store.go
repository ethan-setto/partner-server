package store

import (
	"net/http"

	"github.com/setto-labs/partner-server/internal/auth"
	"github.com/setto-labs/partner-server/internal/response"
	pberr "github.com/setto-labs/setto-proto/gen/error"
	"github.com/setto-labs/server-modules-go/util"
)

// GetStore handles GET /api/store/{store_id}
// Public: 고객이 스토어 페이지를 조회할 때 사용 (공유 URL)
func (h *Handler) GetStore(w http.ResponseWriter, r *http.Request) {
	storeID := r.PathValue("store_id")

	// 보안: Path Parameter 입력 검증 (Injection 방지)
	if !util.IsValidULID(storeID) {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_ID.String(), "Invalid store ID format")
		return
	}

	store, err := h.repo.GetByID(r.Context(), storeID)
	if err != nil {
		writeError(w, http.StatusNotFound, pberr.ResourceError_RESOURCE_NOT_FOUND.String(), "Store not found")
		return
	}

	response.OK(w, h.storeToResponse(store))
}

// GetMyStore handles GET /api/my/stores/{store_id}
// Protected: 크리에이터가 자신의 스토어 상세 정보를 조회
func (h *Handler) GetMyStore(w http.ResponseWriter, r *http.Request) {
	userID := auth.GetUserID(r.Context())
	storeID := r.PathValue("store_id")

	// 보안: Path Parameter 입력 검증 (Injection 방지)
	if !util.IsValidULID(storeID) {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_ID.String(), "Invalid store ID format")
		return
	}

	store, err := h.repo.GetByID(r.Context(), storeID)
	if err != nil {
		writeError(w, http.StatusNotFound, pberr.ResourceError_RESOURCE_NOT_FOUND.String(), "Store not found")
		return
	}

	// 소유권 확인
	if store.UserID != userID {
		writeError(w, http.StatusForbidden, pberr.ResourceError_RESOURCE_FORBIDDEN.String(), "You don't have access to this store")
		return
	}

	response.OK(w, h.storeToResponse(store))
}
