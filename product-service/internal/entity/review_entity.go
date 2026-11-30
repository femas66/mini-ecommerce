package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Review represents a verified customer product review and rating.
type Review struct {
	ID          uuid.UUID      `gorm:"type:uuid;primaryKey"`
	ProductID   uuid.UUID      `gorm:"type:uuid;not null;index:idx_reviews_product_id"`
	UserID      uuid.UUID      `gorm:"type:uuid;not null;index:idx_reviews_user_id"`
	Rating      int            `gorm:"not null"`
	Description string         `gorm:"type:text;not null"`
	ReviewedAt  time.Time      `gorm:"not null"`
	CreatedAt   time.Time      `gorm:"not null"`
	UpdatedAt   time.Time      `gorm:"not null"`
	DeletedAt   gorm.DeletedAt `gorm:"index"`
}

func (Review) TableName() string {
	return "reviews"
}

func (r *Review) BeforeCreate(_ *gorm.DB) error {
	if r.ID == uuid.Nil {
		r.ID = uuid.New()
	}
	if r.ReviewedAt.IsZero() {
		r.ReviewedAt = time.Now().UTC()
	}
	return nil
}
