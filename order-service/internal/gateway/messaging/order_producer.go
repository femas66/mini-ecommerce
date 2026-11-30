package messaging

import (
	"context"
	"time"

	"github.com/femas66/order-service/internal/entity"
	"github.com/femas66/order-service/internal/model"
	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"github.com/sirupsen/logrus"
)

// OrderProducer publishes order and payment lifecycle events to Kafka.
type OrderProducer struct {
	Producer[*model.OrderEvent]
}

// NewOrderProducer constructs an OrderProducer.
func NewOrderProducer(writer *kafka.Writer, log *logrus.Logger) *OrderProducer {
	return &OrderProducer{
		Producer: Producer[*model.OrderEvent]{
			Writer: writer,
			Log:    log,
		},
	}
}

// SendOrderEvent builds and publishes an OrderEvent for the given order entity.
func (p *OrderProducer) SendOrderEvent(ctx context.Context, eventType string, order *entity.Order) {
	if p == nil || order == nil {
		return
	}

	items := make([]model.OrderEventItem, 0, len(order.Items))
	for _, it := range order.Items {
		items = append(items, model.OrderEventItem{
			ProductID: it.ProductID.String(),
			Quantity:  it.Quantity,
			UnitPrice: it.UnitPrice,
			Subtotal:  it.Subtotal,
		})
	}

	event := &model.OrderEvent{
		EventID:     uuid.NewString(),
		EventType:   eventType,
		OrderID:     order.ID.String(),
		OrderNumber: order.OrderNumber,
		UserID:      order.UserID.String(),
		Status:      order.Status,
		TotalAmount: order.TotalAmount,
		Items:       items,
		CompletedAt: order.CompletedAt,
		OccurredAt:  time.Now().UTC(),
	}

	_ = p.Send(ctx, eventType, event)
}
