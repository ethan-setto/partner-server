package product

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/setto-labs/partner-server/internal/auth"
	"github.com/setto-labs/partner-server/internal/contentconfig"
	"github.com/setto-labs/partner-server/internal/response"
	"github.com/setto-labs/server-modules-go/logger"
	pberr "github.com/setto-labs/setto-proto/gen/error"
	"github.com/setto-labs/server-modules-go/util"
	"go.uber.org/zap"
)

// CreateProduct handles POST /api/my/stores/{store_id}/products
// Protected: 크리에이터가 자신의 스토어에 상품 등록
// 1. 입력 검증 (상품명, 설명, 가격, 재고, 이미지 등)
// 2. Partner Server DB에 Product 생성
func (h *Handler) CreateProduct(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := auth.GetUserID(ctx)
	storeID := r.PathValue("store_id")
	log := logger.Get()

	// 보안: Path Parameter 입력 검증 (Injection 방지)
	if !util.IsValidULID(storeID) {
		response.Error(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_ID.String(), "Invalid store ID format")
		return
	}

	// 스토어 소유권 확인
	_, err := h.storeRepo.GetByID(ctx, storeID)
	if err != nil {
		response.Error(w, http.StatusNotFound, pberr.ResourceError_RESOURCE_NOT_FOUND.String(), "Store not found")
		return
	}
	// TODO: Store에 owner_user_id 필드 추가 후 소유권 확인
	_ = userID

	// 스토어당 최대 상품 수 제한 확인
	productCount, err := h.repo.CountByStoreID(ctx, storeID)
	if err != nil {
		log.Error("Failed to count products", zap.String("store_id", storeID), zap.Error(err))
		response.Error(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to count products")
		return
	}
	if productCount >= contentconfig.MaxProductsPerStore() {
		response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_PRODUCT_LIMIT_EXCEEDED.String(), "Maximum products per store limit exceeded")
		return
	}

	var req CreateProductRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_REQUEST.String(), "Invalid request body")
		return
	}
	req.StoreID = storeID

	// ========== 입력 검증 ==========

	// 1. 상품명 검증 (3~20자)
	trimmedName := strings.TrimSpace(req.Name)
	if trimmedName == "" {
		response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_PRODUCT_NAME_REQUIRED.String(), "Product name is required")
		return
	}
	nameLen := len([]rune(trimmedName)) // 유니코드 글자 수 기준
	if nameLen < contentconfig.ProductNameMin() {
		response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_PRODUCT_NAME_TOO_SHORT.String(), "Product name is too short")
		return
	}
	if nameLen > contentconfig.ProductNameMax() {
		response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_PRODUCT_NAME_TOO_LONG.String(), "Product name is too long")
		return
	}
	req.Name = trimmedName

	// 3. 상품 설명 검증 (0~500자)
	descLen := len([]rune(req.Description))
	if descLen > contentconfig.ProductDescriptionMax() {
		response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_PRODUCT_DESC_TOO_LONG.String(), "Product description is too long")
		return
	}

	// 4. 가격 검증 ($1~$3000)
	if strings.TrimSpace(req.Price) == "" {
		response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_AMOUNT_REQUIRED.String(), "Price is required")
		return
	}
	price, err := strconv.ParseFloat(req.Price, 64)
	if err != nil {
		response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_AMOUNT_INVALID_FORMAT.String(), "Invalid price format")
		return
	}
	if price < contentconfig.ProductPriceMin() {
		response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_AMOUNT_TOO_LOW.String(), "Price is below minimum")
		return
	}
	if price > contentconfig.ProductPriceMax() {
		response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_AMOUNT_TOO_HIGH.String(), "Price exceeds maximum")
		return
	}

	// 5. 재고 검증 (-1: 무제한, 0 이상: 재고 수량)
	if req.Stock < contentconfig.StockUnlimited() {
		response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_INVALID_STOCK.String(), "Invalid stock value")
		return
	}

	// 6. 태그 길이 검증
	if len([]rune(req.Tag)) > contentconfig.ProductTagMax() {
		response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_PRODUCT_TAG_TOO_LONG.String(), "Product tag is too long")
		return
	}

	// 7. 이미지 개수 검증
	if len(req.MainImageURLs) > contentconfig.ProductMainImageURLsMax() {
		response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_PRODUCT_MAIN_IMAGES_TOO_MANY.String(), "Too many main images")
		return
	}
	if len(req.DetailURLs) > contentconfig.ProductDetailURLsMax() {
		response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_PRODUCT_DETAIL_IMAGES_TOO_MANY.String(), "Too many detail images")
		return
	}

	// ========== Partner Server에 Product 생성 ==========
	product, err := h.repo.Create(ctx, &req)
	if err != nil {
		log.Error("Failed to create product",
			zap.Error(err))
		response.Error(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to create product")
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

	response.Created(w, resp)
}
