package model

type CreatePayoutRequest struct {
	PayoutID string `json:"payout_id"`
	Amount   int64  `json:"amount"`
}

type CreatePayoutResponse struct {
	BankReference string `json:"bank_reference"`
	Status        string `json:"status"`
}

type BankWebhookRequest struct {
	EventID  string `json:"event_id"`
	PayoutID string `json:"payout_id"`
	Status   string `json:"status"`
}

type GetPayoutResponse struct {
	PayoutID      string `json:"payout_id"`
	Status        string `json:"status"`
	BankReference string `json:"bank_reference,omitempty"`
	Amount        int64  `json:"amount,omitempty"`
}
