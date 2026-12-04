package port

import "context"

type LedgerClient interface {
	Reserve(ctx context.Context, referenceID, merchantID string, amount int64) error
	Settle(ctx context.Context, referenceID, merchantID string, amount int64) error
	Release(ctx context.Context, referenceID, merchantID string, amount int64) error
	Reverse(ctx context.Context, referenceID, merchantID string, amount int64) error
	GetBalance(ctx context.Context, accountID string) (int64, error)
	CreditAvailable(ctx context.Context, merchantID, referenceID string, amount int64) error
}
