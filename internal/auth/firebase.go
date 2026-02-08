// Firebase ID Token verification.
// Verifies tokens using Google's public JWKS endpoint (OIDC standard).
package auth

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/lestrrat-go/jwx/v2/jwk"
)

const (
	// Google public JWKS endpoint for Firebase tokens
	firebaseJWKSURL = "https://www.googleapis.com/service_accounts/v1/jwk/securetoken@system.gserviceaccount.com"
	// Firebase token issuer prefix
	firebaseIssuerPrefix = "https://securetoken.google.com/"
)

// Firebase verification errors
var (
	ErrFirebaseTokenInvalid  = errors.New("firebase token is invalid")
	ErrFirebaseTokenExpired  = errors.New("firebase token has expired")
	ErrFirebaseIssuerInvalid = errors.New("firebase issuer mismatch")
	ErrFirebaseKeyNotFound   = errors.New("firebase signing key not found")
)

// FirebaseClaims represents the verified claims from a Firebase ID Token.
type FirebaseClaims struct {
	UID           string // Firebase UID (sub claim)
	Email         string // User email
	EmailVerified bool   // Whether email is verified
	Name          string // Display name
	Picture       string // Profile photo URL
}

// FirebaseVerifier verifies Firebase ID Tokens using Google's JWKS.
// Thread-safe with lazy JWKS initialization.
type FirebaseVerifier struct {
	projectID string
	issuer    string

	mu       sync.RWMutex
	cache    *jwk.Cache
	cacheSet jwk.Set
}

// NewFirebaseVerifier creates a new Firebase ID Token verifier.
func NewFirebaseVerifier(projectID string) *FirebaseVerifier {
	return &FirebaseVerifier{
		projectID: projectID,
		issuer:    firebaseIssuerPrefix + projectID,
	}
}

// Verify verifies a Firebase ID Token and returns the claims.
func (v *FirebaseVerifier) Verify(ctx context.Context, idToken string) (*FirebaseClaims, error) {
	if err := v.ensureCache(ctx); err != nil {
		return nil, fmt.Errorf("failed to initialize JWKS cache: %w", err)
	}

	token, err := jwt.Parse(idToken, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}

		kid, ok := token.Header["kid"].(string)
		if !ok {
			return nil, errors.New("kid not found in token header")
		}

		return v.getKeyByKid(ctx, kid)
	})

	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrFirebaseTokenExpired
		}
		return nil, fmt.Errorf("%w: %v", ErrFirebaseTokenInvalid, err)
	}

	if !token.Valid {
		return nil, ErrFirebaseTokenInvalid
	}

	mapClaims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, ErrFirebaseTokenInvalid
	}

	// Verify issuer
	iss, _ := mapClaims["iss"].(string)
	if iss != v.issuer {
		return nil, fmt.Errorf("%w: expected %s, got %s", ErrFirebaseIssuerInvalid, v.issuer, iss)
	}

	// Verify audience matches project ID
	aud, _ := mapClaims["aud"].(string)
	if aud != v.projectID {
		return nil, fmt.Errorf("%w: audience mismatch", ErrFirebaseTokenInvalid)
	}

	claims := &FirebaseClaims{}
	if sub, ok := mapClaims["sub"].(string); ok {
		claims.UID = sub
	}
	if email, ok := mapClaims["email"].(string); ok {
		claims.Email = email
	}
	if verified, ok := mapClaims["email_verified"].(bool); ok {
		claims.EmailVerified = verified
	}
	if name, ok := mapClaims["name"].(string); ok {
		claims.Name = name
	}
	if picture, ok := mapClaims["picture"].(string); ok {
		claims.Picture = picture
	}

	return claims, nil
}

func (v *FirebaseVerifier) ensureCache(ctx context.Context) error {
	v.mu.RLock()
	if v.cache != nil {
		v.mu.RUnlock()
		return nil
	}
	v.mu.RUnlock()

	v.mu.Lock()
	defer v.mu.Unlock()

	if v.cache != nil {
		return nil
	}

	v.cache = jwk.NewCache(context.Background())
	v.cache.Register(firebaseJWKSURL, jwk.WithMinRefreshInterval(15*time.Minute))
	v.cacheSet = jwk.NewCachedSet(v.cache, firebaseJWKSURL)

	return nil
}

func (v *FirebaseVerifier) getKeyByKid(ctx context.Context, kid string) (interface{}, error) {
	v.mu.RLock()
	cacheSet := v.cacheSet
	cache := v.cache
	v.mu.RUnlock()

	key, found := cacheSet.LookupKeyID(kid)
	if found {
		var rawKey interface{}
		if err := key.Raw(&rawKey); err != nil {
			return nil, fmt.Errorf("failed to get raw key: %w", err)
		}
		return rawKey, nil
	}

	// Re-fetch JWKS on miss
	_, err := cache.Refresh(ctx, firebaseJWKSURL)
	if err != nil {
		return nil, fmt.Errorf("failed to refresh JWKS: %w", err)
	}

	key, found = cacheSet.LookupKeyID(kid)
	if !found {
		return nil, ErrFirebaseKeyNotFound
	}

	var rawKey interface{}
	if err := key.Raw(&rawKey); err != nil {
		return nil, fmt.Errorf("failed to get raw key: %w", err)
	}

	return rawKey, nil
}
