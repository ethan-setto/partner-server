// Package config provides Partner Server configuration.
package config

import (
	"fmt"
	"os"

	sharedconfig "github.com/setto-labs/server-modules-go/config"
)

// Secret names in AWS Secrets Manager
const (
	SecretPartnerKey      = "partner/partner-key"
	SecretJWTSigningKey   = "partner/jwt-signing-key"
)

// Config is the Partner Server configuration.
// 환경변수(env)는 시스템 설정, yaml은 런타임 옵션.
type Config struct {
	Server   ServerConfig   `yaml:"server"`
	AWS      AWSConfig      `yaml:"aws"`
	Database DatabaseConfig `yaml:"database"`
	Services ServicesConfig `yaml:"services"`
	Auth     AuthConfig     `yaml:"auth"`
	Storage  StorageConfig  `yaml:"storage"`
	CORS     CORSConfig     `yaml:"cors"`
	Cookie   CookieConfig   `yaml:"cookie"`
	Image    ImageConfig    `yaml:"image"`
}

// AuthConfig holds authentication settings.
type AuthConfig struct {
	// Firebase Project ID for verifying Firebase ID Tokens
	FirebaseProjectID string `yaml:"firebase_project_id" env:"FIREBASE_PROJECT_ID"`
	// JWT Issuer claim (e.g., "https://partner.setto.com")
	Issuer string `yaml:"issuer" env:"AUTH_ISSUER"`
	// Access token duration (default: 15m)
	AccessTokenDuration string `yaml:"access_token_duration" env:"AUTH_ACCESS_TOKEN_DURATION"`
	// Refresh token duration (default: 7d)
	RefreshTokenDuration string `yaml:"refresh_token_duration" env:"AUTH_REFRESH_TOKEN_DURATION"`
}

// ServerConfig holds basic server settings.
type ServerConfig struct {
	HTTPPort int `yaml:"http_port" env:"HTTP_PORT"` // 기본값: 8080
}

// AWSConfig holds AWS settings.
type AWSConfig struct {
	Region                 string `yaml:"region" env:"AWS_REGION"`
	DynamoDBEndpoint       string `yaml:"dynamodb_endpoint" env:"DYNAMODB_ENDPOINT"`
	SecretsManagerEndpoint string `yaml:"secrets_manager_endpoint" env:"SECRETS_MANAGER_ENDPOINT"`
}

// DatabaseConfig holds DynamoDB settings.
type DatabaseConfig struct {
	TablePrefix string `yaml:"table_prefix" env:"TABLE_PREFIX"`
}

// ServicesConfig holds external service URLs.
// Wallet Server는 별도 법인 - Staging/Prod에서 외부 통신 (TLS 필수)
type ServicesConfig struct {
	// WalletGRPCAddr: gRPC 주소 (e.g., "localhost:50051" or "wallet.setto.com:443")
	WalletGRPCAddr string `yaml:"wallet_grpc_addr" env:"WALLET_GRPC_ADDR"`
	// WalletHTTPURL: JWKS HTTP URL (e.g., "http://localhost:50052" or "https://wallet.setto.com")
	WalletHTTPURL string `yaml:"wallet_http_url" env:"WALLET_HTTP_URL"`
	// WalletIssuer: Wallet JWT issuer (Wallet Server AUTH_ISSUER와 일치해야 함)
	// e.g., "http://localhost:50051" (local) or "https://wallet.setto.com" (prod)
	WalletIssuer string `yaml:"wallet_issuer" env:"WALLET_ISSUER"`
}

// StorageConfig holds S3/CDN settings.
type StorageConfig struct {
	S3Bucket  string `yaml:"s3_bucket" env:"S3_BUCKET"`
	CDNDomain string `yaml:"cdn_domain" env:"CDN_DOMAIN"`
}

// CORSConfig holds CORS settings (Fail-Close).
// 모든 환경에서 allowed_origins 명시 필수 (wildcard '*' 금지)
type CORSConfig struct {
	AllowedOrigins []string `yaml:"allowed_origins" env:"CORS_ALLOWED_ORIGINS"`
}

