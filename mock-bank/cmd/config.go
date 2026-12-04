package main

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	PayoutServiceURL  string
	MockBankAddr      string
	PostgresURL       string
	WebhookSecret     string
	HTTPClientTimeout time.Duration
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
}

func LoadConfig() Config {
	return Config{
		PayoutServiceURL:  getenv("PAYOUT_WEBHOOK_URL", "http://payout-service:8080/webhooks/bank"),
		MockBankAddr:      getenv("MOCK_BANK_ADDR", ":8081"),
		PostgresURL:       getenv("POSTGRES_URL", "postgres://admin:admin@postgres:5432/mockbank?sslmode=disable"),
		WebhookSecret:     getenv("BANK_WEBHOOK_SECRET", "dev-bank-webhook-secret"),
		HTTPClientTimeout: durationEnv("HTTP_CLIENT_TIMEOUT", 3*time.Second),
		ReadHeaderTimeout: durationEnv("HTTP_READ_HEADER_TIMEOUT", 5*time.Second),
		ReadTimeout:       durationEnv("HTTP_READ_TIMEOUT", 30*time.Second),
		WriteTimeout:      durationEnv("HTTP_WRITE_TIMEOUT", 30*time.Second),
	}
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
