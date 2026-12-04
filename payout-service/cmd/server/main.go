package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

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
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/sweeper"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/transaction"
	"github.com/Bharat1Rajput/payoutX/payout-service/internal/webhook"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg, err := LoadConfig()
	if err != nil {
		log.Fatal(err)
	}

	db := database.NewPostgres(cfg.PostgresURL)

	migrationsPath := os.Getenv("MIGRATIONS_PATH")
	if migrationsPath == "" {
		migrationsPath = "file:///app/migrations"
	}
	if err := migration.Run(cfg.PostgresURL, migrationsPath); err != nil {
		log.Fatal(err)
	}

	repo := repository.NewPostgresPayoutRepo(db)
	outboxRepo := repository.NewPostgresOutboxRepo(db)
	webhookInbox := repository.NewWebhookInboxRepo(db)
	txManager := transaction.NewPostgresManager(db)

	outboxProducer := kafka.NewMultiTopicProducer(cfg.KafkaBroker)
	publisher := outbox.NewPublisher(outboxRepo, outboxProducer)

	ledgerClient := grpcClient.NewLedgerClient(cfg.LedgerAddr)

	payoutService := service.NewPayoutService(
		repo,
		ledgerClient,
		txManager,
		outboxRepo,
	)
	payoutService.SetWebhookInbox(webhookInbox)
	payoutHandler := handler.NewPayoutHandler(payoutService, cfg.BankWebhookSecret)

	bankClient := bank.NewClient(cfg.MockBankURL, cfg.HTTPClientTimeout)
	reconciliationService := reconciliation.NewService(payoutService, bankClient)
	initiatedSweeper := sweeper.New(payoutService)
	inboxRunner := webhook.NewInboxRunner(payoutService, time.Second)
	resultConsumer := kafka.NewResultConsumer(cfg.KafkaBroker, "payout-result-group", payoutService)

	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(requestIDMiddleware())

	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "UP"})
	})
	router.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "UP"})
	})
	router.GET("/readyz", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "NOT_READY", "postgres": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "READY"})
	})

	router.POST("/payouts", payoutHandler.CreatePayout)
	router.GET("/payouts/:id", payoutHandler.GetPayout)
	router.POST("/webhooks/bank", payoutHandler.HandleBankWebhook)
	// Public PATCH status / bank-reference removed (B5 single-writer).

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go publisher.Start(ctx)
	go reconciliationService.Start(ctx)
	go initiatedSweeper.Start(ctx)
	go inboxRunner.Start(ctx)
	go resultConsumer.Start(ctx)

	server := &http.Server{
		Addr:              cfg.PayoutServiceAddr,
		Handler:           router,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
	}

	go func() {
		slog.Info("payout-service listening", "addr", cfg.PayoutServiceAddr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down payout-service")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
	db.Close()
}

func requestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader("X-Request-ID")
		if id == "" {
			id = time.Now().UTC().Format("20060102150405.000000000")
		}
		c.Set("request_id", id)
		c.Writer.Header().Set("X-Request-ID", id)
		c.Next()
	}
}