// CookieConfig holds httpOnly cookie settings for Production.
// Local: localStorage (localEmulator 모드) - localhost HTTP 개발용
// Dev/Staging/Prod: httpOnly 쿠키 - AWS HTTPS 배포
type CookieConfig struct {
	Domain   string `yaml:"domain" env:"COOKIE_DOMAIN"`      // e.g., ".setto.com"
	Secure   bool   `yaml:"secure" env:"COOKIE_SECURE"`      // HTTPS only (prod: true)
	SameSite string `yaml:"same_site" env:"COOKIE_SAMESITE"` // "Strict", "Lax", "None"
}

// Load loads configuration from YAML file based on APP_ENV.
// YAML 파일 경로: config/{APP_ENV}.yaml
func Load() (*Config, error) {
	env := os.Getenv("APP_ENV")
	if env == "" {
		env = "local"
	}

	configPath := fmt.Sprintf("config/%s.yaml", env)

	var cfg Config
	if err := sharedconfig.Load(configPath, &cfg); err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}

	return &cfg, nil
}

// AppEnv returns the current environment.
func (c *Config) AppEnv() string {
	env := os.Getenv("APP_ENV")
	if env == "" {
		return "local"
	}
	return env
}

// IsLocal returns true if running in local environment.
func (c *Config) IsLocal() bool {
	return c.AppEnv() == "local"
}

// TableName returns the full table name with prefix (e.g., partner-users).
// Environment isolation is handled by separate AWS accounts/LocalStack instances.
func (c *Config) TableName(base string) string {
	return c.Database.TablePrefix + base
}

// HTTPPort returns the HTTP port (with default).
func (c *Config) HTTPPort() string {
	if c.Server.HTTPPort == 0 {
		return "8080"
	}
	return fmt.Sprintf("%d", c.Server.HTTPPort)
}

// DynamoDBEndpoint returns the DynamoDB endpoint.
func (c *Config) DynamoDBEndpoint() string {
	return c.AWS.DynamoDBEndpoint
}

// SecretsManagerEndpoint returns the Secrets Manager endpoint.
func (c *Config) SecretsManagerEndpoint() string {
	return c.AWS.SecretsManagerEndpoint
}

// AWSRegion returns the AWS region.
func (c *Config) AWSRegion() string {
	return c.AWS.Region
}

// AllowedOrigins returns the CORS allowed origins.
func (c *Config) AllowedOrigins() []string {
	return c.CORS.AllowedOrigins
}

// WalletGRPCAddr returns the Wallet Server gRPC address.
// e.g., "localhost:50051" (local) or "wallet.setto.com:443" (prod)
func (c *Config) WalletGRPCAddr() string {
	return c.Services.WalletGRPCAddr
}

// WalletJWKSURL returns the Wallet Server JWKS URL.
// e.g., "http://localhost:50052/.well-known/jwks.json" or "https://wallet.setto.com/.well-known/jwks.json"
func (c *Config) WalletJWKSURL() string {
	return c.Services.WalletHTTPURL + "/.well-known/jwks.json"
}

// WalletIssuer returns the Wallet Server issuer (for token validation).
// Wallet Server의 AUTH_ISSUER와 일치해야 함.
func (c *Config) WalletIssuer() string {
	return c.Services.WalletIssuer
}

// S3Bucket returns the S3 bucket name.
func (c *Config) S3Bucket() string {
	return c.Storage.S3Bucket
}

// CDNDomain returns the CDN domain.
func (c *Config) CDNDomain() string {
	return c.Storage.CDNDomain
}

// CookieDomain returns the cookie domain (e.g., ".setto.com").
// Empty for local development (defaults to request host).
func (c *Config) CookieDomain() string {
	return c.Cookie.Domain
}

// CookieSecure returns whether cookies require HTTPS.
func (c *Config) CookieSecure() bool {
	return c.Cookie.Secure
}

