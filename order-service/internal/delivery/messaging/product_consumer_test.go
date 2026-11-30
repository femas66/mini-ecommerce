package messaging_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/femas66/mini-ecommerce/pkg/logger"
	"github.com/femas66/order-service/internal/delivery/messaging"
	"github.com/femas66/order-service/internal/entity"
	"github.com/femas66/order-service/internal/model"
	"github.com/femas66/order-service/internal/repository"
	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestProductConsumerLifecycle(t *testing.T) {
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

	if err := db.AutoMigrate(&entity.ProductSnapshot{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}

	log := logger.New("order-worker-test", "error", "test")
	repo := repository.NewProductSnapshotRepository(log)
	consumer := messaging.NewProductConsumer(db, repo, log)

	pid := uuid.NewString()
	sid := uuid.NewString()

	// 1. product.created
	createdPayload, _ := json.Marshal(model.ProductEvent{
		EventID:    "evt-1",
		EventType:  model.EventTypeProductCreated,
		ProductID:  pid,
		SellerID:   sid,
		Name:       "Kopi Gayo",
		Price:      85000,
		ImageURL:   "/uploads/products/kopi.png",
		OccurredAt: time.Now().UTC(),
	})
	if err := consumer.Consume(context.Background(), kafka.Message{Value: createdPayload}); err != nil {
		t.Fatalf("consume product.created failed: %v", err)
	}

	snaps, err := repo.FindActiveByIDs(db, []string{pid})
	if err != nil || len(snaps) != 1 || snaps[pid].Price != 85000 {
		t.Fatalf("expected synced snapshot with price 85000, got %+v (err=%v)", snaps, err)
	}

	// 2. product.updated
	updatedPayload, _ := json.Marshal(model.ProductEvent{
		EventID:    "evt-2",
		EventType:  model.EventTypeProductUpdated,
		ProductID:  pid,
		SellerID:   sid,
		Name:       "Kopi Gayo Reserve",
		Price:      95000,
		ImageURL:   "/uploads/products/kopi2.png",
		OccurredAt: time.Now().UTC(),
	})
	if err := consumer.Consume(context.Background(), kafka.Message{Value: updatedPayload}); err != nil {
		t.Fatalf("consume product.updated failed: %v", err)
	}
	snaps, _ = repo.FindActiveByIDs(db, []string{pid})
	if snaps[pid].Price != 95000 || snaps[pid].Name != "Kopi Gayo Reserve" {
		t.Fatalf("expected updated snapshot, got %+v", snaps[pid])
	}

	// 3. product.deleted deactivates snapshot
	deletedPayload, _ := json.Marshal(model.ProductEvent{
		EventID:   "evt-3",
		EventType: model.EventTypeProductDeleted,
		ProductID: pid,
	})
	if err := consumer.Consume(context.Background(), kafka.Message{Value: deletedPayload}); err != nil {
		t.Fatalf("consume product.deleted failed: %v", err)
	}
	snaps, _ = repo.FindActiveByIDs(db, []string{pid})
	if len(snaps) != 0 {
		t.Fatalf("expected deactivated snapshot not in active query, got %+v", snaps)
	}

	if err := consumer.Consume(context.Background(), kafka.Message{Value: []byte("not-json")}); err == nil {
		t.Fatal("expected error on invalid json")
	}
}
