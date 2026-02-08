package store

import (
	"encoding/json"
	"net/http"

	"go.uber.org/zap"

	"github.com/setto-labs/partner-server/internal/auth"
	"github.com/setto-labs/partner-server/internal/response"
	"github.com/setto-labs/server-modules-go/logger"
	"github.com/setto-labs/server-modules-go/util"
	pberr "github.com/setto-labs/setto-proto/gen/error"
	walletauth "github.com/setto-wallet/wallet-server-sdk"
)

// GetMerchant retrieves merchant (wallet address) information.
// Proxies to Wallet Server's GetMerchant RPC.
// GET /api/my/stores/{store_id}/merchant
func (h *Handler) GetMerchant(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := auth.GetUserID(ctx)

	storeID := r.PathValue("store_id")
	if !util.IsValidULID(storeID) {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_ID.String(), "Invalid store ID format")
		return
	}

	// 1. Verify store ownership
	store, err := h.repo.GetByID(ctx, storeID)
	if err != nil {
		logger.Get().Error("failed to get store", zap.Error(err))
		writeError(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to get store")
		return
	}
	if store == nil || store.UserID != userID {
		writeError(w, http.StatusNotFound, pberr.PaymentError_PAYMENT_MERCHANT_NOT_FOUND.String(), "Store not found")
		return
	}

	// 2. Get merchant from Wallet Server
	merchantResp, err := h.merchantClient.GetMerchant(ctx, store.MerchantID)
	if err != nil {
		if walletErr, ok := walletauth.IsWalletError(err); ok {
			writeError(w, http.StatusBadRequest, walletErr.Code, walletErr.Message)
			return
		}
		logger.Get().Error("failed to get merchant from wallet server",
			zap.String("merchant_id", store.MerchantID),
			zap.Error(err))
		writeError(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to get merchant")
		return
	}

	response.JSON(w, http.StatusOK, MerchantResponse{
		MerchantID:       merchantResp.MerchantID,
		PayoutEVMAddress: merchantResp.PayoutEVMAddress,
		PayoutSVMAddress: merchantResp.PayoutSVMAddress,
	})
}

// UpdateMerchant updates merchant wallet addresses.
// Proxies to Wallet Server's UpdateMerchant RPC with OTT.
// PUT /api/my/stores/{store_id}/merchant
func (h *Handler) UpdateMerchant(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := auth.GetUserID(ctx)

	storeID := r.PathValue("store_id")
	if !util.IsValidULID(storeID) {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_ID.String(), "Invalid store ID format")
		return
	}

	// Parse request body
	var req UpdateMerchantRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, pberr.ValidationError_VALIDATION_INVALID_FORMAT.String(), "Invalid request body")
		return
	}

	// OTT is required
	if req.OneTimeToken == "" {
		writeError(w, http.StatusBadRequest, pberr.PaymentError_PAYMENT_OTT_REQUIRED.String(), "One-Time Token is required")
		return
	}

	// 1. Verify store ownership
	store, err := h.repo.GetByID(ctx, storeID)
	if err != nil {
		logger.Get().Error("failed to get store", zap.Error(err))
		writeError(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to get store")
		return
	}
	if store == nil || store.UserID != userID {
		writeError(w, http.StatusNotFound, pberr.PaymentError_PAYMENT_MERCHANT_NOT_FOUND.String(), "Store not found")
		return
	}

	// 2. Update merchant via Wallet Server
	merchantResp, err := h.merchantClient.UpdateMerchant(ctx, &walletauth.UpdateMerchantRequest{
		MerchantID:       store.MerchantID,
		OneTimeToken:     req.OneTimeToken,
		PayoutEVMAddress: req.PayoutEVMAddress,
		PayoutSVMAddress: req.PayoutSVMAddress,
	})
	if err != nil {
		if walletErr, ok := walletauth.IsWalletError(err); ok {
			// Map OTT errors to appropriate HTTP status
			status := http.StatusBadRequest
			if walletErr.Code == pberr.PaymentError_PAYMENT_OTT_EXPIRED.String() ||
				walletErr.Code == pberr.PaymentError_PAYMENT_OTT_ALREADY_USED.String() {
				status = http.StatusUnauthorized
			}
			writeError(w, status, walletErr.Code, walletErr.Message)
			return
		}
		logger.Get().Error("failed to update merchant",
			zap.String("merchant_id", store.MerchantID),
			zap.Error(err))
		writeError(w, http.StatusInternalServerError, pberr.SystemError_SYSTEM_INTERNAL.String(), "Failed to update merchant")
		return
	}

	logger.Get().Info("merchant updated",
		zap.String("store_id", storeID),
		zap.String("merchant_id", store.MerchantID),
		zap.String("user_id", userID))

	response.JSON(w, http.StatusOK, MerchantResponse{
		MerchantID:       merchantResp.MerchantID,
		PayoutEVMAddress: merchantResp.PayoutEVMAddress,
		PayoutSVMAddress: merchantResp.PayoutSVMAddress,
	})
}

// UpdateMerchantRequest is the request body for UpdateMerchant.
type UpdateMerchantRequest struct {
	OneTimeToken     string `json:"one_time_token"`
	PayoutEVMAddress string `json:"payout_evm_address,omitempty"`
	PayoutSVMAddress string `json:"payout_svm_address,omitempty"`
}

// MerchantResponse is the response for merchant operations.
type MerchantResponse struct {
	MerchantID       string `json:"merchant_id"`
	PayoutEVMAddress string `json:"payout_evm_address,omitempty"`
	PayoutSVMAddress string `json:"payout_svm_address,omitempty"`
}