// CookieSameSite returns the SameSite setting.
// Returns "Lax" as default if not configured.
func (c *Config) CookieSameSite() string {
	if c.Cookie.SameSite == "" {
		return "Lax"
	}
	return c.Cookie.SameSite
}

// FirebaseProjectID returns the Firebase project ID for token verification.
func (c *Config) FirebaseProjectID() string {
	return c.Auth.FirebaseProjectID
}

// AuthIssuer returns the JWT issuer claim.
func (c *Config) AuthIssuer() string {
	if c.Auth.Issuer == "" {
		return "http://localhost:8080"
	}
	return c.Auth.Issuer
}

// UseCookieAuth returns true if httpOnly cookies should be used.
// Local: localStorage (localEmulator 모드) - localhost HTTP 개발용
// Dev/Staging/Prod: httpOnly 쿠키 (AWS HTTPS 배포)
func (c *Config) UseCookieAuth() bool {
	// Local 환경만 localStorage 사용 (HTTP localhost)
	// Dev/Staging/Prod는 모두 HTTPS이므로 httpOnly 쿠키 사용
	return !c.IsLocal()
}

// ImageConfig holds image upload settings (S3/MinIO).
// 이미지 규격(specs)은 content-config.yaml에서 관리 (contentconfig 패키지 참조)
type ImageConfig struct {
	// S3 호환 설정
	Endpoint     string `yaml:"endpoint" env:"IMAGE_ENDPOINT"`             // MinIO: http://localhost:9000, AWS: empty
	BucketName   string `yaml:"bucket_name" env:"IMAGE_BUCKET_NAME"`       // e.g., partner-images-local
	Region       string `yaml:"region" env:"IMAGE_REGION"`                 // e.g., ap-southeast-1
	UsePathStyle bool   `yaml:"use_path_style" env:"IMAGE_USE_PATH_STYLE"` // MinIO: true, AWS: false
	AccessKey    string `yaml:"access_key" env:"IMAGE_ACCESS_KEY"`         // MinIO: minioadmin, AWS: IAM Role 사용시 빈 값
	SecretKey    string `yaml:"secret_key" env:"IMAGE_SECRET_KEY"`         // MinIO: minioadmin, AWS: IAM Role 사용시 빈 값

	// 클라이언트에 반환할 Base URL
	BaseURL string `yaml:"base_url" env:"IMAGE_BASE_URL"` // e.g., http://localhost:9000/partner-images-local
}

// ImageBaseURL returns the base URL for image URLs.
func (c *Config) ImageBaseURL() string {
	return c.Image.BaseURL
}

// ImageBucketName returns the S3 bucket name.
func (c *Config) ImageBucketName() string {
	return c.Image.BucketName
}

// ValidateImageURL checks if the URL is from our S3 bucket.
// Empty URL is valid (optional field).
func (c *Config) ValidateImageURL(url string) bool {
	if url == "" {
		return true
	}
	baseURL := c.Image.BaseURL
	if len(url) < len(baseURL) {
		return false
	}
	return url[:len(baseURL)] == baseURL
}

// ValidateImageURLs validates a slice of image URLs.
// Returns true if all URLs are valid.
func (c *Config) ValidateImageURLs(urls []string) bool {
	for _, url := range urls {
		if !c.ValidateImageURL(url) {
			return false
		}
	}
	return true
}

// ImageKeyToURL converts an S3 key to a full public URL.
// DB에는 key만 저장하고, 응답 시 이 함수로 full URL 생성.
func (c *Config) ImageKeyToURL(key string) string {
	if key == "" {
		return ""
	}
	return fmt.Sprintf("%s/%s", c.Image.BaseURL, key)
}

// ImageKeysToURLs converts multiple S3 keys to full public URLs.
func (c *Config) ImageKeysToURLs(keys []string) []string {
	if keys == nil {
		return nil
	}
	urls := make([]string, len(keys))
	for i, key := range keys {
		urls[i] = c.ImageKeyToURL(key)
	}
	return urls
}
