package repository

import (
	"github.com/femas66/order-service/internal/entity"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// PaymentRepository handles Payment persistence using Repository[entity.Payment].
type PaymentRepository struct {
	Repository[entity.Payment]
	Log *logrus.Logger
}

// NewPaymentRepository constructs a PaymentRepository.
func NewPaymentRepository(log *logrus.Logger) *PaymentRepository {
	return &PaymentRepository{Log: log}
}

// FindByOrderID finds the payment associated with an order.
func (r *PaymentRepository) FindByOrderID(db *gorm.DB, payment *entity.Payment, orderID any) error {
	return db.Where("order_id = ?", orderID).Take(payment).Error
}

// FindByExternalTxID finds a payment by its simulated gateway external transaction ID.
func (r *PaymentRepository) FindByExternalTxID(db *gorm.DB, payment *entity.Payment, externalTxID string) error {
	return db.Where("external_tx_id = ?", externalTxID).Take(payment).Error
}
