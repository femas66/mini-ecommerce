package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	PaymentStatusPending   = "pending"
	PaymentStatusPaid      = "paid"
	PaymentStatusFailed    = "failed"
	PaymentStatusExpired   = "expired"
	PaymentStatusCancelled = "cancelled"

	PaymentMethodVirtualAccount = "virtual_account"
	PaymentMethodEWallet        = "ewallet"
	PaymentMethodQRIS           = "qris"
)

// Payment represents a simulated payment gateway transaction for an order.
type Payment struct {
	ID                  uuid.UUID  `gorm:"type:uuid;primaryKey"`
	OrderID             uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex"`
	UserID              uuid.UUID  `gorm:"type:uuid;not null;index:idx_payments_user_id"`
	ExternalTxID        string     `gorm:"type:varchar(80);not null;uniqueIndex"`
	Method              string     `gorm:"type:varchar(30);not null"`
	Channel             string     `gorm:"type:varchar(30);not null"`
	Amount              int64      `gorm:"not null"`
	Currency            string     `gorm:"type:varchar(10);not null;default:'IDR'"`
	Status              string     `gorm:"type:varchar(20);not null;default:'pending';index:idx_payments_status"`
	VirtualAccountNo    string     `gorm:"type:varchar(50)"`
	QRString            string     `gorm:"type:text"`
	PaymentURL          string     `gorm:"type:varchar(500)"`
	Instructions        string     `gorm:"type:text"`
	FailureReason       string     `gorm:"type:varchar(255)"`
	LastWebhookPayload  string     `gorm:"type:text"`
	ExpiresAt           time.Time  `gorm:"not null;index"`
	PaidAt              *time.Time `gorm:"index"`
	CreatedAt           time.Time  `gorm:"not null"`
	UpdatedAt           time.Time  `gorm:"not null"`
}

func (Payment) TableName() string {
	return "payments"
}

func (p *Payment) BeforeCreate(_ *gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	return nil
}
