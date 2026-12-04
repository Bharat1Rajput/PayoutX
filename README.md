# PayoutX

PayoutX is a Go-based payout workflow that models a payout from API request to bank processing and final status confirmation.

The system uses PostgreSQL for durable records, Kafka for asynchronous processing, gRPC for ledger entries, and Docker Compose to run all services together.

## How it works

1. `payout-service` receives a payout request and runs the Create-Payout saga (Reserve → QUEUED + outbox).
2. The outbox relay batch-claims rows with `FOR UPDATE SKIP LOCKED` and publishes to Kafka keyed by `payout_id`.
3. `processor-service` consumes with manual `FetchMessage` → side effect → `CommitMessages`, dedupes via `processed_events`, and publishes bank result events.
4. `payout-service` is the **single writer** of payout status: it consumes `payout.processing` / `payout.bank_*` and applies CAS `Transition()` + ledger Settle/Release.
5. `mock-bank` webhooks land in `webhook_inbox` (HMAC verified); async processing settles or reverses.
6. Reconciliation enquires `GET /payouts?payout_id=` for stuck `PROCESSING` / `PENDING_CONFIRMATION` (G6).

```mermaid
flowchart LR
  create[CreatePayout] --> outbox[outbox_events]
  outbox -->|"SKIP LOCKED key=payout_id"| kafkaReq[payout.requested]
  kafkaReq --> proc[processor]
  proc -->|"503"| retry[payout.retry]
  proc -->|"poison"| dlq[payout-dlq]
  proc -->|"accepted/rejected/unknown"| results[bank result topics]
  results --> payoutSvc[payout-service consumer]
  payoutSvc --> fsm["Transition + ledger"]
  bank[mock-bank] -->|HMAC webhook| inbox[webhook_inbox]
  inbox --> fsm
  recon[recon/stuck] --> enquiry["GET ?payout_id="]
  enquiry --> fsm
```

## Audit Before / After

| Audit ID | Failure mode (before) | Mechanism (after) |
| --- | --- | --- |
| B10/B11 | Unlocked outbox poll; wrong Kafka key/topic | `SKIP LOCKED` claim; publish `event.Topic` with `aggregate_id` key; 12 partitions |
| B1/B2/B9/B12 | Auto-commit + `Sleep` retries; DLQ misuse | Manual commit; worker pool; `payout.retry` backoff; poison-only DLQ; `processed_events` |
| B5 | Public `PATCH` status/bank-reference | Routes deleted; Kafka result events → `Transition()` |
| A7/A8 (G6) | Timeout retried / marked `FAILED` | Ambiguous → `PENDING_CONFIRMATION` only; never blind-retry |
| B6/B7 | Sync webhook; no inbox | HMAC + `webhook_inbox` ON CONFLICT; 200 then async |
| B3/B4 | NULL `bank_reference` / lookup by ref only | Nullable scan; enquire by `payout_id` |
| Phase 5 | No chaos proof | `make prove` + `cmd/auditor` I1–I8 |

## Honest positioning

| PayoutX **is** | PayoutX **is not** |
| --- | --- |
| A teaching/demo system for money-correct async payouts | A production bank rails integration |
| At-least-once Kafka with explicit dedupe + CAS transitions | Exactly-once end-to-end messaging |
| Integer minor-units ledger with balanced journals | A full double-entry GL / multi-currency product |
| Fault-injectable mock bank + invariant auditor | Observability/platform stack (no OTel/K8s in sprint) |

## Services

| Service | Purpose | Port |
| --- | --- | --- |
| payout-service | HTTP API, outbox, webhooks, recon, result consumers | 8080 |
| processor-service | Kafka consumer, bank calls, retry/DLQ | — |
| ledger-service | gRPC ledger | 50051 |
| mock-bank | Bank simulator + faults | 8081 |
| PostgreSQL | payoutx / payoutx_ledger / mockbank | 5432 |
| Kafka | Async topics (12 partitions) | 9092 |

## Run locally

Prerequisite: Docker Desktop must be running.

```bash
docker compose up --build
```

Health:

```bash
curl.exe http://localhost:8080/healthz
curl.exe http://localhost:8081/healthz
```

Create a payout (demo merchant seeded in migrations):

```bash
curl.exe -X POST http://localhost:8080/payouts -H "Content-Type: application/json" -H "X-Merchant-ID: 11111111-1111-1111-1111-111111111111" -d "{\"beneficiary_id\":\"beneficiary-001\",\"idempotency_key\":\"demo-payout-001\",\"amount\":1000,\"currency\":\"INR\",\"mode\":\"IMPS\"}"
```

## Chaos proof (`make prove`)

Boots compose, enables faults (`timeout_after_execute=30%`, `duplicate_webhook=20%`, `drop_webhook=20%`), funds the merchant, sends a 5,000-payout burst (~20% duplicate keys), kills `processor-service` twice mid-run, waits for drain, and runs `cmd/auditor` (I1–I8). Exit `0` = PASS.

```bash
make prove
# or
bash scripts/prove.sh
# Windows PowerShell:
powershell -File scripts/prove.ps1
```

Screen recording of a green run: [docs/prove.mp4](docs/prove.mp4) (capture after your local prove passes).

## Documentation

- [3-week hardening plan](docs/3WEEK_HARDENING_PLAN.md)
- [Week 1 testing](docs/WEEK1_TESTING.md)
- [Week 2 testing](docs/WEEK2_TESTING.md)
- [Architecture](docs/architecture.md)
- [Setup and testing](docs/setup-and-testing.md)

## Reset local data

```bash
docker compose down -v
docker compose up --build
```
