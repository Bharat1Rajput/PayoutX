# Payout System — Overview, Walkthrough, and Interview Script

This document explains the end-to-end payout flow implemented across this workspace, justifies design decisions, and provides a 20-minute interview-style presentation script you can use to explain the project in an interview.

**Contents**
- **Overview**: high-level description and components
- **Complete Request Example**: sample request payload
- **Detailed Walkthrough**: step-by-step processing mapping to code
- **Design Decisions & Justifications**n+- **Reliability, Error Handling & Observability**
- **Operational Concerns & Scaling**
- **20-minute Interview Script**: timed talking points and sample answers
- **FAQ / Common Interview Questions**

---

**Overview**

This project implements a fault-tolerant, event-driven payout processing system using microservices. Key services:

- `payout-service`: receives payout requests, validates and persists domain data, and publishes events (outbox → Kafka).
- `ledger-service`: records ledger entries for money movement, provides gRPC for other services to record/read ledger entries.
- `processor-service`: consumes payout events from Kafka, calls bank client to attempt actual money transfer, and emits post-transfer events.
- `mock-bank`: a local HTTP bank simulator used for development and integration testing.
- Additional components: Postgres for persistent state, Kafka for event streaming, migrations for schema setup.

Goals of the design:

- Ensure safe, reliable processing of money-related requests
- Provide durability and at-least-once delivery semantics using outbox + Kafka
- Keep services small and focused for independent scaling and ownership

---

**Complete Request Example**

Example JSON payload that `payout-service` accepts (HTTP or gRPC depending on handler):

```json
{
  "request_id": "req_20260628_0001",
  "merchant_id": "m_12345",
  "amount": 12500,
  "currency": "INR",
  "destination": {
    "type": "BANK_ACCOUNT",
    "account_number": "4111111111111111",
    "ifsc": "HDFC0001234",
    "name": "Alice"
  },
  "metadata": { "order_id": "ord_98765" }
}
```

Fields explained:
- `request_id`: unique idempotency key for the request
- `merchant_id`: who is requesting payout
- `amount`: integer minor-unit amount (paise)
- `destination`: bank details or other payout channel
- `metadata`: optional contextual information

---

**Detailed Walkthrough (step-by-step)**

This describes how a payout flows through the system from client request to final ledger entries and reconciliation.

1) Ingress at `payout-service` handler
- File: `payout-service/internal/handler/payout_handler.go`
- The handler accepts the request (HTTP/gRPC). It validates payload and checks for duplicate `request_id` to ensure idempotency.

2) Business validation and domain model instantiation
- File: `payout-service/internal/service/payout_service.go`
- Validates merchant limits, currency, and destination. Creates domain model objects (`payout.go`).

3) Transactional persistence + Outbox pattern
- File: `payout-service/internal/repository/postgres_payout_repo.go` and `payout-service/internal/outbox/publisher.go`
- The service persists the `payout` record and an `outbox` record in the same DB transaction. The outbox contains the event payload (payout.created) and metadata for publishing.
- This guarantees atomicity: either both payout and outbox are stored, or neither—preventing message loss between DB and message broker.

4) Outbox runner publishes events to Kafka
- File: `payout-service/internal/outbox/runner.go` and `payout-service/internal/kafka/producer.go`
- A background runner scans un-published outbox rows, publishes them to Kafka, and marks them published.

5) Ledger recording (either synchronous call or separate event)
- File: `ledger-service/internal/service/ledger_service.go` and `payout-service/internal/grpc/ledger_client.go`
- The system ensures ledger entries are recorded for the debit from platform and credit to payout liability. Depending on flow, ledger can be created before or after bank transfer event depending on desired semantics. In this project ledger entries are created as part of payout lifecycle to reflect reserved funds.

6) Processor consumes payout events
- File: `processor-service/internal/kafka/consumer.go` and `processor-service/internal/worker/payout_worker.go`
- The processor receives `payout.created` events and attempts to execute the transfer using the bank client.

7) Bank client and external call
- Files: `processor-service/internal/bank/client.go` and `mock-bank/internal/handler/payout_handler.go`
- The client calls the bank API. Responses are handled with retry, idempotency, and a state machine (`state_machine.go`) to track `PENDING`, `SUCCEEDED`, `FAILED`, `RETRYING`.

8) Post-transfer events and ledger adjustments
- On success: publish `payout.succeeded` event, mark payout record, create final ledger entries.
- On failure: publish `payout.failed` event and either retry (exponential/backoff) or move to DLQ for manual review.

9) Reconciliation
- File: `payout-service/internal/reconciliation/service.go`
- Periodic or triggered reconciliations compare bank statements and ledger entries to detect mismatches and produce corrective actions.

10) Settlement (optional)
- For aggregated settlement flows, settlement-service coordinates transfer of platform funds to bank clearing accounts.

---

**Design Decisions & Justifications**

- Event-driven microservices
  - Justification: decouples request intake from processing, enables independent scaling (high write traffic on ingestion, different processing throughput for bank calls).

- Outbox pattern + Kafka
  - Justification: avoids distributed transaction between DB and Kafka. Guarantees durability and at-least-once delivery. Paired with idempotency handling in consumers to achieve effective once semantics.

- Postgres as primary datastore
  - Justification: strong ACID guarantees needed for money movement and ledger integrity. Use serializable or repeatable-read transaction levels where appropriate to avoid anomalies.

