// Partner-server JWT token issuance and validation.
// Issues RS256-signed access and refresh tokens for partner users.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Token errors
var (
	ErrAccessTokenInvalid  = errors.New("access token is invalid")
	ErrAccessTokenExpired  = errors.New("access token has expired")
	ErrRefreshTokenInvalid = errors.New("refresh token is invalid")
	ErrRefreshTokenExpired = errors.New("refresh token has expired")
	ErrRefreshTokenReused  = errors.New("refresh token reused")
	ErrUserNotFound        = errors.New("user not found")
)

// IssuerConfig holds configuration for the token issuer.
type IssuerConfig struct {
	Issuer               string
	AccessTokenDuration  time.Duration
	RefreshTokenDuration time.Duration
	SigningKey            *rsa.PrivateKey
	KeyID                string
}

// IssuedTokens represents the tokens issued after successful login.
type IssuedTokens struct {
	AccessToken           string
	RefreshToken          string
	AccessTokenExpiresAt  time.Time
	RefreshTokenExpiresAt time.Time
}

// AccessTokenClaims represents the validated claims from an access token.
type AccessTokenClaims struct {
	UserID string
}

// Issuer handles JWT token creation and validation.
type Issuer struct {
	config     IssuerConfig
	publicKey  *rsa.PublicKey
	sessionRepo SessionRepository
}

// SessionRepository manages refresh token sessions.
type SessionRepository interface {
	// StoreRefreshToken stores a hashed refresh token for a user.
	StoreRefreshToken(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error
	// ValidateAndRotateRefreshToken validates a refresh token hash and replaces it with a new one.
	// Returns the user_id if valid. Returns ErrRefreshTokenInvalid if not found, ErrRefreshTokenExpired if expired.
	ValidateAndRotateRefreshToken(ctx context.Context, oldHash, newHash string, newExpiresAt time.Time) (string, error)
	// DeleteRefreshTokensByUserID removes all refresh tokens for a user (logout all).
	DeleteRefreshTokensByUserID(ctx context.Context, userID string) error
	// DeleteRefreshToken removes a specific refresh token (single logout).
	DeleteRefreshToken(ctx context.Context, tokenHash string) error
}

// NewIssuer creates a new token issuer.
// If signingKey is nil, generates a new RSA 2048-bit key pair.
func NewIssuer(config IssuerConfig, sessionRepo SessionRepository) (*Issuer, error) {
	if config.SigningKey == nil {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return nil, fmt.Errorf("generate RSA key: %w", err)
		}
		config.SigningKey = key
		config.KeyID = "partner-key-" + time.Now().Format("20060102")
	}

	if config.AccessTokenDuration == 0 {
		config.AccessTokenDuration = 15 * time.Minute
	}
	if config.RefreshTokenDuration == 0 {
		config.RefreshTokenDuration = 7 * 24 * time.Hour
	}

	return &Issuer{
		config:      config,
		publicKey:   &config.SigningKey.PublicKey,
		sessionRepo: sessionRepo,
	}, nil
}

// IssueTokens creates a new access token and refresh token for a user.
func (i *Issuer) IssueTokens(ctx context.Context, userID string) (*IssuedTokens, error) {
	now := time.Now()
	accessExp := now.Add(i.config.AccessTokenDuration)
	refreshExp := now.Add(i.config.RefreshTokenDuration)

	// Generate access token (JWT)
	accessToken, err := i.generateAccessToken(userID, now, accessExp)
	if err != nil {
		return nil, fmt.Errorf("generate access token: %w", err)
	}

	// Generate refresh token (opaque)
	refreshToken, err := generateOpaqueToken()
	if err != nil {
		return nil, fmt.Errorf("generate refresh token: %w", err)
	}

	// Store refresh token hash
	tokenHash := hashToken(refreshToken)
	if err := i.sessionRepo.StoreRefreshToken(ctx, userID, tokenHash, refreshExp); err != nil {
		return nil, fmt.Errorf("store refresh token: %w", err)
	}

	return &IssuedTokens{
		AccessToken:           accessToken,
		RefreshToken:          refreshToken,
		AccessTokenExpiresAt:  accessExp,
		RefreshTokenExpiresAt: refreshExp,
	}, nil
}

// RefreshAccessToken validates a refresh token and issues new tokens.
// Implements token rotation: old refresh token is invalidated, new one issued.
func (i *Issuer) RefreshAccessToken(ctx context.Context, refreshToken string) (*IssuedTokens, error) {
	now := time.Now()
	accessExp := now.Add(i.config.AccessTokenDuration)
	refreshExp := now.Add(i.config.RefreshTokenDuration)

	oldHash := hashToken(refreshToken)

	// Generate new refresh token
	newRefreshToken, err := generateOpaqueToken()
	if err != nil {
		return nil, fmt.Errorf("generate refresh token: %w", err)
	}
	newHash := hashToken(newRefreshToken)

	// Atomic: validate old token + store new token
	userID, err := i.sessionRepo.ValidateAndRotateRefreshToken(ctx, oldHash, newHash, refreshExp)
	if err != nil {
		return nil, err
	}

	// Generate new access token
	accessToken, err := i.generateAccessToken(userID, now, accessExp)
	if err != nil {
		return nil, fmt.Errorf("generate access token: %w", err)
	}

	return &IssuedTokens{
		AccessToken:           accessToken,
		RefreshToken:          newRefreshToken,
		AccessTokenExpiresAt:  accessExp,
		RefreshTokenExpiresAt: refreshExp,
	}, nil
}

// ValidateAccessToken parses and validates a JWT access token.
func (i *Issuer) ValidateAccessToken(accessToken string) (*AccessTokenClaims, error) {
	token, err := jwt.Parse(accessToken, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return i.publicKey, nil
	})

	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrAccessTokenExpired
		}
		return nil, fmt.Errorf("%w: %v", ErrAccessTokenInvalid, err)
	}

	if !token.Valid {
		return nil, ErrAccessTokenInvalid
	}

	mapClaims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, ErrAccessTokenInvalid
	}

	// Verify token type
	tokenType, _ := mapClaims["type"].(string)
	if tokenType != "access" {
		return nil, ErrAccessTokenInvalid
	}

	claims := &AccessTokenClaims{}
	if sub, ok := mapClaims["sub"].(string); ok {
		claims.UserID = sub
	}

	return claims, nil
}

// generateAccessToken creates a signed JWT access token.
func (i *Issuer) generateAccessToken(userID string, now, exp time.Time) (string, error) {
	claims := jwt.MapClaims{
		"iss":  i.config.Issuer,
		"sub":  userID,
		"type": "access",
		"iat":  now.Unix(),
		"exp":  exp.Unix(),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = i.config.KeyID

	return token.SignedString(i.config.SigningKey)
}

// generateOpaqueToken creates a cryptographically random opaque token.
func generateOpaqueToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// hashToken creates a SHA256 hash of a token for storage.
func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// ExportPublicKeyPEM exports the public key as PEM for external use.
func (i *Issuer) ExportPublicKeyPEM() (string, error) {
	pubKeyBytes, err := x509.MarshalPKIXPublicKey(i.publicKey)
	if err != nil {
		return "", err
	}
	return string(pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: pubKeyBytes,
	})), nil
}
