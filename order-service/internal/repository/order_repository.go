package repository

import (
	"time"

	"github.com/femas66/order-service/internal/entity"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// OrderListFilter holds pagination and filtering options for orders.
type OrderListFilter struct {
	Page   int
	Size   int
	UserID string
	Status string
}

// OrderRepository handles Order persistence using Repository[entity.Order].
type OrderRepository struct {
	Repository[entity.Order]
	Log *logrus.Logger
}

// NewOrderRepository constructs an OrderRepository.
func NewOrderRepository(log *logrus.Logger) *OrderRepository {
	return &OrderRepository{Log: log}
}

// FindByIdWithDetails loads an order along with its line items and payment record.
func (r *OrderRepository) FindByIdWithDetails(db *gorm.DB, order *entity.Order, id any) error {
	return db.Preload("Items").Preload("Payment").Where("id = ?", id).Take(order).Error
}

// FindByIdempotencyKey looks up an existing order created with the same user and idempotency key.
func (r *OrderRepository) FindByIdempotencyKey(db *gorm.DB, order *entity.Order, userID uuid.UUID, key string) error {
	return db.Preload("Items").Preload("Payment").
		Where("user_id = ? AND idempotency_key = ?", userID, key).
		Take(order).Error
}

// Search queries paginated orders with preloaded items and payments.
func (r *OrderRepository) Search(db *gorm.DB, filter *OrderListFilter) ([]entity.Order, int64, error) {
	var orders []entity.Order
	if err := r.filterQuery(db, filter).
		Preload("Items").
		Preload("Payment").
		Order("created_at DESC").
		Offset((filter.Page - 1) * filter.Size).
		Limit(filter.Size).
		Find(&orders).Error; err != nil {
		return nil, 0, err
	}

	var total int64
	if err := r.filterQuery(db, filter).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	return orders, total, nil
}

// HasUserPurchasedProduct verifies whether a user has a paid/completed order containing the product.
func (r *OrderRepository) HasUserPurchasedProduct(db *gorm.DB, userID, productID uuid.UUID) (bool, string, time.Time, error) {
	var order entity.Order
	err := db.Model(new(entity.Order)).
		Select("orders.id, orders.completed_at, orders.paid_at, orders.created_at").
		Joins("INNER JOIN order_items ON order_items.order_id = orders.id").
		Where("orders.user_id = ? AND order_items.product_id = ? AND orders.status IN ?",
			userID, productID, []string{entity.OrderStatusPaid, entity.OrderStatusProcessing, entity.OrderStatusCompleted}).
		Order("orders.created_at DESC").
		Limit(1).
		Scan(&order).Error
	if err != nil {
		return false, "", time.Time{}, err
	}
	if order.ID == uuid.Nil {
		return false, "", time.Time{}, nil
	}
	purchasedAt := order.CreatedAt
	if order.CompletedAt != nil {
		purchasedAt = *order.CompletedAt
	} else if order.PaidAt != nil {
		purchasedAt = *order.PaidAt
	}
	return true, order.ID.String(), purchasedAt, nil
}

func (r *OrderRepository) filterQuery(db *gorm.DB, filter *OrderListFilter) *gorm.DB {
	query := db.Model(new(entity.Order))
	if filter == nil {
		return query
	}
	if filter.UserID != "" {
		query = query.Where("user_id = ?", filter.UserID)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	return query
}
