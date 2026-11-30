package repository

import (
	"github.com/femas66/product-service/internal/entity"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PurchaseRecordRepository stores and queries verified product purchases.
type PurchaseRecordRepository struct {
	Repository[entity.PurchaseRecord]
	Log *logrus.Logger
}

// NewPurchaseRecordRepository constructs a PurchaseRecordRepository.
func NewPurchaseRecordRepository(log *logrus.Logger) *PurchaseRecordRepository {
	return &PurchaseRecordRepository{Log: log}
}

// HasPurchased checks if the user has at least one verified purchase for the given product.
func (r *PurchaseRecordRepository) HasPurchased(db *gorm.DB, userID, productID uuid.UUID) (bool, error) {
	var total int64
	err := db.Model(new(entity.PurchaseRecord)).
		Where("user_id = ? AND product_id = ?", userID, productID).
		Count(&total).Error
	if err != nil {
		return false, err
	}
	return total > 0, nil
}

// Upsert records a verified purchase idempotently.
func (r *PurchaseRecordRepository) Upsert(db *gorm.DB, record *entity.PurchaseRecord) error {
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(record).Error
}
