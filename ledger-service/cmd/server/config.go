package main

import (
	"fmt"
	"os"
)

type Config struct {
	PostgresURL       string
	LedgerServiceAddr string
}

func LoadConfig() (Config, error) {
	cfg := Config{
		PostgresURL:       getenv("POSTGRES_URL", "postgres://admin:admin@postgres:5432/payoutx_ledger?sslmode=disable"),
		LedgerServiceAddr: getenv("LEDGER_SERVICE_ADDR", ":50051"),
	}
	if cfg.PostgresURL == "" {
		return Config{}, fmt.Errorf("POSTGRES_URL is required")
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
