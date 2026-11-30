package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// OrderItem captures an immutable snapshot of a purchased product line item.
type OrderItem struct {
	ID           uuid.UUID `gorm:"type:uuid;primaryKey"`
	OrderID      uuid.UUID `gorm:"type:uuid;not null;index:idx_order_items_order_id"`
	ProductID    uuid.UUID `gorm:"type:uuid;not null;index:idx_order_items_product_id"`
	SellerID     uuid.UUID `gorm:"type:uuid;not null"`
	ProductName  string    `gorm:"type:varchar(200);not null"`
	ProductImage string    `gorm:"type:varchar(500)"`
	UnitPrice    int64     `gorm:"not null"`
	Quantity     int       `gorm:"not null"`
	Subtotal     int64     `gorm:"not null"`
	CreatedAt    time.Time `gorm:"not null"`
}

func (OrderItem) TableName() string {
	return "order_items"
}

func (i *OrderItem) BeforeCreate(_ *gorm.DB) error {
	if i.ID == uuid.Nil {
		i.ID = uuid.New()
	}
	return nil
}
