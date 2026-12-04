package kafka

type PayoutCreatedEvent struct {
	PayoutID      string `json:"payout_id"`
	BeneficiaryID string `json:"beneficiary_id"`
	Amount        int64  `json:"amount"`
	Status        string `json:"status"`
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
