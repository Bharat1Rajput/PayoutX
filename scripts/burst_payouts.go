package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
)

func main() {
	base := getenv("PAYOUT_URL", "http://localhost:8080")
	merchant := getenv("MERCHANT_ID", "11111111-1111-1111-1111-111111111111")
	n := intEnv("BURST_COUNT", 5000)
	dupPct := intEnv("DUP_PCT", 20)
	workers := intEnv("BURST_WORKERS", 32)

	client := &http.Client{Timeout: 10 * time.Second}
	var ok, fail atomic.Int64
	jobs := make(chan int, workers*2)
	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				key := fmt.Sprintf("burst-%d", i)
				// ~dupPct% reuse earlier keys to exercise idempotency.
				if dupPct > 0 && i%100 < dupPct && i >= 100 {
					key = fmt.Sprintf("burst-%d", i%100)
				}
				err := create(client, base, merchant, key, 100)
				if err != nil {
					fail.Add(1)
					continue
				}
				ok.Add(1)
			}
		}()
	}

	for i := 0; i < n; i++ {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	fmt.Printf("burst done ok=%d fail=%d total=%d\n", ok.Load(), fail.Load(), n)
}

func create(client *http.Client, base, merchant, key string, amount int64) error {
	body, _ := json.Marshal(map[string]any{
		"beneficiary_id":  "beneficiary-burst",
		"idempotency_key": key,
		"amount":          amount,
		"currency":        "INR",
		"mode":            "IMPS",
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/payouts", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Merchant-ID", merchant)
	req.Header.Set("X-Request-ID", uuid.NewString())
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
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
