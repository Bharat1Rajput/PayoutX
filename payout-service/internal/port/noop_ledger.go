package port

import "context"

type NoopLedger struct{}

func (NoopLedger) CreateLedgerEntries(context.Context, string, int64) error {
	return nil
}
