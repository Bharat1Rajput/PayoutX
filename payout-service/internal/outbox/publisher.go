package outbox

import (
	"context"
	"log/slog"

	"github.com/Bharat1Rajput/payoutX/payout-service/internal/kafka"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/repository"
)

type Publisher struct {
	repo     repository.OutboxRepository
	producer *kafka.Producer
}

func NewPublisher(
	repo repository.OutboxRepository,
	producer *kafka.Producer,
) *Publisher {
	return &Publisher{
		repo:     repo,
		producer: producer,
	}
}

func (p *Publisher) PublishPending(ctx context.Context) error {
	events, err := p.repo.GetPending(ctx)
	if err != nil {
		return err
	}

	for _, event := range events {
		key := []byte(event.AggregateID)
		if len(key) == 0 {
			key = []byte(event.ID)
		}

		err := p.producer.PublishTo(ctx, event.Topic, key, event.Payload)
		if err != nil {
			slog.Error("failed to publish outbox event",
				"event_id", event.ID,
				"topic", event.Topic,
				"aggregate_id", event.AggregateID,
				"error", err,
			)
			if requeue, ok := p.repo.(interface {
				RequeueClaimed(context.Context, string) error
			}); ok {
				_ = requeue.RequeueClaimed(ctx, event.ID)
			}
			continue
		}

		if err := p.repo.MarkSent(ctx, event.ID); err != nil {
			slog.Error("failed to mark outbox sent",
				"event_id", event.ID,
				"error", err,
			)
			continue
		}

		slog.Info("outbox event published",
			"event_id", event.ID,
			"topic", event.Topic,
			"aggregate_id", event.AggregateID,
			"payout_id", event.AggregateID,
		)
	}

	return nil
}
