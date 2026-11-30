package messaging

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/femas66/notification-service/internal/model"
	"github.com/femas66/notification-service/internal/usecase"
	"github.com/segmentio/kafka-go"
	"github.com/sirupsen/logrus"
)

// UserConsumer consumes auth-service user lifecycle events.
type UserConsumer struct {
	UseCase *usecase.NotificationUseCase
	Log     *logrus.Logger
}

// NewUserConsumer constructs a UserConsumer.
func NewUserConsumer(uc *usecase.NotificationUseCase, log *logrus.Logger) *UserConsumer {
	return &UserConsumer{UseCase: uc, Log: log}
}

// Consume decodes UserEvent messages and delegates contact sync & welcome notifications.
func (c *UserConsumer) Consume(ctx context.Context, message kafka.Message) error {
	var event model.UserEvent
	if err := json.Unmarshal(message.Value, &event); err != nil {
		return fmt.Errorf("unmarshal user event: %w", err)
	}
	return c.UseCase.ProcessUserEvent(ctx, &event)
}
