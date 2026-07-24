# Package guide

Use this page to find the part of the code responsible for a specific behavior.

## Root

| Path | Responsibility |
| --- | --- |
| `docker-compose.yml` | Runs PostgreSQL, Kafka, Zookeeper, and all Go services. |
| `go.mod`, `go.sum` | Shared Go module and dependency versions. |
| `proto/ledger` | Ledger gRPC definition and generated Go types. |

## payout-service

| Path | Responsibility |
| --- | --- |
| `cmd/server` | Service entry point and addresses. |
| `internal/handler` | Gin handlers for payouts, status, bank reference, and webhook requests. |
| `internal/service` | Idempotency, ledger call, payout creation, and status transitions. |
| `internal/model` | Payout, outbox, webhook models, and state-machine rules. |
| `internal/repository` | Payout/outbox interfaces and PostgreSQL implementations. |
| `internal/database` | PostgreSQL pool creation. |
| `internal/transaction` | Transaction wrapper for atomic payout and outbox creation. |
| `internal/outbox` | Finds pending events and publishes them to Kafka. |
| `internal/kafka` | Kafka producer and event model. |
| `internal/grpc` | Ledger-service gRPC client. |
| `internal/bank` | Mock-bank HTTP client used by reconciliation. |
| `internal/reconciliation` | Periodic processing-payout status check. |
| `internal/migration` | golang-migrate runner. |
| `migrations` | SQL migrations copied into the service image. |

## ledger-service

| Path | Responsibility |
| --- | --- |
| `cmd/server` | gRPC server entry point. |
| `internal/grpc` | Generated-ledger service implementation. |
| `internal/service` | Creates the debit and credit ledger entries. |
| `internal/model` | Ledger entry, account, and entry-type definitions. |
| `internal/repository` | Ledger repository and PostgreSQL implementation. |
| `internal/database` | PostgreSQL connection pool. |

## processor-service

| Path | Responsibility |
| --- | --- |
| `cmd` | Wires consumer, bank client, payout client, and DLQ publisher. |
| `internal/kafka` | Kafka reader and writer wrappers. |
| `internal/worker` | Status transition, bank retries, bank-reference save, failure handling, and DLQ publishing. |
| `internal/bank` | Mock-bank HTTP client. |
| `internal/payout` | Payout-service HTTP client. |
| `internal/model` | Payout-created and payout-failed event payloads. |
| `internal/port` | DLQ publishing interface. |

## mock-bank

| Path | Responsibility |
| --- | --- |
| `cmd` | HTTP server start and webhook URL setup. |
| `internal/handler` | Mock-bank HTTP handlers. |
| `internal/service` | Failure simulation, bank-reference generation, and delayed webhook delivery. |
| `internal/store` | In-memory payout storage. |
| `internal/model` | Mock-bank request, response, and webhook models. |

## proto/ledger

`proto/ledger/ledger.proto` is the ledger gRPC contract. `ledger.pb.go` and `ledger_grpc.pb.go` are generated types used by payout-service and ledger-service.
