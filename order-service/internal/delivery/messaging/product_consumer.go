package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/femas66/order-service/internal/entity"
	"github.com/femas66/order-service/internal/model"
	"github.com/femas66/order-service/internal/repository"
	"github.com/segmentio/kafka-go"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// ProductConsumer consumes product lifecycle events from product-service
// and maintains local product price/title snapshots in order-service.
type ProductConsumer struct {
	DB                 *gorm.DB
	SnapshotRepository *repository.ProductSnapshotRepository
	Log                *logrus.Logger
}

// NewProductConsumer constructs a ProductConsumer.
func NewProductConsumer(db *gorm.DB, snapshotRepo *repository.ProductSnapshotRepository, log *logrus.Logger) *ProductConsumer {
	return &ProductConsumer{
		DB:                 db,
		SnapshotRepository: snapshotRepo,
		Log:                log,
	}
}

// Consume decodes ProductEvent messages and syncs product_snapshots idempotently.
func (c *ProductConsumer) Consume(ctx context.Context, message kafka.Message) error {
	var event model.ProductEvent
	if err := json.Unmarshal(message.Value, &event); err != nil {
		return fmt.Errorf("unmarshal product event: %w", err)
	}

	if event.ProductID == "" {
		return fmt.Errorf("missing product_id in product event")
	}

	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	switch event.EventType {
	case model.EventTypeProductCreated, model.EventTypeProductUpdated:
		updatedAt := event.OccurredAt
		if updatedAt.IsZero() {
			updatedAt = time.Now().UTC()
		}
		if err := c.SnapshotRepository.Upsert(tx, &entity.ProductSnapshot{
			ID:        event.ProductID,
			SellerID:  event.SellerID,
			Name:      event.Name,
			Price:     event.Price,
			ImageURL:  event.ImageURL,
			IsActive:  true,
			UpdatedAt: updatedAt,
		}); err != nil {
			return fmt.Errorf("upsert product snapshot: %w", err)
		}
	case model.EventTypeProductDeleted:
		if err := c.SnapshotRepository.MarkDeleted(tx, event.ProductID); err != nil {
			return fmt.Errorf("mark product snapshot deleted: %w", err)
		}
	default:
		return nil
	}

	if err := tx.Commit().Error; err != nil {
		return fmt.Errorf("commit product consumer tx: %w", err)
	}

	c.Log.WithFields(logrus.Fields{
		"event_type": event.EventType,
		"product_id": event.ProductID,
	}).Info("synced product snapshot from product event")

	return nil
}
