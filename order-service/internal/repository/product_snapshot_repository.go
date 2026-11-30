package repository

import (
	"github.com/femas66/order-service/internal/entity"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ProductSnapshotRepository maintains local product price/title snapshots synced from product-service.
type ProductSnapshotRepository struct {
	Repository[entity.ProductSnapshot]
	Log *logrus.Logger
}

// NewProductSnapshotRepository constructs a ProductSnapshotRepository.
func NewProductSnapshotRepository(log *logrus.Logger) *ProductSnapshotRepository {
	return &ProductSnapshotRepository{Log: log}
}

// Upsert inserts or updates a product snapshot by product ID.
func (r *ProductSnapshotRepository) Upsert(db *gorm.DB, snapshot *entity.ProductSnapshot) error {
	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{"seller_id", "name", "price", "image_url", "is_active", "updated_at"}),
	}).Create(snapshot).Error
}

// MarkDeleted deactivates a product snapshot when product.deleted is received.
func (r *ProductSnapshotRepository) MarkDeleted(db *gorm.DB, productID string) error {
	return db.Model(new(entity.ProductSnapshot)).
		Where("id = ?", productID).
		Update("is_active", false).Error
}

// FindActiveByIDs loads active product snapshots for a slice of product IDs.
func (r *ProductSnapshotRepository) FindActiveByIDs(db *gorm.DB, ids []string) (map[string]entity.ProductSnapshot, error) {
	var snapshots []entity.ProductSnapshot
	if err := db.Where("id IN ? AND is_active = ?", ids, true).Find(&snapshots).Error; err != nil {
		return nil, err
	}
	res := make(map[string]entity.ProductSnapshot, len(snapshots))
	for _, s := range snapshots {
		res[s.ID] = s
	}
	return res, nil
}
