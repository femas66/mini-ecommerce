package converter

import (
	"github.com/femas66/order-service/internal/entity"
	"github.com/femas66/order-service/internal/model"
)

// ToPaymentResponse converts a Payment entity into a PaymentResponse DTO.
func ToPaymentResponse(p *entity.Payment) model.PaymentResponse {
	if p == nil {
		return model.PaymentResponse{}
	}
	return model.PaymentResponse{
		ID:               p.ID.String(),
		OrderID:          p.OrderID.String(),
		ExternalTxID:     p.ExternalTxID,
		Method:           p.Method,
		Channel:          p.Channel,
		Amount:           p.Amount,
		Currency:         p.Currency,
		Status:           p.Status,
		VirtualAccountNo: p.VirtualAccountNo,
		QRString:         p.QRString,
		PaymentURL:       p.PaymentURL,
		Instructions:     p.Instructions,
		FailureReason:    p.FailureReason,
		ExpiresAt:        p.ExpiresAt,
		PaidAt:           p.PaidAt,
		CreatedAt:        p.CreatedAt,
		UpdatedAt:        p.UpdatedAt,
	}
}
