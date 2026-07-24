package main

const (
	PostgresURL       = "postgres://admin:admin@postgres:5432/payoutx?sslmode=disable"
	KafkaBroker       = "kafka:9092"
	LedgerAddr        = "ledger-service:50051"
	MockBankURL       = "http://mock-bank:8081"
	PayoutServiceAddr = ":8080"
)
