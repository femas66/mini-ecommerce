package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	ChannelInApp = "in_app"
	ChannelEmail = "email"

	StatusPending = "pending"
	StatusSent    = "sent"
	StatusFailed  = "failed"

	TypeWelcome         = "user.welcome"
	TypeOrderCreated    = "order.created"
	TypeOrderPaid       = "order.paid"
	TypeOrderCompleted  = "order.completed"
	TypeOrderCancelled  = "order.cancelled"
	TypePaymentFailed   = "payment.failed"
	TypePaymentExpired  = "payment.expired"
	TypeSystemBroadcast = "system.announcement"
)

// Notification represents a persisted user notification across channels (in_app / email).
type Notification struct {
	ID             uuid.UUID      `gorm:"type:uuid;primaryKey"`
	UserID         uuid.UUID      `gorm:"type:uuid;not null;index:idx_notifications_user_id"`
	RecipientEmail string         `gorm:"type:varchar(255)"`
	Channel        string         `gorm:"type:varchar(20);not null;default:'in_app';index:idx_notifications_channel"`
	Type           string         `gorm:"type:varchar(50);not null;index:idx_notifications_type"`
	Title          string         `gorm:"type:varchar(255);not null"`
	Message        string         `gorm:"type:text;not null"`
	ReferenceID    string         `gorm:"type:varchar(100);index"`
	SourceEventID  string         `gorm:"type:varchar(100);index"`
	Status         string         `gorm:"type:varchar(20);not null;default:'pending';index:idx_notifications_status"`
	ErrorMessage   string         `gorm:"type:varchar(255)"`
	IsRead         bool           `gorm:"not null;default:false;index:idx_notifications_is_read"`
	ReadAt         *time.Time     `gorm:"index"`
	SentAt         *time.Time     `gorm:"index"`
	CreatedAt      time.Time      `gorm:"not null"`
	UpdatedAt      time.Time      `gorm:"not null"`
	DeletedAt      gorm.DeletedAt `gorm:"index"`
}

func (Notification) TableName() string {
	return "notifications"
}

func (n *Notification) BeforeCreate(_ *gorm.DB) error {
	if n.ID == uuid.Nil {
		n.ID = uuid.New()
	}
	return nil
}
