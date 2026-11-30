package messaging

import (
	"context"
	"time"

	"github.com/femas66/product-service/internal/entity"
	"github.com/femas66/product-service/internal/model"
	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"github.com/sirupsen/logrus"
)

// ProductProducer publishes product domain events to Kafka.
type ProductProducer struct {
	Producer[*model.ProductEvent]
}

// NewProductProducer constructs a ProductProducer.
func NewProductProducer(writer *kafka.Writer, log *logrus.Logger) *ProductProducer {
	return &ProductProducer{
		Producer: Producer[*model.ProductEvent]{
			Writer: writer,
			Log:    log,
		},
	}
}

// SendProductEvent builds and publishes a ProductEvent for the given product entity.
func (p *ProductProducer) SendProductEvent(ctx context.Context, eventType string, product *entity.Product) {
	if p == nil || product == nil {
		return
	}

	event := &model.ProductEvent{
		EventID:       uuid.NewString(),
		EventType:     eventType,
		ProductID:     product.ID.String(),
		SellerID:      product.SellerID.String(),
		Name:          product.Name,
		Price:         product.Price,
		ImageURL:      product.ImageURL,
		AverageRating: product.AverageRating,
		ReviewCount:   product.ReviewCount,
		OccurredAt:    time.Now().UTC(),
	}

	_ = p.Send(ctx, eventType, event)
}
