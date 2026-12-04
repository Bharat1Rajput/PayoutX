package bank

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

type Client struct {
	baseURL    string
	httpClient *http.Client
}

func NewClient(baseURL string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	return &Client{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

type GetPayoutResponse struct {
	PayoutID      string `json:"payout_id"`
	Status        string `json:"status"`
	BankReference string `json:"bank_reference,omitempty"`
	Amount        int64  `json:"amount,omitempty"`
}

// GetPayoutByPayoutID queries mock-bank by payout_id so crashes before
// storing bank_reference still recover (B4).
func (c *Client) GetPayout(ctx context.Context, payoutID string) (*GetPayoutResponse, error) {
	u, err := url.Parse(c.baseURL + "/payouts")
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("payout_id", payoutID)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("bank returned status %d", resp.StatusCode)
	}

	var payout GetPayoutResponse
	if err := json.NewDecoder(resp.Body).Decode(&payout); err != nil {
		return nil, err
	}
	return &payout, nil
}
