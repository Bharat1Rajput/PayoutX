package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Bharat1Rajput/payoutX/processor-service/internal/bank"
	"github.com/Bharat1Rajput/payoutX/processor-service/internal/kafka"
	"github.com/Bharat1Rajput/payoutX/processor-service/internal/store"
	"github.com/Bharat1Rajput/payoutX/processor-service/internal/worker"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg, err := LoadConfig()
	if err != nil {
		log.Fatal(err)
	}

	db, err := pgxpool.New(context.Background(), cfg.PostgresURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	bankClient := bank.NewClient(cfg.MockBankURL, cfg.HTTPClientTimeout)
	publisher := kafka.NewMultiTopicProducer(cfg.KafkaBroker)
	defer publisher.Close()

	payoutWorker := worker.NewPayoutWorker(bankClient, publisher)
	processed := store.NewProcessedStore(db)
	consumer := kafka.NewConsumer(
		cfg.KafkaBroker,
		"processor-group",
		payoutWorker,
		processed,
		publisher,
		cfg.WorkerPoolSize,
	)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	slog.Info("processor-service starting", "workers", cfg.WorkerPoolSize)
	consumer.Start(ctx)
	slog.Info("processor-service stopped")
}
