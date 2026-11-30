package messaging

import (
	"context"
	"time"

	"github.com/femas66/notification-service/internal/entity"
	"github.com/femas66/notification-service/internal/model"
	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"github.com/sirupsen/logrus"
)

// NotificationProducer publishes outbound notification lifecycle events to Kafka.
type NotificationProducer struct {
	Producer[*model.NotificationEvent]
}

// NewNotificationProducer constructs a NotificationProducer.
func NewNotificationProducer(writer *kafka.Writer, log *logrus.Logger) *NotificationProducer {
	return &NotificationProducer{
		Producer: Producer[*model.NotificationEvent]{
			Writer: writer,
			Log:    log,
		},
	}
}

// SendNotificationEvent builds and publishes a NotificationEvent.
func (p *NotificationProducer) SendNotificationEvent(ctx context.Context, eventType string, n *entity.Notification) {
	if p == nil || n == nil {
		return
	}

	event := &model.NotificationEvent{
		EventID:        uuid.NewString(),
		EventType:      eventType,
		NotificationID: n.ID.String(),
		UserID:         n.UserID.String(),
		Channel:        n.Channel,
		Type:           n.Type,
		Status:         n.Status,
		OccurredAt:     time.Now().UTC(),
	}

	_ = p.Send(ctx, eventType, event)
}
