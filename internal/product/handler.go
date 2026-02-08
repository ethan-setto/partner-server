package product

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/setto-labs/partner-server/internal/auth"
	"github.com/setto-labs/partner-server/internal/config"
	"github.com/setto-labs/partner-server/internal/store"
)

type Handler struct {
	repo           *Repository
	storeRepo      *store.Repository
	authMiddleware *auth.Middleware
	cfg            *config.Config
}

// keyToURL converts an S3 key to a full public URL.
func (h *Handler) keyToURL(key string) string {
	if key == "" {
		return ""
	}
	return fmt.Sprintf("%s/%s", h.cfg.Image.BaseURL, key)
}

// keysToURLs converts multiple S3 keys to full public URLs.
func (h *Handler) keysToURLs(keys []string) []string {
	if len(keys) == 0 {
		return keys
	}
	urls := make([]string, len(keys))
	for i, key := range keys {
		urls[i] = h.keyToURL(key)
	}
	return urls
}

// urlToKey extracts the S3 key from a full URL.
func (h *Handler) urlToKey(url string) string {
	if url == "" {
		return ""
	}
	baseURL := h.cfg.Image.BaseURL
	if !strings.HasPrefix(url, baseURL) {
		return url // Already a key
	}
	key := strings.TrimPrefix(url, baseURL)
	key = strings.TrimPrefix(key, "/")
	return key
}

// urlsToKeys converts multiple URLs to S3 keys.
func (h *Handler) urlsToKeys(urls []string) []string {
	if len(urls) == 0 {
		return urls
	}
	keys := make([]string, len(urls))
	for i, url := range urls {
		keys[i] = h.urlToKey(url)
	}
	return keys
}

func NewHandler(repo *Repository, storeRepo *store.Repository, authMiddleware *auth.Middleware, cfg *config.Config) *Handler {
	return &Handler{
		repo:           repo,
		storeRepo:      storeRepo,
		authMiddleware: authMiddleware,
		cfg:            cfg,
	}
}

// RegisterRoutes registers product routes to the mux
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	// ========== Public (고객용) ==========
	// 상품 상세 조회 (product_id로 접근)
	mux.HandleFunc("GET /api/product/{product_id}", h.GetProduct)
	// 스토어의 상품 목록 (active만)
	mux.HandleFunc("GET /api/store/{store_id}/products", h.ListByStore)

	// ========== Protected (크리에이터용) ==========
	// 내 스토어의 상품 관리 - /api/my/stores/{store_id}/products
	mux.Handle("GET /api/my/stores/{store_id}/products", h.authMiddleware.RequireAuth(http.HandlerFunc(h.ListMyProducts)))
	mux.Handle("POST /api/my/stores/{store_id}/products", h.authMiddleware.RequireAuth(http.HandlerFunc(h.CreateProduct)))
	mux.Handle("PUT /api/my/products/{product_id}", h.authMiddleware.RequireAuth(http.HandlerFunc(h.UpdateProduct)))
	mux.Handle("DELETE /api/my/products/{product_id}", h.authMiddleware.RequireAuth(http.HandlerFunc(h.DeleteProduct)))
}
