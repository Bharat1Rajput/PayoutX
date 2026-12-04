#!/usr/bin/env bash
set -euo pipefail

COMPOSE="${COMPOSE:-docker compose}"
PAYOUT_URL="${PAYOUT_URL:-http://localhost:8080}"
MOCK_BANK_URL="${MOCK_BANK_URL:-http://localhost:8081}"
BURST_COUNT="${BURST_COUNT:-5000}"
AUDITOR_DRAIN_WINDOW="${AUDITOR_DRAIN_WINDOW:-3m}"

echo "==> bring up stack"
$COMPOSE up -d --build

echo "==> wait for health"
for i in $(seq 1 40); do
  if curl -sf "$PAYOUT_URL/healthz" >/dev/null && curl -sf "$MOCK_BANK_URL/healthz" >/dev/null; then
    break
  fi
  sleep 3
done
curl -sf "$PAYOUT_URL/healthz" >/dev/null
curl -sf "$MOCK_BANK_URL/healthz" >/dev/null

echo "==> fund merchant"
go run ./scripts/fund_merchant.go

echo "==> enable faults"
curl -sf -X POST "$MOCK_BANK_URL/admin/faults" \
  -H "Content-Type: application/json" \
  -d '{"timeout_after_execute":0.3,"duplicate_webhook":0.2,"drop_webhook":0.2,"timeout_sleep_seconds":2}'

echo "==> burst + chaos"
BURST_COUNT="$BURST_COUNT" PAYOUT_URL="$PAYOUT_URL" go run ./scripts/burst_payouts.go &
BURST_PID=$!
sleep 5
$COMPOSE kill processor-service || true
sleep 2
$COMPOSE start processor-service
sleep 8
$COMPOSE kill processor-service || true
sleep 2
$COMPOSE start processor-service
wait "$BURST_PID" || true

echo "==> wait drain"
for i in $(seq 1 40); do
  pending=$($COMPOSE exec -T postgres psql -U admin -d payoutx -tAc "SELECT COUNT(*) FROM outbox_events WHERE status <> 'SENT'")
  stuck=$($COMPOSE exec -T postgres psql -U admin -d payoutx -tAc "SELECT COUNT(*) FROM payouts WHERE status IN ('INITIATED','QUEUED','PROCESSING','PENDING_CONFIRMATION') AND updated_at < now() - interval '90 seconds'")
  echo "pending_outbox=$pending stuck=$stuck"
  if [ "${pending// /}" = "0" ] && [ "${stuck// /}" = "0" ]; then
    break
  fi
  sleep 10
done

echo "==> auditor"
AUDITOR_DRAIN_WINDOW="$AUDITOR_DRAIN_WINDOW" go run ./cmd/auditor
echo "PROVE PASS"
