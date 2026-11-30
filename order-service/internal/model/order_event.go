package model

import "time"

const (
	EventTypeOrderCreated   = "order.created"
	EventTypeOrderPaid      = "order.paid"
	EventTypeOrderCompleted = "order.completed"
	EventTypeOrderCancelled = "order.cancelled"
	EventTypePaymentFailed  = "payment.failed"
	EventTypePaymentExpired = "payment.expired"

	EventTypeProductCreated = "product.created"
	EventTypeProductUpdated = "product.updated"
	EventTypeProductDeleted = "product.deleted"
)

// OrderEventItem represents an item payload inside an OrderEvent.
type OrderEventItem struct {
	ProductID string `json:"product_id"`
	Quantity  int    `json:"quantity"`
	UnitPrice int64  `json:"unit_price"`
	Subtotal  int64  `json:"subtotal"`
}

// OrderEvent represents a Kafka domain event emitted on order & payment lifecycle transitions.
// Field names align with product-service's OrderCompletedEvent consumer.
type OrderEvent struct {
	EventID     string           `json:"event_id"`
	EventType   string           `json:"event_type"`
	OrderID     string           `json:"order_id"`
	OrderNumber string           `json:"order_number"`
	UserID      string           `json:"user_id"`
	Status      string           `json:"status"`
	TotalAmount int64            `json:"total_amount"`
	Items       []OrderEventItem `json:"items"`
	CompletedAt *time.Time       `json:"completed_at,omitempty"`
	OccurredAt  time.Time        `json:"occurred_at"`
}

// GetId returns the aggregate order identifier for Kafka partitioning.
func (e *OrderEvent) GetId() string {
	return e.OrderID
}

// ProductEvent represents product lifecycle events consumed from product-service.
type ProductEvent struct {
	EventID    string    `json:"event_id"`
	EventType  string    `json:"event_type"`
	ProductID  string    `json:"product_id"`
	SellerID   string    `json:"seller_id"`
	Name       string    `json:"name"`
	Price      int64     `json:"price"`
	ImageURL   string    `json:"image_url"`
	OccurredAt time.Time `json:"occurred_at"`
}
