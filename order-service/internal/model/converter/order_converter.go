package converter

import (
	"github.com/femas66/order-service/internal/entity"
	"github.com/femas66/order-service/internal/model"
)

// ToOrderItemResponse converts an OrderItem entity into an OrderItemResponse DTO.
func ToOrderItemResponse(item *entity.OrderItem) model.OrderItemResponse {
	if item == nil {
		return model.OrderItemResponse{}
	}
	return model.OrderItemResponse{
		ID:           item.ID.String(),
		ProductID:    item.ProductID.String(),
		SellerID:     item.SellerID.String(),
		ProductName:  item.ProductName,
		ProductImage: item.ProductImage,
		UnitPrice:    item.UnitPrice,
		Quantity:     item.Quantity,
		Subtotal:     item.Subtotal,
	}
}

// ToOrderResponse converts an Order entity (with Items and optional Payment) into OrderResponse DTO.
func ToOrderResponse(order *entity.Order) model.OrderResponse {
	if order == nil {
		return model.OrderResponse{}
	}

	items := make([]model.OrderItemResponse, 0, len(order.Items))
	for i := range order.Items {
		items = append(items, ToOrderItemResponse(&order.Items[i]))
	}

	var paymentResp *model.PaymentResponse
	if order.Payment != nil {
		p := ToPaymentResponse(order.Payment)
		paymentResp = &p
	}

	return model.OrderResponse{
		ID:              order.ID.String(),
		OrderNumber:     order.OrderNumber,
		UserID:          order.UserID.String(),
		Status:          order.Status,
		TotalAmount:     order.TotalAmount,
		ShippingAddress: order.ShippingAddress,
		Notes:           order.Notes,
		PaidAt:          order.PaidAt,
		CompletedAt:     order.CompletedAt,
		CancelledAt:     order.CancelledAt,
		CreatedAt:       order.CreatedAt,
		UpdatedAt:       order.UpdatedAt,
		Items:           items,
		Payment:         paymentResp,
	}
}

// ToOrderResponses converts a slice of Order entities to OrderResponse DTOs.
func ToOrderResponses(orders []entity.Order) []model.OrderResponse {
	res := make([]model.OrderResponse, 0, len(orders))
	for i := range orders {
		res = append(res, ToOrderResponse(&orders[i]))
	}
	return res
}
