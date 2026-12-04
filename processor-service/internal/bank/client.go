package bank

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"syscall"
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

type CreatePayoutRequest struct {
	PayoutID string `json:"payout_id"`
	Amount   int64  `json:"amount"`
}

type CreatePayoutResponse struct {
	BankReference string `json:"bank_reference"`
	Status        string `json:"status"`
}

// Error classes for G6 routing.
var (
	ErrBusinessReject  = errors.New("bank_business_reject")
	ErrRetryablePreExec = errors.New("bank_retryable_pre_exec")
	ErrAmbiguous       = errors.New("bank_ambiguous")
)

type ClassifiedError struct {
	Class   error
	Status  int
	Message string
}

func (e *ClassifiedError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return e.Class.Error()
}

func (e *ClassifiedError) Unwrap() error { return e.Class }

func (c *Client) CreatePayout(ctx context.Context, req CreatePayoutRequest) (*CreatePayoutResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		c.baseURL+"/payouts",
		bytes.NewBuffer(body),
	)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Idempotency-Key", req.PayoutID)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, classifyTransportError(err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))

	if resp.StatusCode == http.StatusOK {
		var response CreatePayoutResponse
		if err := json.Unmarshal(respBody, &response); err != nil {
			return nil, &ClassifiedError{Class: ErrAmbiguous, Status: resp.StatusCode, Message: "decode response: " + err.Error()}
		}
		return &response, nil
	}

	return nil, classifyHTTPStatus(resp.StatusCode, string(respBody))
}

func classifyHTTPStatus(code int, body string) error {
	msg := fmt.Sprintf("bank returned status code: %d body=%s", code, body)
	switch {
	case code == http.StatusServiceUnavailable || code == http.StatusTooManyRequests:
		return &ClassifiedError{Class: ErrRetryablePreExec, Status: code, Message: msg}
	case code >= 400 && code < 500:
		return &ClassifiedError{Class: ErrBusinessReject, Status: code, Message: msg}
	case code == http.StatusGatewayTimeout || code >= 500:
		// 5xx after request was sent — ambiguous (may have executed).
		return &ClassifiedError{Class: ErrAmbiguous, Status: code, Message: msg}
	default:
		return &ClassifiedError{Class: ErrAmbiguous, Status: code, Message: msg}
	}
}

func classifyTransportError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return &ClassifiedError{Class: ErrAmbiguous, Message: err.Error()}
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return &ClassifiedError{Class: ErrAmbiguous, Message: err.Error()}
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return &ClassifiedError{Class: ErrAmbiguous, Message: err.Error()}
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		return &ClassifiedError{Class: ErrRetryablePreExec, Message: err.Error()}
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		if errors.Is(opErr.Err, syscall.ECONNREFUSED) {
			return &ClassifiedError{Class: ErrRetryablePreExec, Message: err.Error()}
		}
	}
	// Default: treat unknown transport failures as ambiguous (safer than FAILED).
	return &ClassifiedError{Class: ErrAmbiguous, Message: err.Error()}
}

func IsBusinessReject(err error) bool  { return errors.Is(err, ErrBusinessReject) }
func IsRetryablePreExec(err error) bool { return errors.Is(err, ErrRetryablePreExec) }
func IsAmbiguous(err error) bool        { return errors.Is(err, ErrAmbiguous) }

func IsTimeout(err error) bool {
	return IsAmbiguous(err)
}
