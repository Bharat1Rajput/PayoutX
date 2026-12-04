# PayoutX 3-Week Hardening Plan

Closes P0 money-correctness and P1 stuck-payout/security failures from the CTO audit. Scope fence: no Grafana, OpenTelemetry, Kubernetes, mTLS, or bulk CSV.

## Failure matrix

| Severity | Audit IDs | Failure mode (v1) | Target mechanism | Proof |
| --- | --- | --- | --- | --- |
| P0 | A1, A3, A4 | Concurrent same-key double create; empty key; key reuse with different payload | Mandatory key, `UNIQUE (merchant_id, idempotency_key)`, `INSERT ON CONFLICT DO NOTHING`, SHA-256 request hash → 422 on mismatch | 200-goroutine `-race` test; 422 on mismatch |
| P0 | A2, A5, A6, C7 | Dual-write orphan ledger; non-idempotent ledger; negative balances | Dedicated ledger schema + Create-Payout saga (Week 2) | Concurrent wallet tests |
| P0 | A7, A8 (G6) | Timeout after bank execute → double pay or false FAILED | Bank idempotency key; timeouts → `PENDING_CONFIRMATION` (Week 2/3) | Fault-injection mock bank |
| P0 | A9, A10 | Webhook/worker/recon clobber; recon bypasses FSM | Centralized `Transition()` CAS + `version` + `payout_status_history` | Concurrent transition + matrix tests |
| P1 | B1–B2, B9–B12 | Auto-commit loss; sleep stalls; unsafe outbox; DLQ misuse | Manual Kafka commit; `processed_events`; SKIP LOCKED outbox (Week 2/3) | Kill processor under load |
| P1 | B3–B8 | NULL bank_reference crash; public PATCH; unsigned webhooks; no HTTP timeouts | Timeouts Week 1; HMAC/webhook inbox later | Webhook/HMAC tests |

## Week 1 checklist

- [ ] Hygiene: env config, HTTP/server timeouts, graceful shutdown, slog, `/healthz` `/readyz`, `GET /payouts/:id`, error envelope
- [ ] Docs match code; CI (`go vet`, golangci-lint, `go test -race`)
- [ ] Schema: merchants, payout columns, composite unique, `payout_status_history`
- [ ] Atomic create + request hash
- [ ] CAS `Transition()` wired for status/webhook/recon
- [ ] Exit tests green under `go test -race ./...`

## Week 2 checklist

- [ ] Dedicated `payoutx_ledger` DB; accounts/journals/postings; drop payout `ledger_entries`
- [ ] Reserve/Settle/Release/Reverse/GetBalance with journal ON CONFLICT
- [ ] Create-Payout saga: INITIATED → Reserve → QUEUED+outbox or REJECTED
- [ ] INITIATED sweeper (`FOR UPDATE SKIP LOCKED`)
- [ ] Mock-bank SQLite + executions + `/admin/faults` + HMAC webhooks
- [ ] Processor `Idempotency-Key` + timeout → `PENDING_CONFIRMATION`
- [ ] Exit tests in `docs/WEEK2_TESTING.md`

## Week 3 checklist

- [x] Outbox `FOR UPDATE SKIP LOCKED` + multi-topic publish keyed by `aggregate_id`
- [x] Kafka topics with 12 partitions (`kafka-init`)
- [x] Processor manual `FetchMessage`/`CommitMessages` + `processed_events` + `payout.retry` worker pool
- [x] Remove public PATCH; bank result events → single-writer `Transition()` + ledger
- [x] G6 bank classification (4xx / 503 / ambiguous → `PENDING_CONFIRMATION`)
- [x] Webhook HMAC + `webhook_inbox` async processing
- [x] Recon nullable `bank_reference` + enquire by `payout_id`
- [x] `cmd/auditor` I1–I8 + `make prove`
