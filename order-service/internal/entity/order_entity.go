package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	OrderStatusPendingPayment = "pending_payment"
	OrderStatusPaid           = "paid"
	OrderStatusProcessing     = "processing"
	OrderStatusCompleted      = "completed"
	OrderStatusCancelled      = "cancelled"
	OrderStatusExpired        = "expired"
	OrderStatusPaymentFailed  = "payment_failed"
)

// Order represents a customer order aggregate in PostgreSQL.
type Order struct {
	ID              uuid.UUID      `gorm:"type:uuid;primaryKey"`
	OrderNumber     string         `gorm:"type:varchar(40);not null;uniqueIndex"`
	UserID          uuid.UUID      `gorm:"type:uuid;not null;index:idx_orders_user_id"`
	Status          string         `gorm:"type:varchar(30);not null;default:'pending_payment';index:idx_orders_status"`
	TotalAmount     int64          `gorm:"not null"`
	ShippingAddress string         `gorm:"type:text;not null"`
	Notes           string         `gorm:"type:text"`
	IdempotencyKey  string         `gorm:"type:varchar(100);index"`
	PaidAt          *time.Time     `gorm:"index"`
	CompletedAt     *time.Time     `gorm:"index"`
	CancelledAt     *time.Time     `gorm:"index"`
	CreatedAt       time.Time      `gorm:"not null"`
	UpdatedAt       time.Time      `gorm:"not null"`
	DeletedAt       gorm.DeletedAt `gorm:"index"`

	Items   []OrderItem `gorm:"foreignKey:OrderID;constraint:OnDelete:CASCADE"`
	Payment *Payment    `gorm:"foreignKey:OrderID;constraint:OnDelete:CASCADE"`
}

func (Order) TableName() string {
	return "orders"
}

func (o *Order) BeforeCreate(_ *gorm.DB) error {
	if o.ID == uuid.Nil {
		o.ID = uuid.New()
	}
	return nil
}
