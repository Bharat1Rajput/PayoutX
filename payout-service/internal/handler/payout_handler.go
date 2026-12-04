package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Bharat1Rajput/payoutX/payout-service/internal/model"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/service"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/webhook"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type PayoutHandler struct {
	svc           *service.PayoutService
	webhookSecret string
}

func NewPayoutHandler(svc *service.PayoutService, webhookSecret string) *PayoutHandler {
	return &PayoutHandler{svc: svc, webhookSecret: webhookSecret}
}

func (h *PayoutHandler) CreatePayout(c *gin.Context) {
	reqID := requestID(c)
	c.Set("request_id", reqID)

	var req model.CreatePayoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBadRequest(c, "invalid json body")
		return
	}

	req.MerchantID = strings.TrimSpace(c.GetHeader("X-Merchant-ID"))
	if req.MerchantID == "" {
		writeError(c, http.StatusBadRequest, "merchant_required", "X-Merchant-ID header is required")
		return
	}
	if _, err := uuid.Parse(req.MerchantID); err != nil {
		writeError(c, http.StatusBadRequest, "merchant_required", "X-Merchant-ID must be a UUID")
		return
	}

	if req.Currency == "" {
		req.Currency = "INR"
	}

	res, created, err := h.svc.CreatePayout(c.Request.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrInvalidRequest):
			writeBadRequest(c, err.Error())
		case errors.Is(err, model.ErrIdempotencyKeyReused):
			writeError(c, http.StatusUnprocessableEntity, "idempotency_key_reused", "idempotency key reused with different payload")
		case errors.Is(err, model.ErrInsufficientFunds):
			writeError(c, http.StatusUnprocessableEntity, "insufficient_funds", "insufficient available balance")
		default:
			slog.Error("create payout failed",
				"request_id", reqID,
				"merchant_id", req.MerchantID,
				"error", err,
			)
			writeError(c, http.StatusInternalServerError, "internal_error", "failed to create payout")
		}
		return
	}

	slog.Info("create payout",
		"request_id", reqID,
		"merchant_id", req.MerchantID,
		"payout_id", res.ID,
		"created", created,
	)

	statusCode := http.StatusOK
	if created {
		statusCode = http.StatusCreated
	}
	c.JSON(statusCode, res)
}

func (h *PayoutHandler) GetPayout(c *gin.Context) {
	payout, err := h.svc.GetPayout(c.Request.Context(), c.Param("id"))
	if err != nil {
		if errors.Is(err, model.ErrPayoutNotFound) {
			writeError(c, http.StatusNotFound, "not_found", "payout not found")
			return
		}
		writeError(c, http.StatusInternalServerError, "internal_error", "failed to get payout")
		return
	}
	c.JSON(http.StatusOK, payout)
}

func (h *PayoutHandler) HandleBankWebhook(c *gin.Context) {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		writeBadRequest(c, "unable to read body")
		return
	}

	if err := webhook.Verify(
		h.webhookSecret,
		c.GetHeader("X-Bank-Timestamp"),
		c.GetHeader("X-Bank-Signature"),
		body,
		5*time.Minute,
	); err != nil {
		writeError(c, http.StatusUnauthorized, "invalid_signature", "webhook signature rejected")
		return
	}

	var req model.BankWebhookRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeBadRequest(c, "invalid json body")
		return
	}

	err = h.svc.UpdatePayoutStatus(
		c.Request.Context(),
		req.PayoutID,
		req.Status,
		"webhook",
		"bank webhook",
	)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrPayoutNotFound):
			writeError(c, http.StatusNotFound, "not_found", "payout not found")
		case errors.Is(err, model.ErrInvalidTransition), errors.Is(err, model.ErrTransitionConflict):
			writeError(c, http.StatusConflict, "invalid_transition", "status transition rejected")
		default:
			writeError(c, http.StatusInternalServerError, "internal_error", "failed to process webhook")
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "webhook processed"})
}

func (h *PayoutHandler) UpdatePayoutStatus(c *gin.Context) {
	payoutID := c.Param("id")
	var req model.UpdateStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBadRequest(c, "invalid json body")
		return
	}

	err := h.svc.UpdatePayoutStatus(
		c.Request.Context(),
		payoutID,
		req.Status,
		"processor",
		"status update",
	)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrPayoutNotFound):
			writeError(c, http.StatusNotFound, "not_found", "payout not found")
		case errors.Is(err, model.ErrInvalidTransition), errors.Is(err, model.ErrTransitionConflict):
			writeError(c, http.StatusConflict, "invalid_transition", "status transition rejected")
		default:
			writeError(c, http.StatusInternalServerError, "internal_error", "failed to update status")
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "status updated"})
}

func (h *PayoutHandler) UpdateBankReference(c *gin.Context) {
	payoutID := c.Param("id")
	var req model.UpdateBankReferenceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBadRequest(c, "invalid json body")
		return
	}

	if err := h.svc.UpdateBankReference(c.Request.Context(), payoutID, req.BankReference); err != nil {
		writeError(c, http.StatusInternalServerError, "internal_error", "failed to update bank reference")
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "bank reference updated"})
}
