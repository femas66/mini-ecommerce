package messaging

import (
	"context"
	"time"

	"github.com/femas66/auth-service/internal/entity"
	"github.com/femas66/auth-service/internal/model"
	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"github.com/sirupsen/logrus"
)

// UserProducer publishes user domain events to Kafka.
type UserProducer struct {
	Producer[*model.UserEvent]
}

// NewUserProducer constructs a UserProducer.
func NewUserProducer(writer *kafka.Writer, log *logrus.Logger) *UserProducer {
	return &UserProducer{
		Producer: Producer[*model.UserEvent]{
			Writer: writer,
			Log:    log,
		},
	}
}

// SendUserEvent builds and publishes a UserEvent for the given user entity.
func (p *UserProducer) SendUserEvent(ctx context.Context, eventType string, user *entity.User) {
	if p == nil || user == nil {
		return
	}

	event := &model.UserEvent{
		EventID:    uuid.NewString(),
		EventType:  eventType,
		UserID:     user.ID.String(),
		Email:      user.Email,
		Name:       user.Name,
		Role:       user.Role,
		IsActive:   user.IsActive,
		OccurredAt: time.Now().UTC(),
	}

	_ = p.Send(ctx, eventType, event)
}
