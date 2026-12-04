package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand"
	"net/http"
	"time"

	"github.com/Bharat1Rajput/payoutX/mock-bank/internal/model"
	"github.com/Bharat1Rajput/payoutX/mock-bank/internal/store"
	"github.com/google/uuid"
)

type PayoutService struct {
	webhookURL string
	httpClient *http.Client
}

func NewPayoutService(webhookURL string, timeout time.Duration) *PayoutService {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	return &PayoutService{
		webhookURL: webhookURL,
		httpClient: &http.Client{Timeout: timeout},
	}
}

func (s *PayoutService) CreatePayout(req model.CreatePayoutRequest) (*model.CreatePayoutResponse, error) {
	slog.Info("received payout request", "payout_id", req.PayoutID, "amount", req.Amount)

	if rand.Intn(100) < 70 {
		slog.Warn("bank temporarily unavailable", "payout_id", req.PayoutID)
		return nil, errors.New("temporary bank failure")
	}

	ref := fmt.Sprintf("BANK-%s", uuid.NewString())
	slog.Info("bank accepted payout", "payout_id", req.PayoutID, "bank_reference", ref)

	store.Save(store.Payout{
		PayoutID:      req.PayoutID,
		Status:        "SUCCESS",
		BankReference: ref,
	})

	go func() {
		time.Sleep(5 * time.Second)
		webhook := model.BankWebhookRequest{
			PayoutID: req.PayoutID,
			Status:   "SUCCESS",
		}
		body, err := json.Marshal(webhook)
		if err != nil {
			slog.Error("webhook marshal error", "error", err)
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), s.httpClient.Timeout)
		defer cancel()

		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.webhookURL, bytes.NewBuffer(body))
		if err != nil {
			slog.Error("webhook request build error", "error", err)
			return
		}
		httpReq.Header.Set("Content-Type", "application/json")

		resp, err := s.httpClient.Do(httpReq)
		if err != nil {
			slog.Error("webhook send error", "error", err)
			return
		}
		defer resp.Body.Close()
		slog.Info("webhook sent", "payout_id", req.PayoutID, "status_code", resp.StatusCode)
	}()

	return &model.CreatePayoutResponse{
		BankReference: ref,
		Status:        "accepted",
	}, nil
}

func (s *PayoutService) GetPayout(payoutID string) (*model.GetPayoutResponse, error) {
	payout, ok := store.Get(payoutID)
	if !ok {
		return nil, fmt.Errorf("payout not found")
	}
	return &model.GetPayoutResponse{
		PayoutID: payout.PayoutID,
		Status:   payout.Status,
	}, nil
}
