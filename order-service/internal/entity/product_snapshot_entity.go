package entity

import "time"

// ProductSnapshot stores local product price/title replicas synced from product-service via Kafka.
type ProductSnapshot struct {
	ID        string    `gorm:"type:uuid;primaryKey"`
	SellerID  string    `gorm:"type:uuid;not null"`
	Name      string    `gorm:"type:varchar(200);not null"`
	Price     int64     `gorm:"not null"`
	ImageURL  string    `gorm:"type:varchar(500)"`
	IsActive  bool      `gorm:"not null;default:true"`
	UpdatedAt time.Time `gorm:"not null"`
}

func (ProductSnapshot) TableName() string {
	return "product_snapshots"
}
