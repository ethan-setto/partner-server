package product

import (
	"net/http"

	"github.com/setto-labs/partner-server/internal/response"
	pberr "github.com/setto-labs/setto-proto/gen/error"
	"github.com/setto-labs/server-modules-go/util"
)

// ProductResponse is the API response for a product with image URLs resolved.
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

// GetProduct handles GET /api/product/{product_id}
// Public: 고객이 상품 상세 페이지를 조회
func (h *Handler) GetProduct(w http.ResponseWriter, r *http.Request) {
	productID := r.PathValue("product_id")

	// 보안: Path Parameter 입력 검증 (Injection 방지)
	if !util.IsValidULID(productID) {
		response.Error(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_ID.String(), "Invalid product ID format")
		return
	}

	product, err := h.repo.GetByID(r.Context(), productID)
	if err != nil {
		response.Error(w, http.StatusNotFound, pberr.ResourceError_RESOURCE_NOT_FOUND.String(), "Product not found")
		return
	}

	// DB에 저장된 key를 full URL로 변환하여 응답
	resp := ProductResponse{
		ProductID:     product.ProductID,
		StoreID:       product.StoreID,
		Name:          product.Name,
		Description:   product.Description,
		Price:         product.Price,
		MainImageURLs: h.keysToURLs(product.MainImageURLs),
		DetailURLs:    h.keysToURLs(product.DetailURLs),
		Tag:           product.Tag,
		Category:      product.Category,
		Stock:         product.Stock,
		Status:        product.Status,
		CreatedAt:     product.CreatedAt,
		UpdatedAt:     product.UpdatedAt,
	}

	response.OK(w, resp)
}
