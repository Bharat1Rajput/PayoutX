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
	OutboxSent    = "SENT"

	TopicPayoutRequested = "payout.requested"
)
