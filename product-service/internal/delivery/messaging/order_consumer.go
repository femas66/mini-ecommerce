package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/femas66/product-service/internal/entity"
	"github.com/femas66/product-service/internal/model"
	"github.com/femas66/product-service/internal/repository"
	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// OrderConsumer consumes order.completed events from order-service
// and records verified purchases so customers can review purchased products.
type OrderConsumer struct {
	DB                 *gorm.DB
	PurchaseRepository *repository.PurchaseRecordRepository
	Log                *logrus.Logger
}

// NewOrderConsumer constructs an OrderConsumer.
func NewOrderConsumer(db *gorm.DB, purchaseRepo *repository.PurchaseRecordRepository, log *logrus.Logger) *OrderConsumer {
	return &OrderConsumer{
		DB:                 db,
		PurchaseRepository: purchaseRepo,
		Log:                log,
	}
}

// Consume decodes OrderCompletedEvent messages and stores PurchaseRecord entries idempotently.
func (c *OrderConsumer) Consume(ctx context.Context, message kafka.Message) error {
	var event model.OrderCompletedEvent
	if err := json.Unmarshal(message.Value, &event); err != nil {
		return fmt.Errorf("unmarshal order event: %w", err)
	}

	if event.EventType != "" && event.EventType != model.EventTypeOrderCompleted {
		return nil
	}

	userID, err := uuid.Parse(event.UserID)
	if err != nil {
		return fmt.Errorf("invalid user_id in order event: %w", err)
	}

	purchasedAt := event.CompletedAt
	if purchasedAt.IsZero() {
		purchasedAt = time.Now().UTC()
	}

	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	for _, item := range event.Items {
		productID, parseErr := uuid.Parse(item.ProductID)
		if parseErr != nil {
			return fmt.Errorf("invalid product_id in order event: %w", parseErr)
		}

		record := &entity.PurchaseRecord{
			ID:          uuid.New(),
			UserID:      userID,
			ProductID:   productID,
			OrderID:     event.OrderID,
			PurchasedAt: purchasedAt,
		}
		if err := c.PurchaseRepository.Upsert(tx, record); err != nil {
			return fmt.Errorf("upsert purchase record: %w", err)
		}
	}

	if err := tx.Commit().Error; err != nil {
		return fmt.Errorf("commit order consumer tx: %w", err)
	}

	c.Log.WithFields(logrus.Fields{
		"order_id": event.OrderID,
		"user_id":  event.UserID,
		"items":    len(event.Items),
	}).Info("recorded verified purchases from order event")

	return nil
}
