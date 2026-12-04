package port

import "context"

type EventPublisher interface {
	Publish(ctx context.Context, key []byte, value []byte) error
	PublishTo(ctx context.Context, topic string, key []byte, value []byte) error
}
