package repository

import (
	"strings"

	"github.com/femas66/product-service/internal/entity"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// ProductListFilter holds pagination and filter parameters for searching products.
type ProductListFilter struct {
	Page     int
	Size     int
	Search   string
	MinPrice *int64
	MaxPrice *int64
}

// ProductRepository handles Product persistence using Repository[entity.Product].
type ProductRepository struct {
	Repository[entity.Product]
	Log *logrus.Logger
}

// NewProductRepository constructs a ProductRepository.
func NewProductRepository(log *logrus.Logger) *ProductRepository {
	return &ProductRepository{Log: log}
}

// Search queries paginated products with optional search and price range filters.
func (r *ProductRepository) Search(db *gorm.DB, filter *ProductListFilter) ([]entity.Product, int64, error) {
	var products []entity.Product
	if err := r.filterQuery(db, filter).
		Order("created_at DESC").
		Offset((filter.Page - 1) * filter.Size).
		Limit(filter.Size).
		Find(&products).Error; err != nil {
		return nil, 0, err
	}

	var total int64
	if err := r.filterQuery(db, filter).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	return products, total, nil
}

// UpdateRatingStats persists recalculated average_rating and review_count on a product.
func (r *ProductRepository) UpdateRatingStats(db *gorm.DB, productID uuid.UUID, avgRating float64, reviewCount int64) error {
	return db.Model(new(entity.Product)).
		Where("id = ?", productID).
		Updates(map[string]any{
			"average_rating": avgRating,
			"review_count":   reviewCount,
		}).Error
}

func (r *ProductRepository) filterQuery(db *gorm.DB, filter *ProductListFilter) *gorm.DB {
	query := db.Model(new(entity.Product))
	if filter == nil {
		return query
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		pattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(name) LIKE ? OR LOWER(description) LIKE ?", pattern, pattern)
	}
	if filter.MinPrice != nil {
		query = query.Where("price >= ?", *filter.MinPrice)
	}
	if filter.MaxPrice != nil {
		query = query.Where("price <= ?", *filter.MaxPrice)
	}
	return query
}
