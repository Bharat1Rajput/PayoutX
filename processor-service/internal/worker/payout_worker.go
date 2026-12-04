package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/Bharat1Rajput/payoutX/processor-service/internal/bank"
	"github.com/Bharat1Rajput/payoutX/processor-service/internal/model"
	"github.com/Bharat1Rajput/payoutX/processor-service/internal/payout"
	"github.com/Bharat1Rajput/payoutX/processor-service/internal/port"
)

type PayoutWorker struct {
	bankClient   *bank.Client
	payoutClient *payout.Client
	dlqProducer  port.DLQPublisher
}

func NewPayoutWorker(
	bankClient *bank.Client,
	payoutClient *payout.Client,
	dlqProducer port.DLQPublisher,
) *PayoutWorker {
	return &PayoutWorker{
		bankClient:   bankClient,
		payoutClient: payoutClient,
		dlqProducer:  dlqProducer,
	}
}

func (w *PayoutWorker) ExecutePayout(event model.PayoutCreatedEvent) error {
	ctx := context.Background()

	slog.Info("starting payout processing", "payout_id", event.PayoutID)

	if err := w.payoutClient.UpdateStatus(ctx, event.PayoutID, model.PayoutProcessing); err != nil {
		return err
	}

	var (
		resp    *bank.CreatePayoutResponse
		lastErr error
	)
	const maxRetries = 3
	sawTimeout := false

	for attempt := 1; attempt <= maxRetries; attempt++ {
		slog.Info("calling bank",
			"payout_id", event.PayoutID,
			"attempt", attempt,
			"max_retries", maxRetries,
		)

		resp, lastErr = w.bankClient.CreatePayout(ctx, bank.CreatePayoutRequest{
			PayoutID: event.PayoutID,
			Amount:   event.Amount,
		})
		if lastErr == nil {
			break
		}
		if bank.IsTimeout(lastErr) {
			sawTimeout = true
		}

		slog.Warn("bank call failed",
			"payout_id", event.PayoutID,
			"attempt", attempt,
			"error", lastErr,
		)
		if attempt < maxRetries {
			time.Sleep(2 * time.Second)
		}
	}

	if lastErr != nil {
		// G6: ambiguous timeout is never FAILED.
		if sawTimeout || bank.IsTimeout(lastErr) {
			if err := w.payoutClient.UpdateStatus(ctx, event.PayoutID, model.PayoutPendingConfirmation); err != nil {
				return fmt.Errorf("failed to mark pending confirmation after timeout: %w", err)
			}
			slog.Warn("bank timeout classified as pending confirmation", "payout_id", event.PayoutID)
			return nil
		}

		if err := w.payoutClient.UpdateStatus(ctx, event.PayoutID, model.PayoutFailed); err != nil {
			slog.Error("failed to mark payout as failed", "payout_id", event.PayoutID, "error", err)
		}

		failedEvent := model.PayoutFailedEvent{
			PayoutID: event.PayoutID,
			Amount:   event.Amount,
			Reason:   lastErr.Error(),
		}
		eventBytes, err := json.Marshal(failedEvent)
		if err != nil {
			return err
		}
		if err := w.dlqProducer.Publish(ctx, []byte(event.PayoutID), eventBytes); err != nil {
			slog.Error("failed to publish dlq event", "payout_id", event.PayoutID, "error", err)
		}
		return fmt.Errorf("bank call failed after %d attempts: %w", maxRetries, lastErr)
	}

	if err := w.payoutClient.UpdateBankReference(ctx, event.PayoutID, resp.BankReference); err != nil {
		return fmt.Errorf("failed to update bank reference: %w", err)
	}

	if err := w.payoutClient.UpdateStatus(ctx, event.PayoutID, model.PayoutPendingConfirmation); err != nil {
		return fmt.Errorf("failed to mark pending confirmation: %w", err)
	}

	slog.Info("payout pending confirmation",
		"payout_id", event.PayoutID,
		"bank_reference", resp.BankReference,
	)
	return nil
}
