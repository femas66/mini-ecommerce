package model

import "time"

const (
	EventTypeProductCreated  = "product.created"
	EventTypeProductUpdated  = "product.updated"
	EventTypeProductDeleted  = "product.deleted"
	EventTypeProductReviewed = "product.reviewed"

	EventTypeOrderCompleted = "order.completed"
)

// ProductEvent represents a Kafka domain event emitted on product lifecycle changes.
type ProductEvent struct {
	EventID       string    `json:"event_id"`
	EventType     string    `json:"event_type"`
	ProductID     string    `json:"product_id"`
	SellerID      string    `json:"seller_id"`
	Name          string    `json:"name"`
	Price         int64     `json:"price"`
	ImageURL      string    `json:"image_url"`
	AverageRating float64   `json:"average_rating"`
	ReviewCount   int64     `json:"review_count"`
	OccurredAt    time.Time `json:"occurred_at"`
}

// GetId returns the aggregate product identifier for Kafka partitioning.
func (e *ProductEvent) GetId() string {
	return e.ProductID
}

// OrderCompletedItem represents a purchased product item inside an OrderCompletedEvent.
type OrderCompletedItem struct {
	ProductID string `json:"product_id"`
	Quantity  int    `json:"quantity"`
}

// OrderCompletedEvent represents the Kafka event emitted by order-service when an order completes.
type OrderCompletedEvent struct {
	EventID     string               `json:"event_id"`
	EventType   string               `json:"event_type"`
	OrderID     string               `json:"order_id"`
	UserID      string               `json:"user_id"`
	Items       []OrderCompletedItem `json:"items"`
	CompletedAt time.Time            `json:"completed_at"`
}
