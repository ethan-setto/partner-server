package store

import (
	"net/http"

	"github.com/setto-labs/partner-server/internal/auth"
	"github.com/setto-labs/partner-server/internal/config"
	"github.com/setto-labs/partner-server/internal/response"
	walletauth "github.com/setto-wallet/wallet-server-sdk"
)

type Handler struct {
	repo               *Repository
	authMiddleware     *auth.Middleware
	merchantClient     *walletauth.MerchantClient
	verificationClient *walletauth.VerificationClient
	authRepo           *auth.Repository
	cfg                *config.Config
}

func NewHandler(repo *Repository, authMiddleware *auth.Middleware, merchantClient *walletauth.MerchantClient, verificationClient *walletauth.VerificationClient, authRepo *auth.Repository, cfg *config.Config) *Handler {
	return &Handler{
		repo:               repo,
		authMiddleware:     authMiddleware,
		merchantClient:     merchantClient,
		verificationClient: verificationClient,
		authRepo:           authRepo,
		cfg:                cfg,
	}
}

// RegisterRoutes registers store routes to the mux
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	// ========== Public (고객용) ==========
	// store_id로 스토어 페이지 조회 (공유 URL용)
	mux.HandleFunc("GET /api/store/{store_id}", h.GetStore)

	// ========== Protected (크리에이터용) ==========
	// 내 스토어 관리 - /api/my/stores prefix
	mux.Handle("GET /api/my/stores", h.authMiddleware.RequireAuth(http.HandlerFunc(h.ListMyStores)))
	mux.Handle("POST /api/my/stores", h.authMiddleware.RequireAuth(http.HandlerFunc(h.CreateStore)))
	mux.Handle("GET /api/my/stores/{store_id}", h.authMiddleware.RequireAuth(http.HandlerFunc(h.GetMyStore)))
	mux.Handle("PUT /api/my/stores/{store_id}", h.authMiddleware.RequireAuth(http.HandlerFunc(h.UpdateStore)))
	mux.Handle("DELETE /api/my/stores/{store_id}", h.authMiddleware.RequireAuth(http.HandlerFunc(h.DeleteStore)))

	// Merchant (지갑 주소) 관리 - Wallet Server 프록시
	mux.Handle("GET /api/my/stores/{store_id}/merchant", h.authMiddleware.RequireAuth(http.HandlerFunc(h.GetMerchant)))
	mux.Handle("PUT /api/my/stores/{store_id}/merchant", h.authMiddleware.RequireAuth(http.HandlerFunc(h.UpdateMerchant)))
}

// writeError writes a JSON error response (uses response package)
func writeError(w http.ResponseWriter, status int, code, message string) {
	response.Error(w, status, code, message)
}

// StoreResponse is the response DTO for store with full URLs.
type StoreResponse struct {
	StoreID     string `json:"store_id"`
	UserID      string `json:"user_id"`
	MerchantID  string `json:"merchant_id,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	LogoURL     string `json:"logo_url,omitempty"`
	BannerURL   string `json:"banner_url,omitempty"`
	Status      string `json:"status"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

// storeToResponse converts a store entity to response with full URLs.
func (h *Handler) storeToResponse(s *Store) *StoreResponse {
	return &StoreResponse{
		StoreID:     s.StoreID,
		UserID:      s.UserID,
		MerchantID:  s.MerchantID,
		Name:        s.Name,
		Description: s.Description,
		LogoURL:     h.cfg.ImageKeyToURL(s.LogoURL),
		BannerURL:   h.cfg.ImageKeyToURL(s.BannerURL),
		Status:      s.Status,
		CreatedAt:   s.CreatedAt,
		UpdatedAt:   s.UpdatedAt,
	}
}

// storesToResponses converts multiple store entities to responses.
func (h *Handler) storesToResponses(stores []*Store) []*StoreResponse {
	responses := make([]*StoreResponse, len(stores))
	for i, s := range stores {
		responses[i] = h.storeToResponse(s)
	}
	return responses
}
