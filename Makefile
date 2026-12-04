.PHONY: prove up down fund burst auditor test

COMPOSE ?= docker compose
PAYOUT_URL ?= http://localhost:8080
MOCK_BANK_URL ?= http://localhost:8081
BURST_COUNT ?= 5000
AUDITOR_DRAIN_WINDOW ?= 3m

up:
	$(COMPOSE) up -d --build

down:
	$(COMPOSE) down -v

fund:
	go run ./scripts/fund_merchant.go

burst:
	BURST_COUNT=$(BURST_COUNT) PAYOUT_URL=$(PAYOUT_URL) go run ./scripts/burst_payouts.go

auditor:
	AUDITOR_DRAIN_WINDOW=$(AUDITOR_DRAIN_WINDOW) go run ./cmd/auditor

prove:
	@if command -v bash >/dev/null 2>&1; then \
		BURST_COUNT=$(BURST_COUNT) AUDITOR_DRAIN_WINDOW=$(AUDITOR_DRAIN_WINDOW) \
		PAYOUT_URL=$(PAYOUT_URL) MOCK_BANK_URL=$(MOCK_BANK_URL) COMPOSE="$(COMPOSE)" \
		bash scripts/prove.sh; \
	else \
		echo "bash not found; on Windows run: powershell -File scripts/prove.ps1"; \
		exit 1; \
	fi

test:
	go test -count=1 ./payout-service/internal/... ./processor-service/internal/... ./ledger-service/internal/... ./mock-bank/internal/...
