package messaging

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/femas66/auth-service/internal/model"
	"github.com/segmentio/kafka-go"
	"github.com/sirupsen/logrus"
)

// UserConsumer handles incoming user lifecycle events from Kafka.
type UserConsumer struct {
	log *logrus.Logger
}

// NewUserConsumer creates a UserConsumer instance.
func NewUserConsumer(log *logrus.Logger) *UserConsumer {
	return &UserConsumer{log: log}
}

// Consume decodes and processes a UserEvent Kafka message.
func (c *UserConsumer) Consume(_ context.Context, message kafka.Message) error {
	var event model.UserEvent
	if err := json.Unmarshal(message.Value, &event); err != nil {
		return fmt.Errorf("unmarshal user event: %w", err)
	}

	c.log.WithFields(logrus.Fields{
		"event_id":   event.EventID,
		"event_type": event.EventType,
		"user_id":    event.UserID,
		"email":      event.Email,
		"role":       event.Role,
		"is_active":  event.IsActive,
	}).Info("received user event")

	return nil
}
