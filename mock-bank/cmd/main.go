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

	"github.com/Bharat1Rajput/payoutX/mock-bank/internal/faults"
	"github.com/Bharat1Rajput/payoutX/mock-bank/internal/handler"
	"github.com/Bharat1Rajput/payoutX/mock-bank/internal/service"
	"github.com/Bharat1Rajput/payoutX/mock-bank/internal/store"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg := LoadConfig()
	st, err := store.Open(context.Background(), cfg.PostgresURL)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()

	faultCfg := faults.New()
	payoutService := service.NewPayoutService(
		cfg.PayoutServiceURL,
		cfg.WebhookSecret,
		cfg.HTTPClientTimeout,
		st,
		faultCfg,
	)
	payoutHandler := handler.NewPayoutHandler(payoutService, faultCfg)

	router := gin.New()
	router.Use(gin.Recovery())
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "UP"})
	})
	router.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "UP"})
	})
	router.POST("/payouts", payoutHandler.CreatePayout)
	router.GET("/payouts", payoutHandler.GetPayout)
	router.GET("/payouts/:id", payoutHandler.GetPayout)
	router.POST("/admin/faults", payoutHandler.UpdateFaults)
	router.GET("/admin/faults", payoutHandler.GetFaults)

	server := &http.Server{
		Addr:              cfg.MockBankAddr,
		Handler:           router,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		slog.Info("mock-bank listening", "addr", cfg.MockBankAddr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
}
