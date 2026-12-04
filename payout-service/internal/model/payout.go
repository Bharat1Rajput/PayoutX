package model

import "time"

const (
	PayoutInitiated           = "INITIATED"
	PayoutQueued              = "QUEUED"
	PayoutProcessing          = "PROCESSING"
	PayoutPendingConfirmation = "PENDING_CONFIRMATION"
	PayoutSuccess             = "SUCCESS"
	PayoutFailed              = "FAILED"
	PayoutRejected            = "REJECTED"
	PayoutReversed            = "REVERSED"

	// Seeded in migrations for local/dev/tests.
	DemoMerchantID = "11111111-1111-1111-1111-111111111111"
)

type Payout struct {
	ID             string    `json:"id"`
	MerchantID     string    `json:"merchant_id"`
	BeneficiaryID  string    `json:"beneficiary_id"`
	IdempotencyKey string    `json:"idempotency_key"`
	RequestHash    string    `json:"request_hash"`
	BankReference  string    `json:"bank_reference,omitempty"`
	Amount         int64     `json:"amount"`
	Currency       string    `json:"currency"`
	Mode           string    `json:"mode"`
	Status         string    `json:"status"`
	FailureReason  string    `json:"failure_reason,omitempty"`
	Version        int       `json:"version"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type CreatePayoutRequest struct {
	BeneficiaryID  string `json:"beneficiary_id"`
	IdempotencyKey string `json:"idempotency_key"`
	Amount         int64  `json:"amount"`
	Currency       string `json:"currency"`
	Mode           string `json:"mode"`
	MerchantID     string `json:"-"`
}

type CreatePayoutResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type UpdateStatusRequest struct {
	Status string `json:"status"`
}

type UpdateBankReferenceRequest struct {
	BankReference string `json:"bank_reference"`
}
