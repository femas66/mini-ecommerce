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

// OrderConsumer consumes order-service order and payment lifecycle events.
type OrderConsumer struct {
	UseCase *usecase.NotificationUseCase
	Log     *logrus.Logger
}

// NewOrderConsumer constructs an OrderConsumer.
func NewOrderConsumer(uc *usecase.NotificationUseCase, log *logrus.Logger) *OrderConsumer {
	return &OrderConsumer{UseCase: uc, Log: log}
}

// Consume decodes OrderEvent messages and dispatches order/payment notifications.
func (c *OrderConsumer) Consume(ctx context.Context, message kafka.Message) error {
	var event model.OrderEvent
	if err := json.Unmarshal(message.Value, &event); err != nil {
		return fmt.Errorf("unmarshal order event: %w", err)
	}
	return c.UseCase.ProcessOrderEvent(ctx, &event)
}
