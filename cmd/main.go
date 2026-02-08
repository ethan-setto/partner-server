package main

import (
	"context"
	"net/http"
	"time"

	"go.uber.org/zap"

	"github.com/setto-labs/partner-server/internal/auth"
	"github.com/setto-labs/partner-server/internal/config"
	"github.com/setto-labs/partner-server/internal/contentconfig"
	"github.com/setto-labs/partner-server/internal/health"
	"github.com/setto-labs/partner-server/internal/image"
	"github.com/setto-labs/partner-server/internal/localseed"
	"github.com/setto-labs/partner-server/internal/middleware"
	"github.com/setto-labs/partner-server/internal/product"
	"github.com/setto-labs/partner-server/internal/store"
	shareddb "github.com/setto-labs/server-modules-go/dynamodb"
	"github.com/setto-labs/server-modules-go/logger"
	"github.com/setto-labs/server-modules-go/ratelimit"
	rlstore "github.com/setto-labs/server-modules-go/ratelimit/store"
	"github.com/setto-labs/server-modules-go/secretsmanager"
	walletauth "github.com/setto-wallet/wallet-server-sdk"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		panic("Failed to load config: " + err.Error())
	}
	ctx := context.Background()

	// Initialize logger
	if err := logger.Init(cfg.AppEnv()); err != nil {
		panic("Failed to initialize logger: " + err.Error())
	}
	defer logger.Sync()
	log := logger.Get()

	// Load content config (필드 길이 제한 등)
	if err := contentconfig.Load("config/content-config.yaml"); err != nil {
		log.Fatal("Failed to load content config", zap.Error(err))
	}
	log.Info("Content config loaded")

	// Initialize Secrets Manager client
	smOpts := secretsmanager.Options{
		Region:              cfg.AWSRegion(),
		Endpoint:            cfg.SecretsManagerEndpoint(),
		UseLocalCredentials: cfg.IsLocal(),
	}
	sm, err := secretsmanager.NewClient(ctx, smOpts)
	if err != nil {
		log.Fatal("Failed to create Secrets Manager client", zap.Error(err))
	}

	// Local environment: seed Secrets Manager data
	if cfg.IsLocal() {
		if err := localseed.SeedAll(ctx, sm.SM(), cfg.AppEnv()); err != nil {
			log.Warn("localseed: seed failed", zap.Error(err))
		}
	}

	// Initialize DynamoDB client
	var dbOpts shareddb.Options
	if cfg.IsLocal() {
		dbOpts = shareddb.LocalOptions()
		dbOpts.Region = cfg.AWSRegion()
		dbOpts.Endpoint = cfg.DynamoDBEndpoint()
	} else {
		dbOpts = shareddb.DefaultOptions()
		dbOpts.Region = cfg.AWSRegion()
	}

	db, err := shareddb.NewClient(ctx, dbOpts)
	if err != nil {
		log.Fatal("Failed to create DynamoDB client", zap.Error(err))
	}

	// Get Partner Key from Secrets Manager (for Wallet Server communication)
	partnerKey, err := sm.GetSecret(ctx, config.SecretPartnerKey)
	if err != nil {
		log.Fatal("Failed to get Partner Key from Secrets Manager", zap.Error(err))
	}

	// Initialize Merchant Client (Partner Server → Wallet Server gRPC)
	merchantClient, err := walletauth.NewMerchantClient(walletauth.MerchantClientConfig{
		GRPCAddr:   cfg.WalletGRPCAddr(),
		PartnerKey: partnerKey,
	})
	if err != nil {
		log.Fatal("Failed to create Merchant Client", zap.Error(err))
	}
	defer merchantClient.Close()
	log.Info("Merchant Client initialized", zap.String("addr", cfg.WalletGRPCAddr()))

	// Initialize Verification Client (Partner Server → Wallet Server gRPC)
	verificationClient, err := walletauth.NewVerificationClient(walletauth.VerificationClientConfig{
		GRPCAddr:   cfg.WalletGRPCAddr(),
		PartnerKey: partnerKey,
	})
	if err != nil {
		log.Fatal("Failed to create Verification Client", zap.Error(err))
	}
	defer verificationClient.Close()
	log.Info("Verification Client initialized", zap.String("addr", cfg.WalletGRPCAddr()))

	// Cookie 설정: Local은 localStorage, Dev/Staging/Prod는 httpOnly 쿠키
	var cookieConfig *auth.CookieConfig
	if cfg.UseCookieAuth() {
		cookieConfig = auth.NewCookieConfig(cfg.CookieDomain(), cfg.CookieSecure(), cfg.CookieSameSite())
		log.Info("Auth mode: httpOnly cookies",
			zap.String("domain", cfg.CookieDomain()),
			zap.Bool("secure", cfg.CookieSecure()),
			zap.String("same_site", cfg.CookieSameSite()))
	} else {
		log.Info("Auth mode: localStorage (local development)")
	}

	// Initialize Firebase verifier
	firebaseVerifier := auth.NewFirebaseVerifier(cfg.FirebaseProjectID())
	log.Info("Firebase verifier initialized",
		zap.String("project_id", cfg.FirebaseProjectID()))

	// Initialize auth repository (partner users + refresh tokens)
	authRepo := auth.NewRepository(db,
		cfg.TableName("users"),
		cfg.TableName("refresh-tokens"),
	)

	// Parse token durations
	accessDuration := 15 * time.Minute
	refreshDuration := 7 * 24 * time.Hour
	if d, err := time.ParseDuration(cfg.Auth.AccessTokenDuration); err == nil {
		accessDuration = d
	}
	if d, err := time.ParseDuration(cfg.Auth.RefreshTokenDuration); err == nil {
		refreshDuration = d
	}

	// Initialize JWT issuer (partner-server's own tokens)
	issuer, err := auth.NewIssuer(auth.IssuerConfig{
		Issuer:               cfg.AuthIssuer(),
		AccessTokenDuration:  accessDuration,
		RefreshTokenDuration: refreshDuration,
	}, authRepo)
	if err != nil {
		log.Fatal("Failed to create JWT issuer", zap.Error(err))
	}
	log.Info("JWT issuer initialized",
		zap.String("issuer", cfg.AuthIssuer()),
		zap.Duration("access_duration", accessDuration),
		zap.Duration("refresh_duration", refreshDuration))

	// Auth middleware (partner-server 자체 JWT 검증)
	authMiddleware := auth.NewMiddleware(issuer, cookieConfig)

	// Auth handler (login, refresh, logout, session, setto-link)
	authHandler := auth.NewHandler(firebaseVerifier, issuer, authRepo, cookieConfig, authMiddleware, verificationClient)

	// Initialize repositories
	storeRepo := store.NewRepository(db, cfg.TableName("stores"))
	productRepo := product.NewRepository(db, cfg.TableName("products"))

	// Initialize handlers
	healthHandler := health.NewHandler()
	storeHandler := store.NewHandler(storeRepo, authMiddleware, merchantClient, verificationClient, authRepo, cfg)
	productHandler := product.NewHandler(productRepo, storeRepo, authMiddleware, cfg)

	// Initialize image handler (S3/MinIO)
	imageHandler, err := image.NewHandler(cfg, authMiddleware, storeRepo, productRepo)
	if err != nil {
		log.Fatal("Failed to create image handler", zap.Error(err))
	}
	log.Info("Image handler initialized",
		zap.String("bucket", cfg.ImageBucketName()),
		zap.String("base_url", cfg.ImageBaseURL()))

	// Setup routes
	mux := http.NewServeMux()
	healthHandler.RegisterRoutes(mux)
	authHandler.RegisterRoutes(mux)
	storeHandler.RegisterRoutes(mux)
	productHandler.RegisterRoutes(mux)
	imageHandler.RegisterRoutes(mux)

	// Setup middleware chain
	// Order: CORS -> RateLimit -> Security -> Handler
	var handler http.Handler = mux

	// Security middleware (body size limit, security headers)
	handler = middleware.SecurityMiddleware(handler)

	// Rate limiting with path-based rules (DynamoDB Store)
	rlConfig, err := ratelimit.LoadConfig("config/ratelimit.yaml")
	if err != nil {
		log.Warn("Failed to load ratelimit config, using defaults", zap.Error(err))
		rlConfig = ratelimit.DefaultConfig()
	}
	rlStore := rlstore.NewDynamoDBStore(db.DB(), cfg.TableName("ratelimits"))
	rateLimiter := ratelimit.New(rlStore, rlConfig)
	handler = rateLimiter.HTTPMiddleware(handler)

	// CORS middleware (Security: Fail-Close)
	if err := middleware.ValidateCORSOrigins(cfg.AllowedOrigins()); err != nil {
		log.Fatal("CORS configuration error", zap.Error(err))
	}
	corsMiddleware := middleware.NewCORSMiddleware(cfg.AllowedOrigins())
	handler = corsMiddleware.Middleware(handler)

	// Startup logging
	log.Info("Partner Server starting",
		zap.String("port", cfg.HTTPPort()),
		zap.String("env", cfg.AppEnv()))
	log.Info("Security settings",
		zap.String("rate_limit", "write: 20/min, read: 100/min"),
		zap.String("body_limit", "1MB"))
	log.Info("CORS settings", zap.Strings("allowed_origins", cfg.AllowedOrigins()))

	// HTTP 서버 (TLS는 nginx/ALB가 종료)
	if err := http.ListenAndServe(":"+cfg.HTTPPort(), handler); err != nil {
		log.Fatal("Failed to start server", zap.Error(err))
	}
}
