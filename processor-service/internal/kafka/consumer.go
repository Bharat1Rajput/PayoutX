package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"

	"github.com/Bharat1Rajput/payoutX/processor-service/internal/model"
	"github.com/Bharat1Rajput/payoutX/processor-service/internal/store"
	"github.com/Bharat1Rajput/payoutX/processor-service/internal/worker"
	kafkago "github.com/segmentio/kafka-go"
)

const consumerName = "processor"

type job struct {
	reader *kafkago.Reader
	msg    kafkago.Message
	item   worker.WorkItem
}

type Consumer struct {
	readers   []*kafkago.Reader
	worker    *worker.PayoutWorker
	processed *store.ProcessedStore
	poolSize  int
	publisher *Producer
}

func NewConsumer(
	broker string,
	groupID string,
	w *worker.PayoutWorker,
	processed *store.ProcessedStore,
	publisher *Producer,
	poolSize int,
) *Consumer {
	if poolSize <= 0 {
		poolSize = 8
	}
	topics := []string{model.TopicPayoutRequested, model.TopicPayoutRetry}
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
	return &Consumer{
		readers:   readers,
		worker:    w,
		processed: processed,
		poolSize:  poolSize,
		publisher: publisher,
	}
}

func (c *Consumer) Start(ctx context.Context) {
	jobs := make(chan job, c.poolSize*2)
	var wg sync.WaitGroup

	for i := 0; i < c.poolSize; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				c.handle(ctx, j)
			}
		}()
	}

	var fetchWG sync.WaitGroup
	for _, reader := range c.readers {
		r := reader
		fetchWG.Add(1)
		go func() {
			defer fetchWG.Done()
			c.fetchLoop(ctx, r, jobs)
		}()
	}

	fetchWG.Wait()
	close(jobs)
	wg.Wait()

	for _, r := range c.readers {
		_ = r.Close()
	}
}

func (c *Consumer) fetchLoop(ctx context.Context, reader *kafkago.Reader, jobs chan<- job) {
	for {
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error("error fetching message", "topic", reader.Config().Topic, "error", err)
			continue
		}

		item, poison, err := decodeWorkItem(msg)
		if err != nil {
			slog.Error("poison message", "topic", msg.Topic, "error", err)
			if poison {
				_ = c.publisher.PublishTo(ctx, model.TopicPayoutDLQ, msg.Key, msg.Value)
			}
			if commitErr := reader.CommitMessages(ctx, msg); commitErr != nil {
				slog.Error("commit poison failed", "error", commitErr)
			}
			continue
		}

		select {
		case <-ctx.Done():
			return
		case jobs <- job{reader: reader, msg: msg, item: item}:
		}
	}
}

func (c *Consumer) handle(ctx context.Context, j job) {
	eventID := messageEventID(j.msg)

	inserted, err := c.processed.TryMark(ctx, consumerName, eventID)
	if err != nil {
		slog.Error("processed_events mark failed", "event_id", eventID, "error", err)
		return // do not commit
	}
	if !inserted {
		slog.Info("duplicate event skipped", "event_id", eventID, "payout_id", j.item.PayoutID)
		c.commit(ctx, j.reader, j.msg)
		return
	}

	if err := c.worker.ExecutePayout(ctx, j.item); err != nil {
		slog.Error("execute payout failed",
			"payout_id", j.item.PayoutID,
			"error", err,
		)
		// Leave uncommitted for redelivery. Bank Idempotency-Key + processed_events
		// on eventual success keep side effects safe. Delete the optimistic mark so
		// redelivery can re-enter ExecutePayout.
		_ = c.processed.Delete(ctx, consumerName, eventID)
		return
	}
	c.commit(ctx, j.reader, j.msg)
}

func (c *Consumer) commit(ctx context.Context, reader *kafkago.Reader, msg kafkago.Message) {
	if err := reader.CommitMessages(ctx, msg); err != nil {
		slog.Error("commit failed", "topic", msg.Topic, "error", err)
	}
}

func messageEventID(msg kafkago.Message) string {
	return fmt.Sprintf("%s-%d-%d", msg.Topic, msg.Partition, msg.Offset)
}

func decodeWorkItem(msg kafkago.Message) (worker.WorkItem, bool, error) {
	switch msg.Topic {
	case model.TopicPayoutRetry:
		var evt model.PayoutRetryEvent
		if err := json.Unmarshal(msg.Value, &evt); err != nil {
			return worker.WorkItem{}, true, err
		}
		if evt.PayoutID == "" {
			return worker.WorkItem{}, true, fmt.Errorf("missing payout_id")
		}
		return worker.WorkItem{
			PayoutID:      evt.PayoutID,
			BeneficiaryID: evt.BeneficiaryID,
			Amount:        evt.Amount,
			Attempt:       evt.Attempt,
			NotBefore:     evt.NotBefore,
		}, false, nil
	default:
		var evt model.PayoutCreatedEvent
		if err := json.Unmarshal(msg.Value, &evt); err != nil {
			return worker.WorkItem{}, true, err
		}
		if evt.PayoutID == "" {
			return worker.WorkItem{}, true, fmt.Errorf("missing payout_id")
		}
		return worker.WorkItem{
			PayoutID:      evt.PayoutID,
			BeneficiaryID: evt.BeneficiaryID,
			Amount:        evt.Amount,
			Attempt:       1,
		}, false, nil
	}
}
