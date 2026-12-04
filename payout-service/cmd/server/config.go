package main

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	PostgresURL       string
	KafkaBroker       string
	LedgerAddr        string
	MockBankURL       string
	PayoutServiceAddr string
	BankWebhookSecret string
	HTTPClientTimeout time.Duration
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
}

func LoadConfig() (Config, error) {
	cfg := Config{
		PostgresURL:       getenv("POSTGRES_URL", "postgres://admin:admin@postgres:5432/payoutx?sslmode=disable"),
		KafkaBroker:       getenv("KAFKA_BROKER", "kafka:9092"),
		LedgerAddr:        getenv("LEDGER_ADDR", "ledger-service:50051"),
		MockBankURL:       getenv("MOCK_BANK_URL", "http://mock-bank:8081"),
		PayoutServiceAddr: getenv("PAYOUT_SERVICE_ADDR", ":8080"),
		BankWebhookSecret: getenv("BANK_WEBHOOK_SECRET", "dev-bank-webhook-secret"),
		HTTPClientTimeout: durationEnv("HTTP_CLIENT_TIMEOUT", 3*time.Second),
		ReadHeaderTimeout: durationEnv("HTTP_READ_HEADER_TIMEOUT", 5*time.Second),
		ReadTimeout:       durationEnv("HTTP_READ_TIMEOUT", 15*time.Second),
		WriteTimeout:      durationEnv("HTTP_WRITE_TIMEOUT", 15*time.Second),
	}

	if cfg.PostgresURL == "" {
		return Config{}, fmt.Errorf("POSTGRES_URL is required")
	}
	if cfg.KafkaBroker == "" {
		return Config{}, fmt.Errorf("KAFKA_BROKER is required")
	}
	if cfg.LedgerAddr == "" {
		return Config{}, fmt.Errorf("LEDGER_ADDR is required")
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func durationEnv(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	if secs, err := strconv.Atoi(v); err == nil {
		return time.Duration(secs) * time.Second
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}
