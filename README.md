# PayoutX

PayoutX is a Go-based payout workflow that models a payout from API request to bank processing and final status confirmation.

The system uses PostgreSQL for durable records, Kafka for asynchronous processing, gRPC for ledger entries, and Docker Compose to run all services together.

## How it works

1. `payout-service` receives a payout request.
2. It creates ledger entries through `ledger-service` and saves the payout plus an outbox event in PostgreSQL.
3. The outbox publisher sends the event to Kafka.
4. `processor-service` consumes it and calls `mock-bank`.
5. The bank simulator sends a webhook for accepted payouts.
6. The payout reaches `SUCCESS` or `FAILED`.

The project demonstrates idempotency, a payout state machine, transactional outbox publishing, retry handling, dead-letter events, reconciliation, health checks, and automatic database migrations.

## Services

| Service | Purpose | Port |
| --- | --- | --- |
| payout-service | HTTP API, payout status, outbox, webhooks, reconciliation | 8080 |
| processor-service | Kafka consumer and bank-processing worker | — |
| ledger-service | gRPC ledger service | 50051 |
| mock-bank | Local bank simulator | 8081 |
| PostgreSQL | Payout, outbox, and ledger data | 5432 |
| Kafka | Payout event delivery | 9092 |

## Run locally

Prerequisite: Docker Desktop must be running.

```bash
docker compose up --build
```

No manual SQL, Kafka topic creation, environment file, or local Go installation is required.

Check the stack:

```bash
docker compose ps
```

Check health:

```bash
curl.exe http://localhost:8080/health
curl.exe http://localhost:8081/health
```

Both return:

```json
{"status":"UP"}
```

## Create a payout

```bash
curl.exe -X POST http://localhost:8080/payouts -H "Content-Type: application/json" -d "{\"beneficiary_id\":\"beneficiary-001\",\"idempotency_key\":\"demo-payout-001\",\"amount\":1000}"
```

The API returns `CREATED`; processing continues in the background. Follow it with:

```bash
docker compose logs -f payout-service processor-service mock-bank ledger-service
```

Mock-bank intentionally fails many individual calls. The processor retries three times, so a payout finishes as either `SUCCESS` or `FAILED`.

## Documentation

- [Architecture and lifecycle](docs/architecture.md)
- [Setup, API testing, logs, and database checks](docs/setup-and-testing.md)
- [Package guide](docs/package-guide.md)
- [Important Diagrams](docs/payout%20cylce.png)

## Reset local data

```bash
docker compose down -v
docker compose up --build
```
