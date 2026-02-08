package auth

import (
	"context"
	"net/http"
	"strings"

	"github.com/setto-labs/partner-server/internal/response"
)

// Context keys for storing authenticated user info
type contextKey string

const (
	contextKeyUserID contextKey = "user_id"
)

// Middleware provides authentication middleware.
// Validates partner-server's own JWT access tokens.
type Middleware struct {
	issuer       *Issuer
	cookieConfig *CookieConfig // nil = localStorage mode (Authorization header)
}

// NewMiddleware creates a new auth middleware.
func NewMiddleware(issuer *Issuer, cookieConfig *CookieConfig) *Middleware {
	return &Middleware{
		issuer:       issuer,
		cookieConfig: cookieConfig,
	}
}

// RequireAuth middleware validates the access token and injects user_id/email into context.
func (m *Middleware) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		accessToken := m.extractAccessToken(r)
		if accessToken == "" {
			response.Unauthorized(w, "AUTH_UNAUTHORIZED", "Access token required")
			return
		}

		claims, err := m.issuer.ValidateAccessToken(accessToken)
		if err != nil {
			if err == ErrAccessTokenExpired {
				response.Unauthorized(w, "AUTH_TOKEN_EXPIRED", "Access token has expired")
				return
			}
			response.Unauthorized(w, "AUTH_INVALID_TOKEN", "Invalid access token")
			return
		}

		ctx := context.WithValue(r.Context(), contextKeyUserID, claims.UserID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// OptionalAuth middleware validates the access token if present, but doesn't require it.
func (m *Middleware) OptionalAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		accessToken := m.extractAccessToken(r)
		if accessToken == "" {
			next.ServeHTTP(w, r)
			return
		}

		claims, err := m.issuer.ValidateAccessToken(accessToken)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}

		ctx := context.WithValue(r.Context(), contextKeyUserID, claims.UserID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// GetUserID extracts the user ID from the request context.
func GetUserID(ctx context.Context) string {
	userID, _ := ctx.Value(contextKeyUserID).(string)
	return userID
}

// IsAuthenticated returns true if the request is authenticated.
func IsAuthenticated(ctx context.Context) bool {
	return GetUserID(ctx) != ""
}

// RequireOwnership middleware checks if the authenticated user owns the resource.
func (m *Middleware) RequireOwnership(ownerIDExtractor func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return m.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID := GetUserID(r.Context())
			ownerID := ownerIDExtractor(r)

			if userID != ownerID {
				response.Forbidden(w, "RESOURCE_FORBIDDEN", "You don't have access to this resource")
				return
			}

			next.ServeHTTP(w, r)
		}))
	}
}

// extractAccessToken extracts access token from cookie or Authorization header.
func (m *Middleware) extractAccessToken(r *http.Request) string {
	if m.cookieConfig != nil {
		if token := GetAccessTokenFromCookie(r); token != "" {
			return token
		}
	}
	return extractBearerTokenFromHeader(r)
}

// extractBearerTokenFromHeader extracts the Bearer token from Authorization header.
func extractBearerTokenFromHeader(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimPrefix(auth, "Bearer ")
	}
	return ""
}
