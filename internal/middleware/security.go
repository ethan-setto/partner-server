package middleware

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/setto-labs/partner-server/internal/contentconfig"
)

const (
	// MaxBodySize is the maximum allowed request body size for non-upload requests (1MB)
	MaxBodySize = 1 << 20 // 1MB
)

// SecurityMiddleware adds security headers and body size limit.
func SecurityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Limit request body size
		if r.Body != nil {
			maxSize := int64(MaxBodySize)

			// 이미지 업로드 경로는 더 큰 body 허용
			if isImageUploadPath(r.URL.Path) {
				maxSize = getImageUploadMaxSize()
			}

			r.Body = http.MaxBytesReader(w, r.Body, maxSize)
		}

		// Security headers
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-XSS-Protection", "1; mode=block")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")

		next.ServeHTTP(w, r)
	})
}

// CORSMiddleware handles CORS with strict origin validation.
// Security: Fail-Close - 모든 환경에서 allowed_origins 명시 필수
type CORSMiddleware struct {
	allowedOrigins map[string]bool
}

// ValidateCORSOrigins validates CORS allowed origins.
// Returns error if origins list is empty - all environments require explicit origins.
// "*" wildcard is NOT supported for security reasons.
func ValidateCORSOrigins(origins []string) error {
	if len(origins) == 0 {
		return fmt.Errorf("CORS allowed_origins is required (empty list not allowed)")
	}

	for _, origin := range origins {
		if origin == "*" {
			return fmt.Errorf("CORS wildcard '*' is not allowed for security reasons")
		}
		if origin == "" {
			return fmt.Errorf("CORS allowed_origins contains empty string")
		}
	}

	return nil
}

// NewCORSMiddleware creates a CORS middleware with explicit allowed origins.
// Security: No wildcard support - all origins must be explicitly listed.
func NewCORSMiddleware(origins []string) *CORSMiddleware {
	cm := &CORSMiddleware{
		allowedOrigins: make(map[string]bool),
	}

	for _, origin := range origins {
		cm.allowedOrigins[origin] = true
	}

	return cm
}

// Middleware returns the CORS HTTP middleware.
func (cm *CORSMiddleware) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")

		// Check if origin is allowed (strict matching only)
		if cm.allowedOrigins[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Vary", "Origin")
		}

		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Max-Age", "86400") // 24 hours

		// Handle preflight
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// isImageUploadPath checks if the path is an image upload endpoint.
func isImageUploadPath(path string) bool {
	// POST /api/my/stores/{store_id}/logo
	// POST /api/my/products/{product_id}/main-images
	// POST /api/my/products/{product_id}/detail-images
	return strings.Contains(path, "/logo") ||
		strings.Contains(path, "/main-images") ||
		strings.Contains(path, "/detail-images")
}

// getImageUploadMaxSize returns the maximum body size for image uploads.
// Uses the largest allowed size from content-config (GIF detail images).
func getImageUploadMaxSize() int64 {
	spec := contentconfig.ProductDetailImageSpec()
	maxMB := spec.MaxFileSizeMB
	if spec.GIFMaxFileSizeMB > maxMB {
		maxMB = spec.GIFMaxFileSizeMB
	}
	// 약간의 여유 (multipart 오버헤드)
	return int64(maxMB+1) * 1024 * 1024
}
