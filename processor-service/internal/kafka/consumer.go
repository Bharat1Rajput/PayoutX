package kafka

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/Bharat1Rajput/payoutX/processor-service/internal/model"
	"github.com/Bharat1Rajput/payoutX/processor-service/internal/worker"
	kafkago "github.com/segmentio/kafka-go"
)

type Consumer struct {
	reader *kafkago.Reader
	worker *worker.PayoutWorker
}

func NewConsumer(
	broker string,
	topic string,
	groupID string,
	worker *worker.PayoutWorker,
) *Consumer {
	reader := kafkago.NewReader(kafkago.ReaderConfig{
		Brokers: []string{broker},
		Topic:   topic,
		GroupID: groupID,
	})
	return &Consumer{reader: reader, worker: worker}
}

func (c *Consumer) Start(ctx context.Context) {
	defer c.reader.Close()

	for {
		msg, err := c.reader.ReadMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error("error reading message", "error", err)
			continue
		}

		var event model.PayoutCreatedEvent
		if err := json.Unmarshal(msg.Value, &event); err != nil {
			slog.Error("error unmarshalling message", "error", err)
			continue
		}

		if err := c.worker.ExecutePayout(event); err != nil {
			slog.Error("error executing payout", "payout_id", event.PayoutID, "error", err)
			continue
		}
	}
}
