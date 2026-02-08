// Auth HTTP handlers for partner-server.
// Endpoints: login, refresh, session, logout
package auth

import (
	"encoding/json"
	"net/http"

	"github.com/setto-labs/partner-server/internal/response"
	"github.com/setto-labs/server-modules-go/logger"
	walletauth "github.com/setto-wallet/wallet-server-sdk"
	"go.uber.org/zap"
)

// Handler handles authentication HTTP endpoints.
type Handler struct {
	firebase           *FirebaseVerifier
	issuer             *Issuer
	repo               *Repository
	cookieConfig       *CookieConfig
	authMiddleware     *Middleware
	verificationClient *walletauth.VerificationClient
}

// NewHandler creates a new auth handler.
func NewHandler(firebase *FirebaseVerifier, issuer *Issuer, repo *Repository, cookieConfig *CookieConfig, authMiddleware *Middleware, verificationClient *walletauth.VerificationClient) *Handler {
	return &Handler{
		firebase:           firebase,
		issuer:             issuer,
		repo:               repo,
		cookieConfig:       cookieConfig,
		authMiddleware:     authMiddleware,
		verificationClient: verificationClient,
	}
}

// RegisterRoutes registers auth routes.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/auth/login", h.Login)
	mux.HandleFunc("POST /api/auth/refresh", h.Refresh)
	mux.HandleFunc("POST /api/auth/logout", h.Logout)
	mux.Handle("GET /api/auth/session", h.authMiddleware.RequireAuth(http.HandlerFunc(h.Session)))
	mux.Handle("POST /api/auth/setto-link", h.authMiddleware.RequireAuth(http.HandlerFunc(h.LinkSetto)))
}

// LoginRequest is the request body for login.
type LoginRequest struct {
	IDToken string `json:"id_token"` // Firebase ID Token
}

// LoginResponse is the response for successful login (localStorage mode).
type LoginResponse struct {
	AccessToken           string `json:"access_token,omitempty"`
	RefreshToken          string `json:"refresh_token,omitempty"`
	AccessTokenExpiresAt  int64  `json:"access_token_expires_at"`
	RefreshTokenExpiresAt int64  `json:"refresh_token_expires_at"`
	User                  *UserResponse `json:"user"`
}

// UserResponse is the user info returned in auth responses.
type UserResponse struct {
	UserID          string `json:"user_id"`
	Email           string `json:"email"`
	DisplayName     string `json:"display_name,omitempty"`
	PhotoURL        string `json:"photo_url,omitempty"`
	SettoUID        string `json:"setto_uid,omitempty"`
	IsPhoneVerified bool   `json:"is_phone_verified"`
}

// Login handles POST /api/auth/login
// Firebase ID Token → verify → user lookup/create → issue partner JWT tokens
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	log := logger.Get()

	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.BadRequest(w, "INVALID_REQUEST", "Invalid request body")
		return
	}

	if req.IDToken == "" {
		response.BadRequest(w, "ID_TOKEN_REQUIRED", "Firebase ID token is required")
		return
	}

	// 1. Verify Firebase ID Token
	claims, err := h.firebase.Verify(ctx, req.IDToken)
	if err != nil {
		log.Warn("Firebase token verification failed", zap.Error(err))
		response.Unauthorized(w, "INVALID_TOKEN", "Invalid or expired Firebase token")
		return
	}

	// 2. Ensure user exists (create if first login)
	user, err := h.repo.EnsureUserFromFirebase(ctx, claims)
	if err != nil {
		log.Error("Failed to ensure user", zap.String("firebase_uid", claims.UID), zap.Error(err))
		response.InternalError(w, "INTERNAL", "Failed to process login")
		return
	}

	if user.Status != UserStatusActive {
		response.Unauthorized(w, "USER_SUSPENDED", "Account is suspended")
		return
	}

	// 3. Issue partner tokens
	tokens, err := h.issuer.IssueTokens(ctx, user.UserID)
	if err != nil {
		log.Error("Failed to issue tokens", zap.String("user_id", user.UserID), zap.Error(err))
		response.InternalError(w, "INTERNAL", "Failed to issue tokens")
		return
	}

	log.Info("User logged in",
		zap.String("user_id", user.UserID),
		zap.String("email", user.Email))

	// 4. Respond
	loginResp := &LoginResponse{
		AccessTokenExpiresAt:  tokens.AccessTokenExpiresAt.UnixMilli(),
		RefreshTokenExpiresAt: tokens.RefreshTokenExpiresAt.UnixMilli(),
		User: &UserResponse{
			UserID:          user.UserID,
			Email:           user.Email,
			DisplayName:     user.DisplayName,
			PhotoURL:        user.PhotoURL,
			SettoUID:        user.SettoUID,
			IsPhoneVerified: user.IsPhoneVerified,
		},
	}

	if h.cookieConfig != nil {
		// Cookie mode: set tokens as httpOnly cookies
		SetAccessTokenCookie(w, tokens.AccessToken, tokens.AccessTokenExpiresAt, h.cookieConfig)
		SetRefreshTokenCookie(w, tokens.RefreshToken, tokens.RefreshTokenExpiresAt, h.cookieConfig)
	} else {
		// localStorage mode: return tokens in response body
		loginResp.AccessToken = tokens.AccessToken
		loginResp.RefreshToken = tokens.RefreshToken
	}

	response.OK(w, loginResp)
}

