package model

import "time"

type OutboxEvent struct {
	ID          string
	AggregateID string
	Topic       string
	Payload     []byte
	Status      string
	CreatedAt   time.Time
}

const (
	OutboxPending = "PENDING"
	OutboxClaimed = "CLAIMED"
	OutboxSent    = "SENT"

	TopicPayoutRequested    = "payout.requested"
	TopicPayoutRetry        = "payout.retry"
	TopicPayoutDLQ          = "payout-dlq"
	TopicPayoutProcessing   = "payout.processing"
	TopicPayoutBankAccepted = "payout.bank_accepted"
	TopicPayoutBankRejected = "payout.bank_rejected"
	TopicPayoutBankUnknown  = "payout.bank_unknown"
)
