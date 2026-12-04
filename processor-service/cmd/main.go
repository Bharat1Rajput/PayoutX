package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/Bharat1Rajput/payoutX/processor-service/internal/bank"
	"github.com/Bharat1Rajput/payoutX/processor-service/internal/kafka"
	"github.com/Bharat1Rajput/payoutX/processor-service/internal/payout"
	"github.com/Bharat1Rajput/payoutX/processor-service/internal/worker"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg, err := LoadConfig()
	if err != nil {
		log.Fatal(err)
	}

	bankClient := bank.NewClient(cfg.MockBankURL, cfg.HTTPClientTimeout)
	payoutClient := payout.NewClient(cfg.PayoutServiceURL, cfg.HTTPClientTimeout)
	dlqProducer := kafka.NewProducer(cfg.KafkaBroker, "payout-dlq")

	payoutWorker := worker.NewPayoutWorker(bankClient, payoutClient, dlqProducer)
	consumer := kafka.NewConsumer(
		cfg.KafkaBroker,
		"payout.requested",
		"processor-group",
		payoutWorker,
	)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	slog.Info("processor-service starting")
	consumer.Start(ctx)
	slog.Info("processor-service stopped")
}
