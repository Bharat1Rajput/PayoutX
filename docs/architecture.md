# Architecture and payout lifecycle

## Overview

PayoutX separates the client-facing API from bank processing. The API saves a payout safely and returns quickly while a background worker handles the external bank call.

```text
Client
  │ POST /payouts
  ▼
payout-service ──gRPC──► ledger-service ──► PostgreSQL
  │
  │ payout + outbox event in one database transaction
  ▼
PostgreSQL outbox ──► Kafka (payout.created) ──► processor-service
                                                   │
                                                   ▼
                                               mock-bank
                                                   │ POST /webhooks/bank
                                                   ▼
                                              payout-service
```

## Services

### payout-service

The HTTP entry point on port `8080`.

- Creates payouts and checks idempotency keys.
- Calls ledger-service before saving a new payout.
- Stores the payout and outbox event together in PostgreSQL.
- Publishes pending outbox events every five seconds.
- Receives mock-bank webhooks at `POST /webhooks/bank`.
- Reconciles payouts still in `PROCESSING` every 30 seconds.

### ledger-service

The gRPC service on port `50051`. For each payout it creates two entries with one transaction ID:

- Debit from merchant wallet.
- Credit to pending payout.

### processor-service

Consumes the `payout.created` Kafka topic.

- Changes the payout to `PROCESSING`.
- Calls mock-bank up to three times, with a two-second delay between retries.
- Stores the returned bank reference on success.
- Marks the payout `FAILED` and publishes to `payout-dlq` when every bank attempt fails.

### mock-bank

Local HTTP bank simulator on port `8081`.

- Intentionally fails many individual attempts to exercise retries.
- Creates a `BANK-...` reference for accepted payouts.
- Sends a success webhook roughly five seconds later.
- Stores payouts in memory; its records disappear when the container is recreated.

### PostgreSQL and Kafka

PostgreSQL persists `payouts`, `outbox_events`, `ledger_entries`, and migration state. Kafka carries the asynchronous `payout.created` event. Kafka creates the topic automatically when the application uses it; no manual topic setup is required.

## Payout states

```text
CREATED → PROCESSING → SUCCESS
                     └→ FAILED
```

- `CREATED`: request is accepted and stored.
- `PROCESSING`: processor-service started bank processing.
- `SUCCESS`: mock-bank accepted the payout and payout-service received the webhook.
- `FAILED`: the processor exhausted all bank retries.

## Reliability features

### Idempotency

The `idempotency_key` prevents duplicate payouts. Repeating a request with the same key returns the existing payout.

### Transactional outbox

Payout and outbox event are committed in one database transaction. That prevents an event from being lost between database persistence and Kafka publishing.

### Retry and dead-letter event

The processor retries bank calls three times. On final failure it records `FAILED` and publishes a failure event to `payout-dlq`.

### Reconciliation

The reconciliation worker checks processing payouts against mock-bank using their bank reference. It is a safety net when the normal webhook has not completed the state change.

## Startup sequence

When payout-service starts, it connects to PostgreSQL, runs migrations, builds repositories and services, starts the outbox publisher, starts reconciliation, then starts its HTTP server.
