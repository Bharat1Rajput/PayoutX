package main

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	KafkaBroker       string
	MockBankURL       string
	PayoutServiceURL  string
	HTTPClientTimeout time.Duration
}

func LoadConfig() (Config, error) {
	cfg := Config{
		KafkaBroker:       getenv("KAFKA_BROKER", "kafka:9092"),
		MockBankURL:       getenv("MOCK_BANK_URL", "http://mock-bank:8081"),
		PayoutServiceURL:  getenv("PAYOUT_SERVICE_URL", "http://payout-service:8080"),
		HTTPClientTimeout: durationEnv("HTTP_CLIENT_TIMEOUT", 3*time.Second),
	}
	if cfg.KafkaBroker == "" {
		return Config{}, fmt.Errorf("KAFKA_BROKER is required")
	}
	if cfg.PayoutServiceURL == "" {
		return Config{}, fmt.Errorf("PAYOUT_SERVICE_URL is required")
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
