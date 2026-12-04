package webhook

import (
	"context"
	"log/slog"
	"time"
)

type InboxProcessor interface {
	ProcessWebhookInbox(ctx context.Context) error
}

type InboxRunner struct {
	processor InboxProcessor
	interval  time.Duration
}

func NewInboxRunner(processor InboxProcessor, interval time.Duration) *InboxRunner {
	if interval <= 0 {
		interval = 1 * time.Second
	}
	return &InboxRunner{processor: processor, interval: interval}
}

func (r *InboxRunner) Start(ctx context.Context) {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := r.processor.ProcessWebhookInbox(ctx); err != nil {
				slog.Error("webhook inbox process error", "error", err)
			}
		}
	}
}
