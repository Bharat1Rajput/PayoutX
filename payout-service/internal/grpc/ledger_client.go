package grpc

import (
	"context"
	"log"
	"time"

	pb "github.com/Bharat1Rajput/payoutX/proto/ledger"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type LedgerClient struct {
	client pb.LedgerServiceClient
}

func NewLedgerClient(address string) *LedgerClient {
	conn, err := grpc.NewClient(
		address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		log.Fatal(err)
	}
	return &LedgerClient{client: pb.NewLedgerServiceClient(conn)}
}

func (l *LedgerClient) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, 5*time.Second)
}

func (l *LedgerClient) Reserve(ctx context.Context, referenceID, merchantID string, amount int64) error {
	ctx, cancel := l.withTimeout(ctx)
	defer cancel()
	_, err := l.client.Reserve(ctx, &pb.LedgerPostingRequest{
		ReferenceId: referenceID,
		MerchantId:  merchantID,
		Amount:      amount,
	})
	return err
}

func (l *LedgerClient) Settle(ctx context.Context, referenceID, merchantID string, amount int64) error {
	ctx, cancel := l.withTimeout(ctx)
	defer cancel()
	_, err := l.client.Settle(ctx, &pb.LedgerPostingRequest{
		ReferenceId: referenceID,
		MerchantId:  merchantID,
		Amount:      amount,
	})
	return err
}

func (l *LedgerClient) Release(ctx context.Context, referenceID, merchantID string, amount int64) error {
	ctx, cancel := l.withTimeout(ctx)
	defer cancel()
	_, err := l.client.Release(ctx, &pb.LedgerPostingRequest{
		ReferenceId: referenceID,
		MerchantId:  merchantID,
		Amount:      amount,
	})
	return err
}

func (l *LedgerClient) Reverse(ctx context.Context, referenceID, merchantID string, amount int64) error {
	ctx, cancel := l.withTimeout(ctx)
	defer cancel()
	_, err := l.client.Reverse(ctx, &pb.LedgerPostingRequest{
		ReferenceId: referenceID,
		MerchantId:  merchantID,
		Amount:      amount,
	})
	return err
}

func (l *LedgerClient) GetBalance(ctx context.Context, accountID string) (int64, error) {
	ctx, cancel := l.withTimeout(ctx)
	defer cancel()
	resp, err := l.client.GetBalance(ctx, &pb.GetBalanceRequest{AccountId: accountID})
	if err != nil {
		return 0, err
	}
	return resp.GetBalance(), nil
}

func (l *LedgerClient) CreditAvailable(ctx context.Context, merchantID, referenceID string, amount int64) error {
	ctx, cancel := l.withTimeout(ctx)
	defer cancel()
	_, err := l.client.CreditAvailable(ctx, &pb.CreditAvailableRequest{
		MerchantId:  merchantID,
		ReferenceId: referenceID,
		Amount:      amount,
	})
	return err
}
