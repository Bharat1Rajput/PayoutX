package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	pb "github.com/Bharat1Rajput/payoutX/proto/ledger"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	addr := getenv("LEDGER_ADDR", "localhost:50051")
	merchant := getenv("MERCHANT_ID", "11111111-1111-1111-1111-111111111111")
	amount := int64(intEnv("FUND_AMOUNT", 1_000_000_000)) // 1e9 paise default for prove burst

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	conn, err := grpc.DialContext(ctx, addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		fatal(err)
	}
	defer conn.Close()

	client := pb.NewLedgerServiceClient(conn)
	_, err = client.CreditAvailable(ctx, &pb.CreditAvailableRequest{
		MerchantId:  merchant,
		ReferenceId: fmt.Sprintf("prove-fund-%d", time.Now().Unix()),
		Amount:      amount,
	})
	if err != nil {
		fatal(err)
	}
	fmt.Printf("funded merchant %s amount=%d\n", merchant, amount)
}

func getenv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func intEnv(k string, d int) int {
	v := os.Getenv(k)
	if v == "" {
		return d
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return d
	}
	return n
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
