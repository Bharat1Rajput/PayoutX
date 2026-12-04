package model

import "time"

const (
	PayoutQueued              = "QUEUED"
	PayoutProcessing          = "PROCESSING"
	PayoutPendingConfirmation = "PENDING_CONFIRMATION"
	PayoutFailed              = "FAILED"
	PayoutSuccess             = "SUCCESS"

	TopicPayoutRequested    = "payout.requested"
	TopicPayoutRetry        = "payout.retry"
	TopicPayoutDLQ          = "payout-dlq"
	TopicPayoutProcessing   = "payout.processing"
	TopicPayoutBankAccepted = "payout.bank_accepted"
	TopicPayoutBankRejected = "payout.bank_rejected"
	TopicPayoutBankUnknown  = "payout.bank_unknown"

	MaxRetryAttempts = 8
)

type PayoutCreatedEvent struct {
	PayoutID      string `json:"payout_id"`
	BeneficiaryID string `json:"beneficiary_id"`
	Amount        int64  `json:"amount"`
	Status        string `json:"status"`
}

type PayoutRetryEvent struct {
	PayoutID      string    `json:"payout_id"`
	BeneficiaryID string    `json:"beneficiary_id"`
	Amount        int64     `json:"amount"`
	Attempt       int       `json:"attempt"`
	NotBefore     time.Time `json:"not_before"`
	Reason        string    `json:"reason"`
}

type PayoutProcessingEvent struct {
	PayoutID string `json:"payout_id"`
	Amount   int64  `json:"amount"`
}

type PayoutBankAcceptedEvent struct {
	PayoutID      string `json:"payout_id"`
	Amount        int64  `json:"amount"`
	BankReference string `json:"bank_reference"`
}

type PayoutBankRejectedEvent struct {
	PayoutID string `json:"payout_id"`
	Amount   int64  `json:"amount"`
	Reason   string `json:"reason"`
}

type PayoutBankUnknownEvent struct {
	PayoutID string `json:"payout_id"`
	Amount   int64  `json:"amount"`
	Reason   string `json:"reason"`
}

type PayoutFailedEvent struct {
	PayoutID string `json:"payout_id"`
	Amount   int64  `json:"amount"`
	Reason   string `json:"reason"`
}
