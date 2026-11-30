package messaging_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/femas66/mini-ecommerce/pkg/logger"
	"github.com/femas66/mini-ecommerce/pkg/validator"
	"github.com/femas66/notification-service/internal/config"
	"github.com/femas66/notification-service/internal/delivery/messaging"
	"github.com/femas66/notification-service/internal/entity"
	"github.com/femas66/notification-service/internal/model"
	"github.com/femas66/notification-service/internal/repository"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestUserAndOrderConsumers(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql.DB: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := db.AutoMigrate(&entity.Notification{}, &entity.UserContact{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	_ = db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_notifications_source_event_channel ON notifications (source_event_id, channel) WHERE source_event_id <> '' AND deleted_at IS NULL`).Error

	mr := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	log := logger.New("notification-worker-test", "error", "test")
	uc := config.BuildUseCase(&config.BootstrapConfig{
		DB:       db,
		Redis:    redisClient,
		Log:      log,
		Validate: validator.New(),
	})

	userConsumer := messaging.NewUserConsumer(uc, log)
	orderConsumer := messaging.NewOrderConsumer(uc, log)

	uid := uuid.NewString()
	userEventBytes, _ := json.Marshal(model.UserEvent{
		EventID:    "evt-user-1",
		EventType:  model.EventTypeUserRegistered,
		UserID:     uid,
		Email:      "Buyer@Example.com",
		Name:       "Buyer One",
		Role:       "member",
		IsActive:   true,
		OccurredAt: time.Now().UTC(),
	})

	// Consume twice to verify idempotency
	if err := userConsumer.Consume(context.Background(), kafka.Message{Value: userEventBytes}); err != nil {
		t.Fatalf("consume user.registered: %v", err)
	}
	if err := userConsumer.Consume(context.Background(), kafka.Message{Value: userEventBytes}); err != nil {
		t.Fatalf("replay user.registered: %v", err)
	}

	// Verify contact synced
	contactRepo := repository.NewUserContactRepository(log)
	contact := new(entity.UserContact)
	if err := contactRepo.FindByUserID(db, contact, uid); err != nil || contact.Email != "buyer@example.com" {
		t.Fatalf("expected synced contact buyer@example.com, got %+v (err=%v)", contact, err)
	}

	// Consume order.paid event
	orderID := uuid.NewString()
	orderEventBytes, _ := json.Marshal(model.OrderEvent{
		EventID:     "evt-order-1",
		EventType:   model.EventTypeOrderPaid,
		OrderID:     orderID,
		OrderNumber: "ORD-20261201-ABC123",
		UserID:      uid,
		Status:      "paid",
		TotalAmount: 290000,
		OccurredAt:  time.Now().UTC(),
	})
	if err := orderConsumer.Consume(context.Background(), kafka.Message{Value: orderEventBytes}); err != nil {
		t.Fatalf("consume order.paid: %v", err)
	}

	// Expect 2 in_app (welcome + order.paid) and 2 email (welcome + order.paid)
	var total int64
	db.Model(&entity.Notification{}).Where("user_id = ?", uid).Count(&total)
	if total != 4 {
		t.Fatalf("expected 4 total notifications (2 in_app + 2 email), got %d", total)
	}

	unread, err := uc.UnreadCount(context.Background(), uid)
	if err != nil || unread.UnreadCount != 2 {
		t.Fatalf("expected 2 unread in_app notifications, got %+v (err=%v)", unread, err)
	}
}