// RefreshRequest is the request body for token refresh.
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token,omitempty"` // Only needed in localStorage mode
}

// RefreshResponse is the response for token refresh.
type RefreshResponse struct {
	AccessToken           string `json:"access_token,omitempty"`
	RefreshToken          string `json:"refresh_token,omitempty"`
	AccessTokenExpiresAt  int64  `json:"access_token_expires_at"`
	RefreshTokenExpiresAt int64  `json:"refresh_token_expires_at"`
}

// Refresh handles POST /api/auth/refresh
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	log := logger.Get()

	// Extract refresh token from cookie or body
	refreshToken := ""
	if h.cookieConfig != nil {
		refreshToken = GetRefreshTokenFromCookie(r)
	}
	if refreshToken == "" {
		var req RefreshRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
			refreshToken = req.RefreshToken
		}
	}

	if refreshToken == "" {
		response.Unauthorized(w, "REFRESH_TOKEN_REQUIRED", "Refresh token is required")
		return
	}

	// Rotate tokens
	tokens, err := h.issuer.RefreshAccessToken(r.Context(), refreshToken)
	if err != nil {
		log.Warn("Token refresh failed", zap.Error(err))
		if err == ErrRefreshTokenExpired {
			response.Unauthorized(w, "TOKEN_EXPIRED", "Refresh token has expired")
			return
		}
		response.Unauthorized(w, "INVALID_TOKEN", "Invalid refresh token")
		return
	}

	refreshResp := &RefreshResponse{
		AccessTokenExpiresAt:  tokens.AccessTokenExpiresAt.UnixMilli(),
		RefreshTokenExpiresAt: tokens.RefreshTokenExpiresAt.UnixMilli(),
	}

	if h.cookieConfig != nil {
		SetAccessTokenCookie(w, tokens.AccessToken, tokens.AccessTokenExpiresAt, h.cookieConfig)
		SetRefreshTokenCookie(w, tokens.RefreshToken, tokens.RefreshTokenExpiresAt, h.cookieConfig)
	} else {
		refreshResp.AccessToken = tokens.AccessToken
		refreshResp.RefreshToken = tokens.RefreshToken
	}

	response.OK(w, refreshResp)
}

// Logout handles POST /api/auth/logout
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	// Extract refresh token to delete it
	refreshToken := ""
	if h.cookieConfig != nil {
		refreshToken = GetRefreshTokenFromCookie(r)
	}
	if refreshToken == "" {
		var req RefreshRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
			refreshToken = req.RefreshToken
		}
	}

	if refreshToken != "" {
		tokenHash := hashToken(refreshToken)
		_ = h.repo.DeleteRefreshToken(r.Context(), tokenHash)
	}

	// Clear cookies
	if h.cookieConfig != nil {
		ClearAuthCookies(w, h.cookieConfig)
	}

	response.OK(w, map[string]string{"status": "logged_out"})
}

// SessionResponse is the response for session check.
type SessionResponse struct {
	User      *UserResponse `json:"user"`
	ExpiresAt int64         `json:"expires_at"`
	CreatedAt int64         `json:"created_at"`
}

