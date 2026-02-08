package store

import (
	"net/http"

	"github.com/setto-labs/partner-server/internal/auth"
	"github.com/setto-labs/partner-server/internal/response"
	pberr "github.com/setto-labs/setto-proto/gen/error"
)

// ListMyStores handles GET /api/my/stores
// Returns all stores owned by the authenticated Partner user.
func (h *Handler) ListMyStores(w http.ResponseWriter, r *http.Request) {
	partnerUserID := auth.GetUserID(r.Context()) // Partner user_id (소유자)

	stores, err := h.repo.ListByUserID(r.Context(), partnerUserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to list stores")
		return
	}

	response.OK(w, h.storesToResponses(stores))
}
