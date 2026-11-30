package model

import "time"

const (
	EventTypeNotificationSent   = "notification.sent"
	EventTypeNotificationFailed = "notification.failed"

	EventTypeUserRegistered = "user.registered"
	EventTypeUserCreated    = "user.created"
	EventTypeUserUpdated    = "user.updated"
	EventTypeUserDeleted    = "user.deleted"

	EventTypeOrderCreated   = "order.created"
	EventTypeOrderPaid      = "order.paid"
	EventTypeOrderCompleted = "order.completed"
	EventTypeOrderCancelled = "order.cancelled"
	EventTypePaymentFailed  = "payment.failed"
	EventTypePaymentExpired = "payment.expired"
)

// NotificationEvent represents an outbound Kafka event emitted by notification-service.
type NotificationEvent struct {
	EventID        string    `json:"event_id"`
	EventType      string    `json:"event_type"`
	NotificationID string    `json:"notification_id"`
	UserID         string    `json:"user_id"`
	Channel        string    `json:"channel"`
	Type           string    `json:"type"`
	Status         string    `json:"status"`
	OccurredAt     time.Time `json:"occurred_at"`
}

// GetId returns the notification ID for Kafka partitioning.
func (e *NotificationEvent) GetId() string {
	return e.NotificationID
}

// UserEvent represents user lifecycle events consumed from auth-service.
type UserEvent struct {
	EventID    string    `json:"event_id"`
	EventType  string    `json:"event_type"`
	UserID     string    `json:"user_id"`
	Email      string    `json:"email"`
	Name       string    `json:"name"`
	Role       string    `json:"role"`
	IsActive   bool      `json:"is_active"`
	OccurredAt time.Time `json:"occurred_at"`
}

// OrderEvent represents order/payment lifecycle events consumed from order-service.
type OrderEvent struct {
	EventID     string    `json:"event_id"`
	EventType   string    `json:"event_type"`
	OrderID     string    `json:"order_id"`
	OrderNumber string    `json:"order_number"`
	UserID      string    `json:"user_id"`
	Status      string    `json:"status"`
	TotalAmount int64     `json:"total_amount"`
	OccurredAt  time.Time `json:"occurred_at"`
}
