package main

import (
	"context"
	"log"

	"github.com/gin-gonic/gin"

	"github.com/Bharat1Rajput/payoutX/payout-service/internal/bank"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/database"
	grpcClient "github.com/Bharat1Rajput/payoutX/payout-service/internal/grpc"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/handler"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/kafka"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/migration"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/outbox"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/reconciliation"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/repository"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/service"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/transaction"
)

func main() {

	db := database.NewPostgres(PostgresURL)

	if err := migration.Run(PostgresURL); err != nil {
		log.Fatal(err)
	}

	repo := repository.NewPostgresPayoutRepo(db)
	outboxRepo := repository.NewPostgresOutboxRepo(db)
	txManager := transaction.NewPostgresManager(db)
	payoutRepo := repository.NewPostgresPayoutRepo(db)

	outboxProducer := kafka.NewProducer(KafkaBroker, "payout.created")
	publisher := outbox.NewPublisher(outboxRepo, outboxProducer)

	ledgerClient := grpcClient.NewLedgerClient(LedgerAddr)

	payoutService := service.NewPayoutService(
		repo,
		ledgerClient,
		txManager,
		outboxRepo,
	)

	payoutHandler := handler.NewPayoutHandler(
		payoutService,
	)

	router := gin.Default()
	router.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "UP"})
	})

	router.POST(
		"/payouts",
		payoutHandler.CreatePayout,
	)
	router.PATCH(
		"/payouts/:id/status",
		payoutHandler.UpdatePayoutStatus,
	)

	router.POST(
		"/webhooks/bank",
		payoutHandler.HandleBankWebhook,
	)
	router.PATCH(
		"/payouts/:id/bank-reference",
		payoutHandler.UpdateBankReference,
	)

	bankClient := bank.NewClient(
		MockBankURL,
	)

	reconciliationService := reconciliation.NewService(
		payoutRepo,
		bankClient,
	)

	ctx := context.Background()

	go publisher.Start(ctx)
	go reconciliationService.Start(ctx)
	router.Run(PayoutServiceAddr)
}
