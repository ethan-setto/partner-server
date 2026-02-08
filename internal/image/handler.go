// Package image provides image upload handling for Partner Server.
package image

import (
	"context"
	"log"
	"net/http"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/setto-labs/partner-server/internal/auth"
	"github.com/setto-labs/partner-server/internal/config"
	"github.com/setto-labs/partner-server/internal/contentconfig"
	"github.com/setto-labs/partner-server/internal/product"
	"github.com/setto-labs/partner-server/internal/response"
	"github.com/setto-labs/partner-server/internal/store"
	pberr "github.com/setto-labs/setto-proto/gen/error"
)

// Handler handles image upload requests.
type Handler struct {
	cfg            *config.Config
	s3Client       *s3.Client
	authMiddleware *auth.Middleware
	storeRepo      *store.Repository
	productRepo    *product.Repository
}

// NewHandler creates a new image handler.
func NewHandler(cfg *config.Config, authMiddleware *auth.Middleware, storeRepo *store.Repository, productRepo *product.Repository) (*Handler, error) {
	s3Client, err := newS3Client(cfg)
	if err != nil {
		return nil, err
	}

	return &Handler{
		cfg:            cfg,
		s3Client:       s3Client,
		authMiddleware: authMiddleware,
		storeRepo:      storeRepo,
		productRepo:    productRepo,
	}, nil
}

// newS3Client creates an S3 client compatible with both MinIO and AWS S3.
func newS3Client(cfg *config.Config) (*s3.Client, error) {
	opts := []func(*awsconfig.LoadOptions) error{
		awsconfig.WithRegion(cfg.Image.Region),
	}

	// Local 환경만 Static credentials 사용 (Dev/Staging/Prod는 IAM Role)
	if cfg.IsLocal() && cfg.Image.AccessKey != "" && cfg.Image.SecretKey != "" {
		opts = append(opts, awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.Image.AccessKey, cfg.Image.SecretKey, ""),
		))
	}

	awsCfg, err := awsconfig.LoadDefaultConfig(context.Background(), opts...)
	if err != nil {
		return nil, err
	}

	return s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		// Local/MinIO: 커스텀 엔드포인트 설정
		if cfg.Image.Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.Image.Endpoint)
		}
		o.UsePathStyle = cfg.Image.UsePathStyle // MinIO: true, AWS: false
	}), nil
}

// RegisterRoutes registers image routes to the mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	// Store logo
	mux.Handle("POST /api/my/stores/{store_id}/logo", h.authMiddleware.RequireAuth(http.HandlerFunc(h.UploadStoreLogo)))

	// Product main images
	mux.Handle("POST /api/my/products/{product_id}/main-images", h.authMiddleware.RequireAuth(http.HandlerFunc(h.UploadProductMain)))
	mux.Handle("DELETE /api/my/products/{product_id}/main-images", h.authMiddleware.RequireAuth(http.HandlerFunc(h.DeleteProductMainImage)))
	mux.Handle("PATCH /api/my/products/{product_id}/main-images", h.authMiddleware.RequireAuth(http.HandlerFunc(h.ReorderProductMainImages)))

	// Product detail images (메인 이미지와 동일 구조)
	mux.Handle("POST /api/my/products/{product_id}/detail-images", h.authMiddleware.RequireAuth(http.HandlerFunc(h.UploadProductDetail)))
	mux.Handle("DELETE /api/my/products/{product_id}/detail-images", h.authMiddleware.RequireAuth(http.HandlerFunc(h.DeleteProductDetailImage)))
	mux.Handle("PATCH /api/my/products/{product_id}/detail-images", h.authMiddleware.RequireAuth(http.HandlerFunc(h.ReorderProductDetailImages)))
}

// writeError writes a JSON error response.
func writeError(w http.ResponseWriter, status int, code, message string) {
	response.Error(w, status, code, message)
}

// writeJSON writes a JSON success response.
func writeJSON(w http.ResponseWriter, data any) {
	response.OK(w, data)
}

// ImageType represents the type of image being uploaded.
type ImageType string

const (
	ImageTypeProductMain   ImageType = "product_main"
	ImageTypeProductDetail ImageType = "product_detail"
	ImageTypeStoreLogo     ImageType = "store_logo"
)

// IsValid checks if the image type is valid.
func (t ImageType) IsValid() bool {
	switch t {
	case ImageTypeProductMain, ImageTypeProductDetail, ImageTypeStoreLogo:
		return true
	default:
		return false
	}
}

