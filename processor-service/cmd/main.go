package main

import (
	"context"

	"github.com/Bharat1Rajput/payoutX/processor-service/internal/bank"
	"github.com/Bharat1Rajput/payoutX/processor-service/internal/kafka"
	"github.com/Bharat1Rajput/payoutX/processor-service/internal/payout"
	"github.com/Bharat1Rajput/payoutX/processor-service/internal/worker"
)

func main() {

	bankClient := bank.NewClient(
		MockBankURL,
	)

	payoutClient := payout.NewClient(
		PayoutServiceURL,
	)

	dlqProducer := kafka.NewProducer(
		KafkaBroker,
		"payout-dlq",
	)

	payoutWorker := worker.NewPayoutWorker(
		bankClient,
		payoutClient,
		dlqProducer,
	)

	consumer := kafka.NewConsumer(
		KafkaBroker,
		"payout.created",
		"processor-group",
		payoutWorker,
	)

	consumer.Start(context.Background())
}
