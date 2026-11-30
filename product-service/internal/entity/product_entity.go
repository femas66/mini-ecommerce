package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Product represents the products table in PostgreSQL.
type Product struct {
	ID            uuid.UUID      `gorm:"type:uuid;primaryKey"`
	SellerID      uuid.UUID      `gorm:"type:uuid;not null;index:idx_products_seller_id"`
	Name          string         `gorm:"type:varchar(200);not null;index:idx_products_name"`
	Description   string         `gorm:"type:text;not null"`
	Price         int64          `gorm:"not null"`
	ImageURL      string         `gorm:"type:varchar(500);not null"`
	AverageRating float64        `gorm:"type:double precision;not null;default:0"`
	ReviewCount   int64          `gorm:"not null;default:0"`
	CreatedAt     time.Time      `gorm:"not null"`
	UpdatedAt     time.Time      `gorm:"not null"`
	DeletedAt     gorm.DeletedAt `gorm:"index"`
}

func (Product) TableName() string {
	return "products"
}

func (p *Product) BeforeCreate(_ *gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	return nil
}
