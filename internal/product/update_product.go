package product

import (
	"encoding/json"
	"net/http"

	"github.com/setto-labs/partner-server/internal/auth"
	"github.com/setto-labs/partner-server/internal/contentconfig"
	"github.com/setto-labs/partner-server/internal/response"
	pberr "github.com/setto-labs/setto-proto/gen/error"
	"github.com/setto-labs/server-modules-go/util"
)

// UpdateProduct handles PUT /api/my/products/{product_id}
// Protected: 크리에이터가 자신의 상품 수정
func (h *Handler) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	userID := auth.GetUserID(r.Context())
	productID := r.PathValue("product_id")

	// 보안: Path Parameter 입력 검증 (Injection 방지)
	if !util.IsValidULID(productID) {
		response.Error(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_ID.String(), "Invalid product ID format")
		return
	}

	// 상품 조회
	existingProduct, err := h.repo.GetByID(r.Context(), productID)
	if err != nil {
		response.Error(w, http.StatusNotFound, pberr.ResourceError_RESOURCE_NOT_FOUND.String(), "Product not found")
		return
	}

	// 스토어 소유권 확인 (UserID로 검증)
	existingStore, err := h.storeRepo.GetByID(r.Context(), existingProduct.StoreID)
	if err != nil {
		response.Error(w, http.StatusNotFound, pberr.ResourceError_RESOURCE_NOT_FOUND.String(), "Store not found")
		return
	}
	if existingStore.UserID != userID {
		response.Error(w, http.StatusForbidden, pberr.ResourceError_RESOURCE_FORBIDDEN.String(), "You don't have access to this product")
		return
	}

	var req UpdateProductRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_REQUEST.String(), "Invalid request body")
		return
	}

	// ========== 보안: Request Body 입력 검증 ==========

	// 상품명 검증 (선택적 필드)
	if req.Name != nil {
		nameLen := len([]rune(*req.Name))
		if nameLen < contentconfig.ProductNameMin() {
			response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_PRODUCT_NAME_TOO_SHORT.String(), "Product name is too short")
			return
		}
		if nameLen > contentconfig.ProductNameMax() {
			response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_PRODUCT_NAME_TOO_LONG.String(), "Product name is too long")
			return
		}
	}

	// 상품 설명 검증 (선택적 필드)
	if req.Description != nil {
		if len([]rune(*req.Description)) > contentconfig.ProductDescriptionMax() {
			response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_PRODUCT_DESC_TOO_LONG.String(), "Product description is too long")
			return
		}
	}

	// 태그 길이 검증 (선택적 필드)
	if req.Tag != nil {
		if len([]rune(*req.Tag)) > contentconfig.ProductTagMax() {
			response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_PRODUCT_TAG_TOO_LONG.String(), "Product tag is too long")
			return
		}
	}

	// 이미지 개수 및 URL 검증 (선택적 필드)
	if req.MainImageURLs != nil {
		if len(*req.MainImageURLs) > contentconfig.ProductMainImageURLsMax() {
			response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_PRODUCT_MAIN_IMAGES_TOO_MANY.String(), "Too many main images")
			return
		}
		// URL prefix 검증 (우리 S3 도메인인지 확인)
		if !h.cfg.ValidateImageURLs(*req.MainImageURLs) {
			response.Error(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_IMAGE_URL_INVALID.String(), "Invalid image URL")
			return
		}
		// 클라이언트 URL을 key로 변환하여 DB에 저장
		keys := h.urlsToKeys(*req.MainImageURLs)
		req.MainImageURLs = &keys
	}
	if req.DetailURLs != nil {
		if len(*req.DetailURLs) > contentconfig.ProductDetailURLsMax() {
			response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_PRODUCT_DETAIL_IMAGES_TOO_MANY.String(), "Too many detail images")
			return
		}
		// URL prefix 검증 (우리 S3 도메인인지 확인)
		if !h.cfg.ValidateImageURLs(*req.DetailURLs) {
			response.Error(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_IMAGE_URL_INVALID.String(), "Invalid image URL")
			return
		}
		// 클라이언트 URL을 key로 변환하여 DB에 저장
		keys := h.urlsToKeys(*req.DetailURLs)
		req.DetailURLs = &keys
	}

	// 재고 검증 (선택적 필드)
	if req.Stock != nil {
		if *req.Stock < contentconfig.StockUnlimited() {
			response.Error(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_INVALID_STOCK.String(), "Invalid stock value")
			return
		}
	}

	// Status 검증 (선택적 필드) - 화이트리스트 방식
	if req.Status != nil {
		validStatuses := map[string]bool{"active": true, "inactive": true}
		if !validStatuses[*req.Status] {
			response.Error(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_STATUS.String(), "Invalid status value")
			return
		}
	}

	product, err := h.repo.Update(r.Context(), productID, &req)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to update product")
		return
	}

	// 응답 시 key를 full URL로 변환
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