// RequiresProductID returns true if the image type requires a product_id.
func (t ImageType) RequiresProductID() bool {
	return t == ImageTypeProductMain || t == ImageTypeProductDetail
}

// GetSpec returns the image specification for this type.
func (t ImageType) GetSpec() contentconfig.ImageSpec {
	switch t {
	case ImageTypeProductMain:
		return contentconfig.ProductMainImageSpec()
	case ImageTypeProductDetail:
		return contentconfig.ProductDetailImageSpec()
	case ImageTypeStoreLogo:
		return contentconfig.StoreLogoImageSpec()
	default:
		return contentconfig.ImageSpec{}
	}
}

// UploadResponse is the response for image upload.
type UploadResponse struct {
	URL string `json:"url"`
}

// ValidateImageURL checks if the URL is from our S3 bucket.
func (h *Handler) ValidateImageURL(url string) bool {
	if url == "" {
		return true // empty URL is valid (optional field)
	}
	return len(url) >= len(h.cfg.Image.BaseURL) && url[:len(h.cfg.Image.BaseURL)] == h.cfg.Image.BaseURL
}

// ValidateImageURLs validates a slice of image URLs.
func (h *Handler) ValidateImageURLs(urls []string, maxCount int) (string, bool) {
	if len(urls) > maxCount {
		return pberr.ValidationError_VALIDATION_IMAGE_LIMIT_EXCEEDED.String(), false
	}
	for _, url := range urls {
		if !h.ValidateImageURL(url) {
			return pberr.ValidationError_VALIDATION_IMAGE_URL_INVALID.String(), false
		}
	}
	return "", true
}

// deleteS3ByKeyWithLogging deletes an S3 object by key and logs errors.
// Used for cleanup when DB operations fail after S3 upload.
func (h *Handler) deleteS3ByKeyWithLogging(ctx context.Context, key string) {
	if err := h.DeleteFromS3ByKey(ctx, key); err != nil {
		// TODO: 시스템 장애 대응 필요 - orphan 이미지 발생
		log.Printf("[ERROR] Failed to delete S3 object during cleanup: key=%s, err=%v", key, err)
	}
}

// ProductResponse is the response DTO for product with full URLs.
// Note: Price is fetched from Wallet Server, not stored in Partner DB.
type ProductResponse struct {
	ProductID     string   `json:"product_id"`
	StoreID       string   `json:"store_id"`
	Name          string   `json:"name"`
	Description   string   `json:"description,omitempty"`
	Price         string   `json:"price"`
	MainImageURLs []string `json:"main_image_urls,omitempty"`
	DetailURLs    []string `json:"detail_urls,omitempty"`
	Tag           string   `json:"tag,omitempty"`
	Category      string   `json:"category,omitempty"`
	Stock         int      `json:"stock"`
	Status        string   `json:"status"`
	CreatedAt     int64    `json:"created_at"`
	UpdatedAt     int64    `json:"updated_at"`
}

// productToResponse converts a product entity to response with full URLs.
func (h *Handler) productToResponse(p *product.Product) *ProductResponse {
	return &ProductResponse{
		ProductID:     p.ProductID,
		StoreID:       p.StoreID,
		Name:          p.Name,
		Description:   p.Description,
		Price:         p.Price,
		MainImageURLs: h.KeysToURLs(p.MainImageURLs),
		DetailURLs:    h.KeysToURLs(p.DetailURLs),
		Tag:           p.Tag,
		Category:      p.Category,
		Stock:         p.Stock,
		Status:        p.Status,
		CreatedAt:     p.CreatedAt,
		UpdatedAt:     p.UpdatedAt,
	}
}

// ========== Request/Response types for DELETE and REORDER ==========

// DeleteImageRequest is the request body for deleting an image by index (single).
type DeleteImageRequest struct {
	Index int `json:"index"`
}

// DeleteImagesRequest is the request body for deleting multiple images by indexes.
type DeleteImagesRequest struct {
	Indexes []int `json:"indexes"`
}

// ReorderImagesRequest is the request body for reordering images.
type ReorderImagesRequest struct {
	URLs []string `json:"urls"`
}

// SwapImageRequest is the request body for swapping image positions (deprecated).
type SwapImageRequest struct {
	IndexA int `json:"index_a"`
	IndexB int `json:"index_b"`
}
