package store

import (
	"net/http"

	"github.com/setto-labs/partner-server/internal/auth"
	"github.com/setto-labs/partner-server/internal/response"
	pberr "github.com/setto-labs/setto-proto/gen/error"
	"github.com/setto-labs/server-modules-go/util"
)

// DeleteStore handles DELETE /api/stores/{store_id}
func (h *Handler) DeleteStore(w http.ResponseWriter, r *http.Request) {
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

	if err := h.repo.Delete(r.Context(), storeID); err != nil {
		writeError(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to delete store")
		return
	}

	response.NoContent(w)
}
