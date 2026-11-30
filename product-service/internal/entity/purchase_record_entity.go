package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// PurchaseRecord stores verified completed purchases synced from order-service
// via Kafka events or gRPC verification so reviews can be validated reliably.
type PurchaseRecord struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey"`
	UserID      uuid.UUID `gorm:"type:uuid;not null;index:idx_purchase_user_product"`
	ProductID   uuid.UUID `gorm:"type:uuid;not null;index:idx_purchase_user_product"`
	OrderID     string    `gorm:"type:varchar(100);not null"`
	PurchasedAt time.Time `gorm:"not null"`
	CreatedAt   time.Time `gorm:"not null"`
}

func (PurchaseRecord) TableName() string {
	return "purchase_records"
}

func (p *PurchaseRecord) BeforeCreate(_ *gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	if p.PurchasedAt.IsZero() {
		p.PurchasedAt = time.Now().UTC()
	}
	return nil
}
