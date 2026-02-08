package auth

import (
	"net/http"
	"time"
)

// Cookie names
const (
	CookieAccessToken  = "partner_access_token"
	CookieRefreshToken = "partner_refresh_token"
)

// CookieConfig holds cookie settings.
type CookieConfig struct {
	Domain   string
	Secure   bool
	SameSite http.SameSite
}

// NewCookieConfig creates cookie config from string settings.
func NewCookieConfig(domain string, secure bool, sameSite string) *CookieConfig {
	var ss http.SameSite
	switch sameSite {
	case "Strict":
		ss = http.SameSiteStrictMode
	case "None":
		ss = http.SameSiteNoneMode
	default:
		ss = http.SameSiteLaxMode
	}

	return &CookieConfig{
		Domain:   domain,
		Secure:   secure,
		SameSite: ss,
	}
}

// GetAccessTokenFromCookie extracts access token from cookie.
func GetAccessTokenFromCookie(r *http.Request) string {
	cookie, err := r.Cookie(CookieAccessToken)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// GetRefreshTokenFromCookie extracts refresh token from cookie.
func GetRefreshTokenFromCookie(r *http.Request) string {
	cookie, err := r.Cookie(CookieRefreshToken)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// SetAccessTokenCookie sets the access token as an httpOnly cookie.
func SetAccessTokenCookie(w http.ResponseWriter, token string, expiresAt time.Time, cfg *CookieConfig) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieAccessToken,
		Value:    token,
		Path:     "/",
		Domain:   cfg.Domain,
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   cfg.Secure,
		SameSite: cfg.SameSite,
	})
}

// SetRefreshTokenCookie sets the refresh token as an httpOnly cookie.
func SetRefreshTokenCookie(w http.ResponseWriter, token string, expiresAt time.Time, cfg *CookieConfig) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieRefreshToken,
		Value:    token,
		Path:     "/api/auth", // Only sent to auth endpoints
		Domain:   cfg.Domain,
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   cfg.Secure,
		SameSite: cfg.SameSite,
	})
}

// ClearAuthCookies clears all auth cookies.
func ClearAuthCookies(w http.ResponseWriter, cfg *CookieConfig) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieAccessToken,
		Value:    "",
		Path:     "/",
		Domain:   cfg.Domain,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   cfg.Secure,
		SameSite: cfg.SameSite,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     CookieRefreshToken,
		Value:    "",
		Path:     "/api/auth",
		Domain:   cfg.Domain,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   cfg.Secure,
		SameSite: cfg.SameSite,
	})
}
