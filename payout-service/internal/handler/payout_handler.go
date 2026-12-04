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
	if req.EventID == "" || req.PayoutID == "" {
		writeBadRequest(c, "event_id and payout_id required")
		return
	}

	// Durable inbox first; always 200 after accept so banks stop retrying.
	if err := h.svc.EnqueueWebhook(c.Request.Context(), req.EventID, req.PayoutID, body); err != nil {
		slog.Error("webhook inbox insert failed",
			"payout_id", req.PayoutID,
			"event_id", req.EventID,
			"error", err,
		)
		writeError(c, http.StatusInternalServerError, "internal_error", "failed to accept webhook")
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "webhook accepted"})
}
