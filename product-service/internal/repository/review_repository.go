package repository

import (
	"github.com/femas66/product-service/internal/entity"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// ReviewRepository handles Review persistence using Repository[entity.Review].
type ReviewRepository struct {
	Repository[entity.Review]
	Log *logrus.Logger
}

// NewReviewRepository constructs a ReviewRepository.
func NewReviewRepository(log *logrus.Logger) *ReviewRepository {
	return &ReviewRepository{Log: log}
}

// CountByProductAndUser checks whether a user already reviewed a product.
func (r *ReviewRepository) CountByProductAndUser(db *gorm.DB, productID, userID uuid.UUID) (int64, error) {
	var total int64
	err := db.Model(new(entity.Review)).
		Where("product_id = ? AND user_id = ?", productID, userID).
		Count(&total).Error
	return total, err
}

// ListByProduct queries paginated reviews for a product ordered newest first.
func (r *ReviewRepository) ListByProduct(db *gorm.DB, productID uuid.UUID, page, size int) ([]entity.Review, int64, error) {
	var reviews []entity.Review
	if err := db.Model(new(entity.Review)).
		Where("product_id = ?", productID).
		Order("reviewed_at DESC, created_at DESC").
		Offset((page - 1) * size).
		Limit(size).
		Find(&reviews).Error; err != nil {
		return nil, 0, err
	}

	var total int64
	if err := db.Model(new(entity.Review)).
		Where("product_id = ?", productID).
		Count(&total).Error; err != nil {
		return nil, 0, err
	}

	return reviews, total, nil
}

// CalculateStats computes average rating and total review count for a product.
func (r *ReviewRepository) CalculateStats(db *gorm.DB, productID uuid.UUID) (float64, int64, error) {
	var stats struct {
		AvgRating   float64
		ReviewCount int64
	}
	err := db.Model(new(entity.Review)).
		Select("COALESCE(AVG(rating), 0) AS avg_rating, COUNT(*) AS review_count").
		Where("product_id = ?", productID).
		Scan(&stats).Error
	return stats.AvgRating, stats.ReviewCount, err
}
