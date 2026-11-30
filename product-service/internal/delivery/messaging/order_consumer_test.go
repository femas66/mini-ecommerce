package messaging_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/femas66/mini-ecommerce/pkg/logger"
	"github.com/femas66/product-service/internal/delivery/messaging"
	"github.com/femas66/product-service/internal/entity"
	"github.com/femas66/product-service/internal/model"
	"github.com/femas66/product-service/internal/repository"
	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestOrderConsumerConsumeAndIdempotency(t *testing.T) {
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

	if err := db.AutoMigrate(&entity.PurchaseRecord{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_records_unique ON purchase_records (user_id, product_id, order_id)`).Error; err != nil {
		t.Fatalf("create unique index: %v", err)
	}

	log := logger.New("product-worker-test", "error", "test")
	repo := repository.NewPurchaseRecordRepository(log)
	consumer := messaging.NewOrderConsumer(db, repo, log)

	userID := uuid.New()
	productID1 := uuid.New()
	productID2 := uuid.New()

	payload, err := json.Marshal(model.OrderCompletedEvent{
		EventID:   "evt-order-1",
		EventType: model.EventTypeOrderCompleted,
		OrderID:   "order-1001",
		UserID:    userID.String(),
		Items: []model.OrderCompletedItem{
			{ProductID: productID1.String(), Quantity: 1},
			{ProductID: productID2.String(), Quantity: 2},
		},
		CompletedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}

	msg := kafka.Message{Value: payload}
	if err := consumer.Consume(context.Background(), msg); err != nil {
		t.Fatalf("consume failed: %v", err)
	}
	// Replay same message to verify idempotency
	if err := consumer.Consume(context.Background(), msg); err != nil {
		t.Fatalf("idempotent replay failed: %v", err)
	}

	ok1, err := repo.HasPurchased(db, userID, productID1)
	if err != nil || !ok1 {
		t.Fatalf("expected user to have purchased product 1 (ok=%v, err=%v)", ok1, err)
	}
	ok2, err := repo.HasPurchased(db, userID, productID2)
	if err != nil || !ok2 {
		t.Fatalf("expected user to have purchased product 2 (ok=%v, err=%v)", ok2, err)
	}

	if err := consumer.Consume(context.Background(), kafka.Message{Value: []byte("{invalid")}); err == nil {
		t.Fatal("expected error on invalid json")
	}
}
