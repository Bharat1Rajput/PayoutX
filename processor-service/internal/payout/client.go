package payout

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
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

type UpdateStatusRequest struct {
	Status string `json:"status"`
}

type UpdateBankReferenceRequest struct {
	BankReference string `json:"bank_reference"`
}

func (c *Client) UpdateStatus(ctx context.Context, payoutID, status string) error {
	body, err := json.Marshal(UpdateStatusRequest{Status: status})
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPatch,
		fmt.Sprintf("%s/payouts/%s/status", c.baseURL, payoutID),
		bytes.NewBuffer(body),
	)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to update payout status: %d", resp.StatusCode)
	}
	return nil
}

func (c *Client) UpdateBankReference(ctx context.Context, payoutID, bankReference string) error {
	body, err := json.Marshal(UpdateBankReferenceRequest{BankReference: bankReference})
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPatch,
		fmt.Sprintf("%s/payouts/%s/bank-reference", c.baseURL, payoutID),
		bytes.NewBuffer(body),
	)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to update bank reference: %d", resp.StatusCode)
	}
	return nil
}