- Ledger service separation (gRPC)
  - Justification: centralizes accounting logic and makes ledger entries authoritative. Other services call ledger via gRPC to ensure consistent bookkeeping.

- Mock bank for local development
  - Justification: allows deterministic testing of success/failure/timeouts and supports end-to-end tests without hitting real bank endpoints.

- State machine for payout lifecycle
  - Justification: clear, auditable states simplify retries, reconciliation, and monitoring.

Tradeoffs considered:
- Complexity vs safety: Outbox and event-driven architecture increases code complexity but drastically improves reliability and operational correctness for money flows.
- Latency vs consistency: Using an asynchronous processor introduces delay between request and final settlement. For many payout use-cases this is acceptable; when not, synchronous bank calls could be supported with stricter timeouts.

---

**Reliability, Error Handling & Observability**

- Idempotency: requests include `request_id`. Consumers deduplicate based on event id.
- Retries: exponential backoff with capped attempts. Failures move to DLQ after threshold.
- DLQ and manual recovery: events landing in DLQ are investigated and retried via operator tools.
- Monitoring & metrics: record rates of `payout.created`, `payout.succeeded`, `payout.failed`, processing latency, and consumer lag.
- Tracing: propagate `request_id`/span across services for distributed traces.

---

**Operational Concerns & Scaling**

- Partitioning & throughput: use Kafka partitioning keyed by `merchant_id` to maintain order per merchant while scaling.
- DB sizing and indices: index on `request_id`, `merchant_id`, `status`, `created_at` for efficient lookups and scans.
- Backpressure: consumers should backoff if bank is rate-limited.

---

**20-minute Interview Script**

Use the following outline and talking points. Total time: ~20 minutes. Pace these segments to last roughly the suggested time.

0:00–1:00 — One-line elevator pitch
- "This project implements a reliable, event-driven microservice platform to accept and execute payouts. It uses Postgres for authoritative state, Kafka for message distribution, and an outbox pattern to guarantee event delivery without distributed transactions."

1:00–4:00 — Problem statement and constraints
- Discuss real-world constraints: money is sensitive, requires durability, auditability, and eventual reconciliation. Mention SLA, throughput, idempotency, regulatory considerations.

4:00–8:00 — Architecture overview
- Walk through services: `payout-service`, `processor-service`, `ledger-service`, `mock-bank`. Explain how responsibility is split and why.

8:00–12:00 — End-to-end flow with example
- Present the sample JSON request. Step through validating, persisting payout + outbox, publishing to Kafka, processor consuming, bank transfer, ledger updates, and reconciliation. Map each step to key files in the repo for the interviewer to reference.

12:00–15:00 — Key design decisions and trade-offs
- Explain choices: outbox + Kafka for reliability, Postgres for ACID, gRPC for ledger, state machine for clarity. Discuss alternatives considered and why they were not chosen (e.g., 2PC, direct DB-to-broker transaction, single monolith).

15:00–17:00 — Failure modes & mitigation
- Talk about retries, backoff, idempotency, DLQ, partial failures (bank accepted but network failed), reconciliation to detect/resolve mismatches.

17:00–19:00 — Scaling & observability
- Explain partitioning approach, consumer groups, monitoring (metrics, logs, traces), and operational runbooks for incidents.

19:00–20:00 — Wrap-up and sample questions
- Offer a quick summary and invite questions. Prepare to answer: "How do you ensure ledger correctness?" "How would you add payments via another channel?" "How to handle regulatory KYC?"

Notes on delivery: keep each segment crisp, refer to code by file paths, and highlight trade-offs. Use diagrams if asked; a simple mermaid sequence diagram helps but is optional.

---

**FAQ / Common Interview Questions (with succinct answers)**

- Q: How do you guarantee money is not lost or duplicated?
  - A: Persist authoritative state in Postgres and use outbox pattern to publish events. Consumers are idempotent and ledger entries are authoritative.

- Q: Why not use two-phase commit (2PC)?
  - A: 2PC across DB and broker has availability and complexity drawbacks. Outbox with at-least-once delivery plus idempotent consumers is simpler and more resilient.

- Q: How to implement refunds or reversals?
  - A: Implement reversal events and ledger entries reversing original transfers; tie reversals to original `request_id` for auditability.

- Q: How do you reconcile with the bank?
  - A: Periodic reconciliation job compares bank statements with ledger/payout records, flagging mismatches for manual investigation and automated correction where safe.

---

**References inside this repo**

- `payout-service/internal/handler/payout_handler.go`
- `payout-service/internal/service/payout_service.go`
- `payout-service/internal/repository/postgres_payout_repo.go`
- `payout-service/internal/outbox/publisher.go`
- `payout-service/internal/outbox/runner.go`
- `processor-service/internal/kafka/consumer.go`
- `processor-service/internal/worker/payout_worker.go`
- `processor-service/internal/bank/client.go`
- `ledger-service/internal/service/ledger_service.go`
- `mock-bank/internal/handler/payout_handler.go`

Add or update these references after you review actual file locations; they reflect the intended mapping used in the walkthrough.

---

If you'd like, I can:

- Expand any section with more code snippets and diagrams.
- Generate a short mermaid sequence diagram for the end-to-end flow.
- Produce a slide deck from the interview script.

File created: `payout-service/docs/PAYOUT_OVERVIEW.md`
