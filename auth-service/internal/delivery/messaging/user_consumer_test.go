package messaging_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/femas66/auth-service/internal/delivery/messaging"
	"github.com/femas66/auth-service/internal/model"
	"github.com/femas66/mini-ecommerce/pkg/logger"
	"github.com/segmentio/kafka-go"
)

func TestUserConsumerConsume(t *testing.T) {
	log := logger.New("auth-worker-test", "error", "test")
	consumer := messaging.NewUserConsumer(log)

	payload, err := json.Marshal(model.UserEvent{
		EventID:    "evt-1",
		EventType:  model.EventTypeUserRegistered,
		UserID:     "user-1",
		Email:      "buyer@example.com",
		Name:       "Buyer",
		Role:       "member",
		IsActive:   true,
		OccurredAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}

	if err := consumer.Consume(context.Background(), kafka.Message{Value: payload}); err != nil {
		t.Fatalf("expected nil error on valid event, got %v", err)
	}

	if err := consumer.Consume(context.Background(), kafka.Message{Value: []byte("not-json")}); err == nil {
		t.Fatal("expected error on invalid json payload")
	}
}
