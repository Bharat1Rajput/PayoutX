package port

import "context"

type LedgerClient interface {
	CreateLedgerEntries(ctx context.Context, payoutID string, amount int64) error
}
