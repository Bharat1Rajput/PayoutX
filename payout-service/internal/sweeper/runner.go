package sweeper

import (
	"context"
	"log/slog"
	"time"

	"github.com/Bharat1Rajput/payoutX/payout-service/internal/service"
)

type Runner struct {
	payouts   *service.PayoutService
	olderThan time.Duration
	interval  time.Duration
}

func New(payouts *service.PayoutService) *Runner {
	return &Runner{
		payouts:   payouts,
		olderThan: 10 * time.Second,
		interval:  5 * time.Second,
	}
}

func (r *Runner) Start(ctx context.Context) {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			slog.Info("initiated sweeper stopped")
			return
		case <-ticker.C:
			n, err := r.payouts.SweepStaleInitiated(ctx, r.olderThan)
			if err != nil {
				slog.Error("sweeper error", "error", err)
				continue
			}
			if n > 0 {
				slog.Info("sweeper recovered initiated payouts", "count", n)
			}
		}
	}
}
