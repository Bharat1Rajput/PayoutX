package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Bharat1Rajput/payoutX/mock-bank/internal/faults"
	"github.com/Bharat1Rajput/payoutX/mock-bank/internal/model"
	"github.com/Bharat1Rajput/payoutX/mock-bank/internal/service"
)

type PayoutHandler struct {
	service *service.PayoutService
	faults  *faults.Config
}

func NewPayoutHandler(service *service.PayoutService, faultCfg *faults.Config) *PayoutHandler {
	return &PayoutHandler{service: service, faults: faultCfg}
}

func (h *PayoutHandler) CreatePayout(c *gin.Context) {
	var req model.CreatePayoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
		return
	}

	result := h.service.CreatePayout(c.Request.Context(), req, c.GetHeader("Idempotency-Key"))
	if result.Timeout {
		c.Status(http.StatusGatewayTimeout)
		return
	}
	if result.Err != nil {
		c.JSON(result.StatusCode, gin.H{"error": result.Err.Error()})
		return
	}
	c.JSON(result.StatusCode, result.Response)
}

func (h *PayoutHandler) GetPayout(c *gin.Context) {
	id := c.Query("payout_id")
	if id == "" {
		id = c.Param("id")
	}
	resp, err := h.service.GetPayout(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *PayoutHandler) UpdateFaults(c *gin.Context) {
	var cfg faults.Config
	if err := c.ShouldBindJSON(&cfg); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
		return
	}
	h.faults.Update(cfg)
	c.JSON(http.StatusOK, h.faults.Snapshot())
}

func (h *PayoutHandler) GetFaults(c *gin.Context) {
	c.JSON(http.StatusOK, h.faults.Snapshot())
}
