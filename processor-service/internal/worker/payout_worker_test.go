package worker

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"github.com/Bharat1Rajput/payoutX/processor-service/internal/bank"
	"github.com/Bharat1Rajput/payoutX/processor-service/internal/model"
)

type fakeBank struct {
	err  error
	resp *bank.CreatePayoutResponse
}

func (f *fakeBank) CreatePayout(context.Context, bank.CreatePayoutRequest) (*bank.CreatePayoutResponse, error) {
	return f.resp, f.err
}

type fakePub struct {
	mu   sync.Mutex
	msgs []struct {
		Topic string
		Key   string
		Body  []byte
	}
}

func (p *fakePub) Publish(ctx context.Context, key []byte, value []byte) error {
	return p.PublishTo(ctx, "", key, value)
}

func (p *fakePub) PublishTo(_ context.Context, topic string, key []byte, value []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.msgs = append(p.msgs, struct {
		Topic string
		Key   string
		Body  []byte
	}{topic, string(key), append([]byte(nil), value...)})
	return nil
}

func (p *fakePub) lastTopic() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.msgs) == 0 {
		return ""
	}
	return p.msgs[len(p.msgs)-1].Topic
}

func TestWorker_AmbiguousEmitsBankUnknown(t *testing.T) {
	pub := &fakePub{}
	w := &PayoutWorker{
		bankClient: &fakeBank{err: &bank.ClassifiedError{Class: bank.ErrAmbiguous, Message: "timeout"}},
		publisher:  pub,
	}
	err := w.ExecutePayout(context.Background(), WorkItem{PayoutID: "p1", Amount: 100})
	if err != nil {
		t.Fatal(err)
	}
	if pub.lastTopic() != model.TopicPayoutBankUnknown {
		t.Fatalf("topic=%s", pub.lastTopic())
	}
}

func TestWorker_BusinessRejectEmitsRejected(t *testing.T) {
	pub := &fakePub{}
	w := &PayoutWorker{
		bankClient: &fakeBank{err: &bank.ClassifiedError{Class: bank.ErrBusinessReject, Status: 422}},
		publisher:  pub,
	}
	if err := w.ExecutePayout(context.Background(), WorkItem{PayoutID: "p1", Amount: 100}); err != nil {
		t.Fatal(err)
	}
	if pub.lastTopic() != model.TopicPayoutBankRejected {
		t.Fatalf("topic=%s", pub.lastTopic())
	}
}

func TestWorker_RetryablePublishesRetry(t *testing.T) {
	pub := &fakePub{}
	w := &PayoutWorker{
		bankClient: &fakeBank{err: &bank.ClassifiedError{Class: bank.ErrRetryablePreExec, Status: 503}},
		publisher:  pub,
	}
	if err := w.ExecutePayout(context.Background(), WorkItem{PayoutID: "p1", Amount: 100, Attempt: 1}); err != nil {
		t.Fatal(err)
	}
	if pub.lastTopic() != model.TopicPayoutRetry {
		t.Fatalf("topic=%s", pub.lastTopic())
	}
	var evt model.PayoutRetryEvent
	body := pub.msgs[len(pub.msgs)-1].Body
	if err := json.Unmarshal(body, &evt); err != nil {
		t.Fatal(err)
	}
	if evt.Attempt != 2 {
		t.Fatalf("attempt=%d", evt.Attempt)
	}
}

func TestWorker_SuccessEmitsAccepted(t *testing.T) {
	pub := &fakePub{}
	w := &PayoutWorker{
		bankClient: &fakeBank{resp: &bank.CreatePayoutResponse{BankReference: "BANK-1", Status: "accepted"}},
		publisher:  pub,
	}
	if err := w.ExecutePayout(context.Background(), WorkItem{PayoutID: "p1", Amount: 100}); err != nil {
		t.Fatal(err)
	}
	if pub.lastTopic() != model.TopicPayoutBankAccepted {
		t.Fatalf("topic=%s want accepted (after processing)", pub.lastTopic())
	}
}