// Session handles GET /api/auth/session
// Returns current user info from the access token claims + DB lookup.
// If setto_uid exists and is_phone_verified is false, checks Setto Server for latest status.
func (h *Handler) Session(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	log := logger.Get()

	userID := GetUserID(ctx)
	if userID == "" {
		response.Unauthorized(w, "AUTH_UNAUTHORIZED", "Not authenticated")
		return
	}

	user, err := h.repo.GetUserByID(ctx, userID)
	if err != nil {
		log.Error("Failed to get user", zap.String("user_id", userID), zap.Error(err))
		response.InternalError(w, "INTERNAL", "Failed to get user info")
		return
	}
	if user == nil {
		response.NotFound(w, "USER_NOT_FOUND", "User not found")
		return
	}

	// Lazy refresh: setto_uid가 있고 아직 미인증이면 Setto Server에서 최신 상태 확인
	if user.SettoUID != "" && !user.IsPhoneVerified && h.verificationClient != nil {
		status, err := h.verificationClient.GetVerificationStatus(ctx, user.SettoUID)
		if err != nil {
			log.Warn("Failed to check verification status", zap.String("setto_uid", user.SettoUID), zap.Error(err))
		} else if status.IsPhoneVerified {
			// DB 업데이트 (비동기적으로 해도 되지만, 간단하게 동기 처리)
			if err := h.repo.UpdatePhoneVerified(ctx, user.UserID, true); err != nil {
				log.Warn("Failed to update phone verified status", zap.Error(err))
			}
			user.IsPhoneVerified = true
		}
	}

	response.OK(w, &SessionResponse{
		User: &UserResponse{
			UserID:          user.UserID,
			Email:           user.Email,
			DisplayName:     user.DisplayName,
			PhotoURL:        user.PhotoURL,
			SettoUID:        user.SettoUID,
			IsPhoneVerified: user.IsPhoneVerified,
		},
		ExpiresAt: user.UpdatedAt,
		CreatedAt: user.CreatedAt,
	})
}

// SettoLinkRequest is the request body for linking a Setto account.
type SettoLinkRequest struct {
	LinkToken string `json:"link_token"`
}

// LinkSetto handles POST /api/auth/setto-link
// Exchanges a one-time link token with Setto Server to securely resolve user_id,
// then links the Setto Wallet account to the authenticated partner user.
func (h *Handler) LinkSetto(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	log := logger.Get()

	userID := GetUserID(ctx)
	if userID == "" {
		response.Unauthorized(w, "AUTH_UNAUTHORIZED", "Not authenticated")
		return
	}

	var req SettoLinkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.BadRequest(w, "INVALID_REQUEST", "Invalid request body")
		return
	}

	if req.LinkToken == "" {
		response.BadRequest(w, "LINK_TOKEN_REQUIRED", "link_token is required")
		return
	}

	// Exchange link token with Setto Server (server-to-server, atomic single-use)
	linkInfo, err := h.verificationClient.ExchangeAccountLinkToken(ctx, req.LinkToken)
	if err != nil {
		log.Error("Failed to exchange link token",
			zap.String("user_id", userID),
			zap.Error(err))
		response.BadRequest(w, "INVALID_LINK_TOKEN", "Invalid or expired link token")
		return
	}

	if err := h.repo.LinkSettoAccount(ctx, userID, linkInfo.UserID, linkInfo.IsPhoneVerified); err != nil {
		log.Error("Failed to link Setto account",
			zap.String("user_id", userID),
			zap.String("setto_uid", linkInfo.UserID),
			zap.Error(err))
		response.InternalError(w, "INTERNAL", "Failed to link Setto account")
		return
	}

	log.Info("Setto account linked",
		zap.String("user_id", userID),
		zap.String("setto_uid", linkInfo.UserID),
		zap.Bool("is_phone_verified", linkInfo.IsPhoneVerified))

	response.OK(w, map[string]interface{}{
		"success":           true,
		"is_phone_verified": linkInfo.IsPhoneVerified,
	})
}

// GetIssuer returns the issuer for use by middleware.
func (h *Handler) GetIssuer() *Issuer {
	return h.issuer
}

// GetRepository returns the repository for use by other handlers.
func (h *Handler) GetRepository() *Repository {
	return h.repo
}
