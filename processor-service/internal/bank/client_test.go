package bank

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClassify_BusinessReject4xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Idempotency-Key") == "" {
			t.Fatalf("missing Idempotency-Key")
		}
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":"invalid account"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, time.Second)
	_, err := c.CreatePayout(context.Background(), CreatePayoutRequest{PayoutID: "p1", Amount: 100})
	if !IsBusinessReject(err) {
		t.Fatalf("want business reject, got %v", err)
	}
}

func TestClassify_Retryable503(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	c := NewClient(srv.URL, time.Second)
	_, err := c.CreatePayout(context.Background(), CreatePayoutRequest{PayoutID: "p1", Amount: 100})
	if !IsRetryablePreExec(err) {
		t.Fatalf("want retryable, got %v", err)
	}
}

func TestClassify_Ambiguous5xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	c := NewClient(srv.URL, time.Second)
	_, err := c.CreatePayout(context.Background(), CreatePayoutRequest{PayoutID: "p1", Amount: 100})
	if !IsAmbiguous(err) {
		t.Fatalf("want ambiguous, got %v", err)
	}
}

func TestClassify_AmbiguousTimeout(t *testing.T) {
	err := classifyTransportError(context.DeadlineExceeded)
	if !IsAmbiguous(err) {
		t.Fatalf("want ambiguous for deadline, got %v", err)
	}
	err = classifyTransportError(io.EOF)
	if !IsAmbiguous(err) {
		t.Fatalf("want ambiguous for EOF, got %v", err)
	}
	if !errors.Is(err, ErrAmbiguous) {
		t.Fatalf("unwrap")
	}
}
