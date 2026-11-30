package messaging

import (
	"context"
	"encoding/json"
	"time"

	"github.com/femas66/notification-service/internal/model"
	"github.com/segmentio/kafka-go"
	"github.com/sirupsen/logrus"
)

// Producer is a generic Kafka message producer.
type Producer[T model.Event] struct {
	Writer *kafka.Writer
	Log    *logrus.Logger
}

// Send marshals an event payload to JSON and writes it to Kafka.
// When Writer is nil (Kafka disabled), it safely returns nil.
func (p *Producer[T]) Send(ctx context.Context, eventType string, event T) error {
	if p == nil || p.Writer == nil {
		return nil
	}

	payload, err := json.Marshal(event)
	if err != nil {
		p.Log.WithError(err).WithField("event_type", eventType).Warn("failed to marshal event")
		return err
	}

	pubCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	key := event.GetId()
	msg := kafka.Message{
		Key:   []byte(key),
		Value: payload,
		Headers: []kafka.Header{
			{Key: "event_type", Value: []byte(eventType)},
		},
	}

	if err := p.Writer.WriteMessages(pubCtx, msg); err != nil {
		p.Log.WithError(err).WithFields(logrus.Fields{
			"event_type": eventType,
			"key":        key,
		}).Warn("failed to publish kafka message")
		return err
	}

	return nil
}
