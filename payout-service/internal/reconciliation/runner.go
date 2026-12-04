package reconciliation

import (
	"context"
	"log/slog"
	"time"
)

func (s *Service) Start(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			slog.Info("reconciliation stopped")
			return
		case <-ticker.C:
			slog.Info("starting reconciliation")
			if err := s.Reconcile(ctx); err != nil {
				slog.Error("reconciliation error", "error", err)
			}
		}
	}
}
