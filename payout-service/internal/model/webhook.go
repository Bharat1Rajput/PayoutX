package model

type BankWebhookRequest struct {
	EventID  string `json:"event_id"`
	PayoutID string `json:"payout_id"`
	Status   string `json:"status"`
}
