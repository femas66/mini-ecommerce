package model

import "time"

// CreateOrderItemInput represents a single product & quantity requested at checkout.
type CreateOrderItemInput struct {
	ProductID string `json:"product_id" validate:"required,uuid4"`
	Quantity  int    `json:"quantity" validate:"required,min=1,max=1000"`
}

// CreateOrderRequest represents checkout payload.
type CreateOrderRequest struct {
	Items           []CreateOrderItemInput `json:"items" validate:"required,min=1,dive"`
	ShippingAddress string                 `json:"shipping_address" validate:"required,min=5,max=500"`
	Notes           string                 `json:"notes" validate:"omitempty,max=500"`
	PaymentMethod   string                 `json:"payment_method" validate:"omitempty,oneof=virtual_account ewallet qris"`
	PaymentChannel  string                 `json:"payment_channel" validate:"omitempty,min=2,max=30"`
	IdempotencyKey  string                 `json:"idempotency_key" validate:"omitempty,max=100"`
}

// ListOrdersQuery captures pagination and status filters for listing orders.
type ListOrdersQuery struct {
	Page   int    `query:"page"`
	Size   int    `query:"size"`
	Status string `query:"status" validate:"omitempty,oneof=pending_payment paid processing completed cancelled expired payment_failed"`
	UserID string `query:"user_id" validate:"omitempty,uuid4"`
}

// UpdateOrderStatusRequest represents an admin status update request.
type UpdateOrderStatusRequest struct {
	Status string `json:"status" validate:"required,oneof=processing completed cancelled"`
}

// OrderItemResponse represents an order line item DTO.
type OrderItemResponse struct {
	ID           string `json:"id"`
	ProductID    string `json:"product_id"`
	SellerID     string `json:"seller_id"`
	ProductName  string `json:"product_name"`
	ProductImage string `json:"product_image"`
	UnitPrice    int64  `json:"unit_price"`
	Quantity     int    `json:"quantity"`
	Subtotal     int64  `json:"subtotal"`
}

// OrderResponse represents the order DTO returned by HTTP endpoints.
type OrderResponse struct {
	ID              string              `json:"id"`
	OrderNumber     string              `json:"order_number"`
	UserID          string              `json:"user_id"`
	Status          string              `json:"status"`
	TotalAmount     int64               `json:"total_amount"`
	ShippingAddress string              `json:"shipping_address"`
	Notes           string              `json:"notes,omitempty"`
	PaidAt          *time.Time          `json:"paid_at,omitempty"`
	CompletedAt     *time.Time          `json:"completed_at,omitempty"`
	CancelledAt     *time.Time          `json:"cancelled_at,omitempty"`
	CreatedAt       time.Time           `json:"created_at"`
	UpdatedAt       time.Time           `json:"updated_at"`
	Items           []OrderItemResponse `json:"items"`
	Payment         *PaymentResponse    `json:"payment,omitempty"`
}

// PurchaseCheckResponse represents internal purchase verification status.
type PurchaseCheckResponse struct {
	Purchased   bool       `json:"purchased"`
	OrderID     string     `json:"order_id,omitempty"`
	PurchasedAt *time.Time `json:"purchased_at,omitempty"`
}
