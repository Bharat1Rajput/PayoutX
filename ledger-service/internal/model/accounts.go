package model

import "fmt"

const (
	PostingReserve  = "RESERVE"
	PostingSettle   = "SETTLE"
	PostingRelease  = "RELEASE"
	PostingReverse  = "REVERSE"
	PostingFund     = "FUND"
	DirectionDebit  = "DEBIT"
	DirectionCredit = "CREDIT"

	BankSettlementAccount = "bank:mock:settlement"
)

func MerchantAvailable(merchantID string) string {
	return fmt.Sprintf("merchant:%s:available", merchantID)
}

func MerchantOnHold(merchantID string) string {
	return fmt.Sprintf("merchant:%s:on_hold", merchantID)
}

type PostingLine struct {
	AccountID string
	Direction string
	Amount    int64
}

type JournalResult struct {
	JournalID string
	Replayed  bool
}
