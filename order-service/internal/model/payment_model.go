package model

import "time"

// CreatePaymentRequest initiates a simulated payment for an existing order.
type CreatePaymentRequest struct {
	Method  string `json:"method" validate:"required,oneof=virtual_account ewallet qris"`
	Channel string `json:"channel" validate:"omitempty,min=2,max=30"`
}

// PaymentWebhookRequest mimics an asynchronous payment gateway callback payload.
type PaymentWebhookRequest struct {
	ExternalTxID  string `json:"external_tx_id" validate:"required"`
	OrderID       string `json:"order_id" validate:"required,uuid4"`
	Status        string `json:"status" validate:"required,oneof=paid failed expired"`
	Amount        int64  `json:"amount" validate:"required,gt=0"`
	FailureReason string `json:"failure_reason" validate:"omitempty,max=255"`
	Signature     string `json:"signature" validate:"required"`
}

// SimulatePaymentRequest allows simulating payment settlement/failure/expiry in sandbox/dev mode.
type SimulatePaymentRequest struct {
	PaymentID     string `json:"payment_id" validate:"omitempty,uuid4"`
	OrderID       string `json:"order_id" validate:"omitempty,uuid4"`
	Action        string `json:"action" validate:"required,oneof=pay fail expire"`
	FailureReason string `json:"failure_reason" validate:"omitempty,max=255"`
}

// PaymentResponse represents simulated payment gateway details.
type PaymentResponse struct {
	ID               string     `json:"id"`
	OrderID          string     `json:"order_id"`
	ExternalTxID     string     `json:"external_tx_id"`
	Method           string     `json:"method"`
	Channel          string     `json:"channel"`
	Amount           int64      `json:"amount"`
	Currency         string     `json:"currency"`
	Status           string     `json:"status"`
	VirtualAccountNo string     `json:"virtual_account_no,omitempty"`
	QRString         string     `json:"qr_string,omitempty"`
	PaymentURL       string     `json:"payment_url,omitempty"`
	Instructions     string     `json:"instructions,omitempty"`
	FailureReason    string     `json:"failure_reason,omitempty"`
	ExpiresAt        time.Time  `json:"expires_at"`
	PaidAt           *time.Time `json:"paid_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}
