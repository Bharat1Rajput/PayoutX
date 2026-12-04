package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"math/rand"
	"time"

	"github.com/Bharat1Rajput/payoutX/processor-service/internal/bank"
	"github.com/Bharat1Rajput/payoutX/processor-service/internal/model"
	"github.com/Bharat1Rajput/payoutX/processor-service/internal/port"
)

type PayoutWorker struct {
	bankClient bankClient
	publisher  port.EventPublisher
}

type bankClient interface {
	CreatePayout(ctx context.Context, req bank.CreatePayoutRequest) (*bank.CreatePayoutResponse, error)
}

func NewPayoutWorker(bankClient *bank.Client, publisher port.EventPublisher) *PayoutWorker {
	return &PayoutWorker{
		bankClient: bankClient,
		publisher:  publisher,
	}
}

type WorkItem struct {
	PayoutID      string
	BeneficiaryID string
	Amount        int64
	Attempt       int
	NotBefore     time.Time
}

func (w *PayoutWorker) ExecutePayout(ctx context.Context, item WorkItem) error {
	if item.Attempt <= 0 {
		item.Attempt = 1
	}

	slog.Info("starting payout processing",
		"payout_id", item.PayoutID,
		"attempt", item.Attempt,
	)

	if !item.NotBefore.IsZero() {
		if wait := time.Until(item.NotBefore); wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}

	// Single-writer: signal PROCESSING before bank call.
	if err := w.publishJSON(ctx, model.TopicPayoutProcessing, item.PayoutID, model.PayoutProcessingEvent{
		PayoutID: item.PayoutID,
		Amount:   item.Amount,
	}); err != nil {
		return fmt.Errorf("publish processing: %w", err)
	}

	resp, err := w.bankClient.CreatePayout(ctx, bank.CreatePayoutRequest{
		PayoutID: item.PayoutID,
		Amount:   item.Amount,
	})
	if err == nil {
		return w.publishJSON(ctx, model.TopicPayoutBankAccepted, item.PayoutID, model.PayoutBankAcceptedEvent{
			PayoutID:      item.PayoutID,
			Amount:        item.Amount,
			BankReference: resp.BankReference,
		})
	}

	switch {
	case bank.IsBusinessReject(err):
		slog.Info("bank business reject", "payout_id", item.PayoutID, "error", err)
		return w.publishJSON(ctx, model.TopicPayoutBankRejected, item.PayoutID, model.PayoutBankRejectedEvent{
			PayoutID: item.PayoutID,
			Amount:   item.Amount,
			Reason:   err.Error(),
		})

	case bank.IsRetryablePreExec(err):
		if item.Attempt >= model.MaxRetryAttempts {
			slog.Error("retryable exhausted; poison to dlq",
				"payout_id", item.PayoutID,
				"attempt", item.Attempt,
				"error", err,
			)
			return w.publishPoison(ctx, item, err.Error())
		}
		return w.publishRetry(ctx, item, err.Error())

	case bank.IsAmbiguous(err):
		// G6: never blind-retry, never FAILED.
		slog.Warn("bank ambiguous timeout/unknown", "payout_id", item.PayoutID, "error", err)
		return w.publishJSON(ctx, model.TopicPayoutBankUnknown, item.PayoutID, model.PayoutBankUnknownEvent{
			PayoutID: item.PayoutID,
			Amount:   item.Amount,
			Reason:   err.Error(),
		})

	default:
		slog.Warn("unclassified bank error treated as ambiguous", "payout_id", item.PayoutID, "error", err)
		return w.publishJSON(ctx, model.TopicPayoutBankUnknown, item.PayoutID, model.PayoutBankUnknownEvent{
			PayoutID: item.PayoutID,
			Amount:   item.Amount,
			Reason:   err.Error(),
		})
	}
}

func (w *PayoutWorker) publishRetry(ctx context.Context, item WorkItem, reason string) error {
	next := item.Attempt + 1
	backoff := retryBackoff(next)
	evt := model.PayoutRetryEvent{
		PayoutID:      item.PayoutID,
		BeneficiaryID: item.BeneficiaryID,
		Amount:        item.Amount,
		Attempt:       next,
		NotBefore:     time.Now().UTC().Add(backoff),
		Reason:        reason,
	}
	slog.Info("scheduling retry",
		"payout_id", item.PayoutID,
		"attempt", next,
		"not_before", evt.NotBefore,
		"backoff", backoff.String(),
	)
	return w.publishJSON(ctx, model.TopicPayoutRetry, item.PayoutID, evt)
}

func (w *PayoutWorker) publishPoison(ctx context.Context, item WorkItem, reason string) error {
	return w.publishJSON(ctx, model.TopicPayoutDLQ, item.PayoutID, model.PayoutFailedEvent{
		PayoutID: item.PayoutID,
		Amount:   item.Amount,
		Reason:   reason,
	})
}

func (w *PayoutWorker) publishJSON(ctx context.Context, topic, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return w.publisher.PublishTo(ctx, topic, []byte(key), b)
}

func retryBackoff(attempt int) time.Duration {
	// Exponential: 1s, 2s, 4s, ... capped at 60s, plus jitter up to 20%.
	exp := math.Pow(2, float64(attempt-1))
	base := time.Duration(exp) * time.Second
	if base > 60*time.Second {
		base = 60 * time.Second
	}
	jitter := time.Duration(rand.Int63n(int64(base)/5 + 1))
	return base + jitter
}
