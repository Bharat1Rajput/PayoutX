package port

import "context"

type NoopLedger struct{}

func (NoopLedger) Reserve(context.Context, string, string, int64) error { return nil }
func (NoopLedger) Settle(context.Context, string, string, int64) error  { return nil }
func (NoopLedger) Release(context.Context, string, string, int64) error { return nil }
func (NoopLedger) Reverse(context.Context, string, string, int64) error { return nil }
func (NoopLedger) GetBalance(context.Context, string) (int64, error)   { return 0, nil }
func (NoopLedger) CreditAvailable(context.Context, string, string, int64) error {
	return nil
}
