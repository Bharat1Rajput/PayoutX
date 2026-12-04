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

The mock bank deliberately produces failures. A failed payout shows three bank attempts, then a DLQ message.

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

Expected topics include:

```text
payout.created
__consumer_offsets
```

`payout-dlq` appears after a payout exhausts its retries.

## HTTP endpoints

| Method | URL | Purpose |
| --- | --- | --- |
| `GET` | `http://localhost:8080/health` | Payout-service health. |
| `POST` | `http://localhost:8080/payouts` | Create an idempotent payout. |
| `PATCH` | `http://localhost:8080/payouts/{id}/status` | Operational status update. |
| `PATCH` | `http://localhost:8080/payouts/{id}/bank-reference` | Operational bank-reference update. |
| `POST` | `http://localhost:8080/webhooks/bank` | Bank webhook receiver. |
| `GET` | `http://localhost:8081/health` | Mock-bank health. |
| `POST` | `http://localhost:8081/payouts` | Mock-bank payout endpoint. |
| `GET` | `http://localhost:8081/payouts/{bank-reference}` | Read mock-bank payout status. |

## Troubleshooting

### Docker cannot connect

Start Docker Desktop, wait for its Linux engine to be ready, then run `docker compose up --build` again.

### A payout stays PROCESSING

```bash
docker compose logs --tail 150 payout-service processor-service mock-bank
```

For accepted payouts, verify payout-service receives `POST /webhooks/bank 200`.

If mock-bank was recreated after accepting a payout, its in-memory record was lost. That old test payout cannot reconcile to success; create a fresh payout or mark the stale test record failed through the existing status endpoint.
