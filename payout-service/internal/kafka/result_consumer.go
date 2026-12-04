package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/Bharat1Rajput/payoutX/payout-service/internal/model"
	kafkago "github.com/segmentio/kafka-go"
)

type ResultApplier interface {
	ApplyProcessing(ctx context.Context, payoutID string) error
	ApplyBankAccepted(ctx context.Context, payoutID, bankReference string) error
	ApplyBankRejected(ctx context.Context, payoutID, reason string) error
	ApplyBankUnknown(ctx context.Context, payoutID, reason string) error
}

type ResultConsumer struct {
	readers []*kafkago.Reader
	applier ResultApplier
}

func NewResultConsumer(broker string, groupID string, applier ResultApplier) *ResultConsumer {
	topics := []string{
		model.TopicPayoutProcessing,
		model.TopicPayoutBankAccepted,
		model.TopicPayoutBankRejected,
		model.TopicPayoutBankUnknown,
	}
	readers := make([]*kafkago.Reader, 0, len(topics))
	for _, topic := range topics {
		readers = append(readers, kafkago.NewReader(kafkago.ReaderConfig{
			Brokers:        []string{broker},
			Topic:          topic,
			GroupID:        groupID,
			MinBytes:       1,
			MaxBytes:       10e6,
			CommitInterval: 0,
			StartOffset:    kafkago.FirstOffset,
		}))
	}
	return &ResultConsumer{readers: readers, applier: applier}
}

func (c *ResultConsumer) Start(ctx context.Context) {
	for _, r := range c.readers {
		go c.loop(ctx, r)
	}
	<-ctx.Done()
	for _, r := range c.readers {
		_ = r.Close()
	}
}

func (c *ResultConsumer) loop(ctx context.Context, reader *kafkago.Reader) {
	for {
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error("result consumer fetch error", "topic", reader.Config().Topic, "error", err)
			continue
		}

		if err := c.apply(ctx, msg); err != nil {
			slog.Error("result apply failed",
				"topic", msg.Topic,
				"error", err,
			)
			continue // do not commit — retry
		}
		if err := reader.CommitMessages(ctx, msg); err != nil {
			slog.Error("result commit failed", "topic", msg.Topic, "error", err)
		}
	}
}

func (c *ResultConsumer) apply(ctx context.Context, msg kafkago.Message) error {
	switch msg.Topic {
	case model.TopicPayoutProcessing:
		var evt PayoutProcessingEvent
		if err := json.Unmarshal(msg.Value, &evt); err != nil {
			return fmt.Errorf("decode processing: %w", err)
		}
		return c.applier.ApplyProcessing(ctx, evt.PayoutID)

	case model.TopicPayoutBankAccepted:
		var evt PayoutBankAcceptedEvent
		if err := json.Unmarshal(msg.Value, &evt); err != nil {
			return fmt.Errorf("decode accepted: %w", err)
		}
		return c.applier.ApplyBankAccepted(ctx, evt.PayoutID, evt.BankReference)

	case model.TopicPayoutBankRejected:
		var evt PayoutBankRejectedEvent
		if err := json.Unmarshal(msg.Value, &evt); err != nil {
			return fmt.Errorf("decode rejected: %w", err)
		}
		return c.applier.ApplyBankRejected(ctx, evt.PayoutID, evt.Reason)

	case model.TopicPayoutBankUnknown:
		var evt PayoutBankUnknownEvent
		if err := json.Unmarshal(msg.Value, &evt); err != nil {
			return fmt.Errorf("decode unknown: %w", err)
		}
		return c.applier.ApplyBankUnknown(ctx, evt.PayoutID, evt.Reason)

	default:
		return fmt.Errorf("unexpected topic %s", msg.Topic)
	}
}
