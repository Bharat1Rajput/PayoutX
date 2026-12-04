# Setup and API testing

## Prerequisites

- Docker Desktop running with Linux containers.
- Docker Compose v2.
- Host ports `5432`, `8080`, `8081`, `9092`, `2181`, and `50051` available.

Run commands from the repository root. Examples use `curl.exe`, so PowerShell does not use the `Invoke-RestMethod` alias.

## Start and stop

```bash
docker compose up --build
```

Run in the background:

```bash
docker compose up --build -d
docker compose ps
```

Stop while retaining database data:

```bash
docker compose down
```

Remove all local containers and PostgreSQL data:

```bash
docker compose down -v
```

## Health checks

```bash
curl.exe http://localhost:8080/healthz
curl.exe http://localhost:8080/readyz
curl.exe http://localhost:8081/healthz
docker compose ps
```

`/healthz` returns `{"status":"UP"}`. `/readyz` pings Postgres. PostgreSQL, payout-service, and mock-bank should report `healthy` in `docker compose ps`.

For Week 1 automated + idempotency/CAS checks, see [WEEK1_TESTING.md](WEEK1_TESTING.md).

## Create and follow a payout

Use a new idempotency key for each new payout. `X-Merchant-ID` is required (demo merchant seeded in migrations):

```bash
curl.exe -X POST http://localhost:8080/payouts -H "Content-Type: application/json" -H "X-Merchant-ID: 11111111-1111-1111-1111-111111111111" -d "{\"beneficiary_id\":\"beneficiary-001\",\"idempotency_key\":\"payout-test-001\",\"amount\":1000,\"currency\":\"INR\",\"mode\":\"IMPS\"}"
```

The immediate response has a payout UUID and status `QUEUED`.

Watch the flow:

```bash
docker compose logs -f payout-service processor-service mock-bank ledger-service
```

Successful flow markers:

```text
outbox event=... published
starting payout processing: payout_id=...
bank accepted payout=... ref=BANK-...
webhook sent for payout=...
POST /webhooks/bank 200
```

The mock bank can inject faults via `/admin/faults`. Retryable 503s go to `payout.retry`; poison payloads go to `payout-dlq`. Ambiguous timeouts become `PENDING_CONFIRMATION` (never `FAILED`).

## Inspect PostgreSQL

Payout records:

```bash
docker compose exec postgres psql -U admin -d payoutx -c "SELECT id, beneficiary_id, amount, status, bank_reference, created_at FROM payouts ORDER BY created_at DESC;"
```

Outbox delivery:

```bash
docker compose exec postgres psql -U admin -d payoutx -c "SELECT id, topic, status, created_at FROM outbox_events ORDER BY created_at DESC;"
```

Ledger entries:

```bash
docker compose exec postgres psql -U admin -d payoutx -c "SELECT transaction_id, account, entry_type, amount, created_at FROM ledger_entries ORDER BY created_at DESC;"
```

Migrated tables:

```bash
docker compose exec postgres psql -U admin -d payoutx -c "\dt"
```

## Check Kafka

```bash
docker compose exec kafka kafka-topics --bootstrap-server kafka:9092 --list
```

Expected topics (12 partitions via `kafka-init`):

```text
payout.requested
payout.retry
payout-dlq
payout.processing
payout.bank_accepted
payout.bank_rejected
payout.bank_unknown
__consumer_offsets
```

## HTTP endpoints

| Method | URL | Purpose |
| --- | --- | --- |
| `GET` | `http://localhost:8080/healthz` | Payout-service health. |
| `POST` | `http://localhost:8080/payouts` | Create an idempotent payout. |
| `GET` | `http://localhost:8080/payouts/:id` | Fetch payout status. |
| `POST` | `http://localhost:8080/webhooks/bank` | Bank webhook (HMAC); inbox + 200. |
| `GET` | `http://localhost:8081/healthz` | Mock-bank health. |
| `POST` | `http://localhost:8081/payouts` | Mock-bank payout endpoint. |
| `GET` | `http://localhost:8081/payouts?payout_id=` | Status enquiry by payout id. |
| `POST` | `http://localhost:8081/admin/faults` | Configure fault injection. |

Public `PATCH /payouts/:id/status` and `PATCH /payouts/:id/bank-reference` were removed (single-writer via Kafka result events).

Chaos proof:

```bash
make prove
# Windows: powershell -File scripts/prove.ps1
```

## Troubleshooting

### Docker cannot connect

Start Docker Desktop, wait for its Linux engine to be ready, then run `docker compose up --build` again.

### A payout stays PROCESSING

```bash
docker compose logs --tail 150 payout-service processor-service mock-bank
```

For accepted payouts, verify payout-service receives `POST /webhooks/bank 200`.

If mock-bank was recreated after accepting a payout, its DB record may be gone. Create a fresh payout; reconciliation recovers `PENDING_CONFIRMATION` via `GET /payouts?payout_id=`.
