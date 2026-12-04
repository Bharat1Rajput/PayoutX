package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand"
	"net/http"
	"time"

	"github.com/Bharat1Rajput/payoutX/mock-bank/internal/faults"
	"github.com/Bharat1Rajput/payoutX/mock-bank/internal/hmacutil"
	"github.com/Bharat1Rajput/payoutX/mock-bank/internal/model"
	"github.com/Bharat1Rajput/payoutX/mock-bank/internal/store"
	"github.com/google/uuid"
)

type PayoutService struct {
	webhookURL    string
	webhookSecret string
	httpClient    *http.Client
	store         *store.Store
	faults        *faults.Config
}

func NewPayoutService(
	webhookURL string,
	webhookSecret string,
	timeout time.Duration,
	st *store.Store,
	faultCfg *faults.Config,
) *PayoutService {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	return &PayoutService{
		webhookURL:    webhookURL,
		webhookSecret: webhookSecret,
		httpClient:    &http.Client{Timeout: timeout},
		store:         st,
		faults:        faultCfg,
	}
}

type CreateResult struct {
	Response   *model.CreatePayoutResponse
	StatusCode int
	Err        error
	Timeout    bool
}

func (s *PayoutService) CreatePayout(ctx context.Context, req model.CreatePayoutRequest, idempotencyKey string) CreateResult {
	key := idempotencyKey
	if key == "" {
		key = req.PayoutID
	}

	if existing, ok, err := s.store.GetByPayoutID(ctx, key); err != nil {
		return CreateResult{StatusCode: 500, Err: err}
	} else if ok {
		return CreateResult{
			StatusCode: http.StatusOK,
			Response: &model.CreatePayoutResponse{
				BankReference: existing.BankReference,
				Status:        "accepted",
			},
		}
	}

	cfg := s.faults.Snapshot()
	if roll(cfg.FailBeforeExecute) {
		return CreateResult{StatusCode: http.StatusServiceUnavailable, Err: fmt.Errorf("fail_before_execute")}
	}
	if roll(cfg.RejectInvalidAccount) {
		return CreateResult{StatusCode: http.StatusUnprocessableEntity, Err: fmt.Errorf("invalid account")}
	}

	inserted, err := s.store.RecordExecution(ctx, req.PayoutID)
	if err != nil {
		return CreateResult{StatusCode: 500, Err: err}
	}
	if !inserted {
		existing, ok, err := s.store.GetByPayoutID(ctx, req.PayoutID)
		if err != nil {
			return CreateResult{StatusCode: 500, Err: err}
		}
		if ok {
			return CreateResult{
				StatusCode: http.StatusOK,
				Response: &model.CreatePayoutResponse{
					BankReference: existing.BankReference,
					Status:        "accepted",
				},
			}
		}
	}

	ref := fmt.Sprintf("BANK-%s", uuid.NewString())
	if err := s.store.SavePayout(ctx, store.Payout{
		PayoutID:      req.PayoutID,
		Status:        "SUCCESS",
		BankReference: ref,
		Amount:        req.Amount,
	}); err != nil {
		return CreateResult{StatusCode: 500, Err: err}
	}

	if roll(cfg.TimeoutAfterExecute) {
		sleep := time.Duration(cfg.TimeoutSleepSeconds) * time.Second
		if sleep <= 0 {
			sleep = 5 * time.Second
		}
		time.Sleep(sleep)
		return CreateResult{Timeout: true, Err: fmt.Errorf("timeout_after_execute")}
	}

	go s.dispatchWebhooks(req.PayoutID, cfg)

	return CreateResult{
		StatusCode: http.StatusOK,
		Response: &model.CreatePayoutResponse{
			BankReference: ref,
			Status:        "accepted",
		},
	}
}

func (s *PayoutService) GetPayout(ctx context.Context, idOrRef string) (*model.GetPayoutResponse, error) {
	p, err := store.Lookup(ctx, s.store, idOrRef)
	if err != nil {
		return nil, err
	}
	return &model.GetPayoutResponse{
		PayoutID:      p.PayoutID,
		Status:        p.Status,
		BankReference: p.BankReference,
		Amount:        p.Amount,
	}, nil
}

func (s *PayoutService) dispatchWebhooks(payoutID string, cfg faults.Config) {
	if roll(cfg.DropWebhook) {
		slog.Info("dropping webhook", "payout_id", payoutID)
		return
	}

	send := func(status string, delay time.Duration) {
		time.Sleep(delay)
		s.sendWebhook(payoutID, status)
	}

	if cfg.OutOfOrderWebhook {
		go send("SUCCESS", 100*time.Millisecond)
		go send("PROCESSING", 300*time.Millisecond)
		return
	}

	send("SUCCESS", 2*time.Second)

	if roll(cfg.DuplicateWebhook) {
		send("SUCCESS", 500*time.Millisecond)
	}
	if cfg.ReverseAfterSuccess {
		_ = s.store.SavePayout(context.Background(), store.Payout{
			PayoutID:      payoutID,
			Status:        "REVERSED",
			BankReference: payoutID,
		})
		send("REVERSED", 1*time.Second)
	}
}

func (s *PayoutService) sendWebhook(payoutID, status string) {
	eventID := uuid.NewString()
	bodyStruct := model.BankWebhookRequest{
		EventID:  eventID,
		PayoutID: payoutID,
		Status:   status,
	}
	body, err := json.Marshal(bodyStruct)
	if err != nil {
		slog.Error("webhook marshal error", "error", err)
		return
	}

	ts := time.Now().Unix()
	sig := hmacutil.Sign(s.webhookSecret, ts, body)

	ctx, cancel := context.WithTimeout(context.Background(), s.httpClient.Timeout)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.webhookURL, bytes.NewBuffer(body))
	if err != nil {
		slog.Error("webhook request build error", "error", err)
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Bank-Timestamp", fmt.Sprintf("%d", ts))
	httpReq.Header.Set("X-Bank-Signature", sig)
	httpReq.Header.Set("X-Bank-Event-Id", eventID)

	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		slog.Error("webhook send error", "error", err)
		return
	}
	defer resp.Body.Close()
	slog.Info("webhook sent", "payout_id", payoutID, "status", status, "event_id", eventID, "status_code", resp.StatusCode)
}

func roll(p float64) bool {
	if p <= 0 {
		return false
	}
	if p >= 1 {
		return true
	}
	return rand.Float64() < p
}
