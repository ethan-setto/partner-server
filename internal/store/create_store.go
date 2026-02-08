package store

import (
	"encoding/json"
	"net/http"
	"unicode/utf8"

	"github.com/setto-labs/partner-server/internal/auth"
	"github.com/setto-labs/partner-server/internal/contentconfig"
	"github.com/setto-labs/partner-server/internal/response"
	"github.com/setto-labs/server-modules-go/logger"
	"github.com/setto-labs/server-modules-go/util"
	pberr "github.com/setto-labs/setto-proto/gen/error"
	walletauth "github.com/setto-wallet/wallet-server-sdk"
	"go.uber.org/zap"
)

// CreateStore handles POST /api/stores
// 1. Wallet Server에 Merchant 생성 (결제 처리용) — email 기반 유저 자동 생성
// 2. Partner Server에 Store 생성 (상점 표시 정보)
//
// Security:
// - Partner Server는 플랫폼 파트너로서 API Key로 Wallet Server와 통신
// - 사용자 이메일로 Wallet Server에 유저 조회/생성 + Merchant 생성 (원자적)
func (h *Handler) CreateStore(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	partnerUserID := auth.GetUserID(ctx) // Partner 세션의 user_id (Store 소유자)
	log := logger.Get()

	var req CreateStoreRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_REQUEST.String(), "Invalid request body")
		return
	}

	// DB에서 사용자 조회 (email + setto_uid)
	user, err := h.authRepo.GetUserByID(ctx, partnerUserID)
	if err != nil || user == nil {
		log.Error("Failed to get user for store creation", zap.String("user_id", partnerUserID), zap.Error(err))
		writeError(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to get user info")
		return
	}

	// Setto 계정 연동 필수
	if user.SettoUID == "" {
		writeError(w, http.StatusForbidden, "SETTO_ACCOUNT_REQUIRED", "Setto account must be linked before creating a store")
		return
	}

	// 폰인증 상태 실시간 조회 (Wallet Server)
	vs, err := h.verificationClient.GetVerificationStatus(ctx, user.SettoUID)
	if err != nil {
		log.Error("Failed to check phone verification", zap.String("setto_uid", user.SettoUID), zap.Error(err))
		writeError(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_RPC_FAILED.String(), "Failed to check verification status")
		return
	}
	if !vs.IsPhoneVerified {
		writeError(w, http.StatusForbidden, "PHONE_VERIFICATION_REQUIRED", "Phone verification is required before creating a store")
		return
	}

	userEmail := user.Email
	if userEmail == "" {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_REQUEST.String(), "User email is required")
		return
	}

	// ===== 입력값 검증 (해킹 방지: 모든 필드 길이 제한) =====
	// Note: utf8.RuneCountInString()으로 문자 수 계산 (바이트 수가 아닌 유니코드 문자 수)
	limits := contentconfig.Limits()

	// 이름 검증 (필수)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_MERCHANT_NAME_REQUIRED.String(), "Store name is required")
		return
	}
	nameLen := utf8.RuneCountInString(req.Name)
	if nameLen < limits.Store.Name.Min {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_NAME_TOO_SHORT.String(), "Store name too short")
		return
	}
	if nameLen > limits.Store.Name.Max {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_NAME_TOO_LONG.String(), "Store name too long")
		return
	}

	// 설명 검증 (선택)
	if utf8.RuneCountInString(req.Description) > limits.Store.Description.Max {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_DESCRIPTION_TOO_LONG.String(), "Description too long")
		return
	}

	// 카테고리 검증 (선택)
	if utf8.RuneCountInString(req.Category) > limits.Store.Category.Max {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_CATEGORY_TOO_LONG.String(), "Category too long")
		return
	}

	// 로고 URL 검증 (선택)
	if len(req.LogoURL) > limits.URL.Max {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_URL_TOO_LONG.String(), "Logo URL too long")
		return
	}

	// 배너 URL 검증 (선택)
	if len(req.BannerURL) > limits.URL.Max {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_URL_TOO_LONG.String(), "Banner URL too long")
		return
	}

	// 정산 주소 검증: EVM 또는 SVM 중 하나는 필수
	if req.PayoutEVMAddress == "" && req.PayoutSVMAddress == "" {
		writeError(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_PAYOUT_ADDRESS_REQUIRED.String(), "At least one payout address (EVM or Solana) is required")
		return
	}

	// EVM 주소 형식 검증
	if req.PayoutEVMAddress != "" {
		if len(req.PayoutEVMAddress) > limits.Address.EVM.Length {
			writeError(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_INVALID_EVM_ADDRESS.String(), "Invalid EVM address format")
			return
		}
		if !util.IsValidEVMAddress(req.PayoutEVMAddress) {
			writeError(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_INVALID_EVM_ADDRESS.String(), "Invalid EVM address format")
			return
		}
	}

	// SVM(Solana) 주소 형식 검증
	if req.PayoutSVMAddress != "" {
		if len(req.PayoutSVMAddress) > limits.Address.SVM.Max {
			writeError(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_INVALID_SVM_ADDRESS.String(), "Invalid Solana address format")
			return
		}
		if !util.IsValidSVMAddress(req.PayoutSVMAddress) {
			writeError(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_INVALID_SVM_ADDRESS.String(), "Invalid Solana address format")
			return
		}
	}

	// Partner user_id 설정 (Store 소유자)
	req.UserID = partnerUserID

	// ===== 비즈니스 제한: 사용자당 최대 스토어 수 체크 =====
	storeCount, err := h.repo.CountByUserID(ctx, partnerUserID)
	if err != nil {
		log.Error("Failed to count user stores",
			zap.String("user_id", partnerUserID),
			zap.Error(err))
		writeError(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to check store limit")
		return
	}
	maxStores := contentconfig.MaxStoresPerUser()
	if storeCount >= maxStores {
		log.Warn("Store limit exceeded",
			zap.String("user_id", partnerUserID),
			zap.Int("current", storeCount),
			zap.Int("max", maxStores))
		writeError(w, http.StatusForbidden, pberr.PaymentError_PAYMENT_STORE_LIMIT_EXCEEDED.String(),
			"Maximum number of stores reached")
		return
	}

	// 1. Wallet Server에 Merchant 생성
	// Store 생성 시 Merchant도 함께 생성 (1 Store = 1 Merchant)
	// FeeRate는 빈 값 → Wallet Server에서 기본값(2.5%) 적용
	// Email 기반: Wallet Server에서 유저 조회/생성 + Merchant 생성 (원자적)
	merchantResp, err := h.merchantClient.CreateMerchant(ctx, &walletauth.CreateMerchantRequest{
		Email:            userEmail,
		Name:             req.Name,
		PayoutEVMAddress: req.PayoutEVMAddress,
		PayoutSVMAddress: req.PayoutSVMAddress,
	})
	if err != nil {
		log.Error("Failed to create merchant in Wallet Server",
			zap.Error(err))

		if walletErr, ok := walletauth.IsWalletError(err); ok {
			writeError(w, http.StatusBadRequest, walletErr.Code, walletErr.Message)
			return
		}
		writeError(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_RPC_FAILED.String(), "Failed to create merchant")
		return
	}
	log.Info("Merchant created in Wallet Server",
		zap.String("merchant_id", merchantResp.MerchantID))

	// 2. Partner Server에 Store 생성
	// MerchantID는 Wallet Server에서 생성된 ID 사용
	req.MerchantID = merchantResp.MerchantID

	store, err := h.repo.Create(ctx, &req)
	if err != nil {
		// TODO: Wallet Server의 Merchant 삭제 (롤백) - 현재는 로그만 남김
		log.Error("Failed to create store, but merchant already created",
			zap.String("merchant_id", merchantResp.MerchantID),
			zap.Error(err))
		writeError(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to create store")
		return
	}

	response.Created(w, h.storeToResponse(store))
}
