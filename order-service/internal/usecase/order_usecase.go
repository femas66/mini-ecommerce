package usecase

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/femas66/mini-ecommerce/pkg/jwt"
	pkgvalidator "github.com/femas66/mini-ecommerce/pkg/validator"
	"github.com/femas66/order-service/internal/entity"
	"github.com/femas66/order-service/internal/gateway/messaging"
	"github.com/femas66/order-service/internal/gateway/payment"
	"github.com/femas66/order-service/internal/gateway/product"
	"github.com/femas66/order-service/internal/model"
	"github.com/femas66/order-service/internal/model/converter"
	"github.com/femas66/order-service/internal/repository"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// OrderUseCase handles order checkout, queries, cancellation, completion, and status transitions.
type OrderUseCase struct {
	DB                 *gorm.DB
	Log                *logrus.Logger
	Validate           *validator.Validate
	OrderRepository    *repository.OrderRepository
	PaymentRepository  *repository.PaymentRepository
	SnapshotRepository *repository.ProductSnapshotRepository
	ProductGateway     *product.ProductGateway
	PaymentSimulator   *payment.Simulator
	OrderProducer      *messaging.OrderProducer
}

// NewOrderUseCase constructs an OrderUseCase.
func NewOrderUseCase(
	db *gorm.DB,
	logger *logrus.Logger,
	validate *validator.Validate,
	orderRepo *repository.OrderRepository,
	paymentRepo *repository.PaymentRepository,
	snapshotRepo *repository.ProductSnapshotRepository,
	productGateway *product.ProductGateway,
	paymentSimulator *payment.Simulator,
	orderProducer *messaging.OrderProducer,
) *OrderUseCase {
	return &OrderUseCase{
		DB:                 db,
		Log:                logger,
		Validate:           validate,
		OrderRepository:    orderRepo,
		PaymentRepository:  paymentRepo,
		SnapshotRepository: snapshotRepo,
		ProductGateway:     productGateway,
		PaymentSimulator:   paymentSimulator,
		OrderProducer:      orderProducer,
	}
}

func (c *OrderUseCase) Create(ctx context.Context, userIDStr string, request *model.CreateOrderRequest) (*model.OrderResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "invalid user id")
	}

	request.ShippingAddress = strings.TrimSpace(request.ShippingAddress)
	request.Notes = strings.TrimSpace(request.Notes)
	request.IdempotencyKey = strings.TrimSpace(request.IdempotencyKey)
	request.PaymentMethod = strings.ToLower(strings.TrimSpace(request.PaymentMethod))
	request.PaymentChannel = strings.ToLower(strings.TrimSpace(request.PaymentChannel))

	if err := c.Validate.Struct(request); err != nil {
		c.Log.Warnf("Invalid create order request : %+v", err)
		return nil, fiber.NewError(fiber.StatusBadRequest, pkgvalidator.FormatError(err))
	}

	if request.IdempotencyKey != "" {
		existing := new(entity.Order)
		if err := c.OrderRepository.FindByIdempotencyKey(tx, existing, userID, request.IdempotencyKey); err == nil {
			_ = tx.Commit().Error
			res := converter.ToOrderResponse(existing)
			return &res, nil
		}
	}

	// Merge duplicate product IDs in request while preserving order.
	qtyByProduct := make(map[string]int, len(request.Items))
	orderedIDs := make([]string, 0, len(request.Items))
	for _, it := range request.Items {
		if _, seen := qtyByProduct[it.ProductID]; !seen {
			orderedIDs = append(orderedIDs, it.ProductID)
		}
		qtyByProduct[it.ProductID] += it.Quantity
	}

	snapshots, err := c.resolveProducts(ctx, tx, orderedIDs)
	if err != nil {
		return nil, err
	}

	orderID := uuid.New()
	now := time.Now().UTC()
	orderNumber := fmt.Sprintf("ORD-%s-%s", now.Format("20060102"), strings.ToUpper(orderID.String()[:6]))

	var totalAmount int64
	orderItems := make([]entity.OrderItem, 0, len(orderedIDs))
	for _, pidStr := range orderedIDs {
		snap, ok := snapshots[pidStr]
		if !ok || !snap.IsActive {
			return nil, fiber.NewError(fiber.StatusNotFound, fmt.Sprintf("product not found: %s", pidStr))
		}
		pid, _ := uuid.Parse(pidStr)
		sellerID, err := uuid.Parse(snap.SellerID)
		if err != nil {
			sellerID = uuid.Nil
		}
		qty := qtyByProduct[pidStr]
		subtotal := snap.Price * int64(qty)
		totalAmount += subtotal

		orderItems = append(orderItems, entity.OrderItem{
			ID:           uuid.New(),
			OrderID:      orderID,
			ProductID:    pid,
			SellerID:     sellerID,
			ProductName:  snap.Name,
			ProductImage: snap.ImageURL,
			UnitPrice:    snap.Price,
			Quantity:     qty,
			Subtotal:     subtotal,
		})
	}

	order := &entity.Order{
		ID:              orderID,
		OrderNumber:     orderNumber,
		UserID:          userID,
		Status:          entity.OrderStatusPendingPayment,
		TotalAmount:     totalAmount,
		ShippingAddress: request.ShippingAddress,
		Notes:           request.Notes,
		IdempotencyKey:  request.IdempotencyKey,
		Items:           orderItems,
	}

	if err := c.OrderRepository.Create(tx, order); err != nil {
		c.Log.Warnf("Failed create order : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	if request.PaymentMethod != "" {
		charge, err := c.PaymentSimulator.IssueCharge(order, request.PaymentMethod, request.PaymentChannel)
		if err != nil {
			return nil, fiber.NewError(fiber.StatusBadRequest, err.Error())
		}
		charge.ID = uuid.New()
		if err := c.PaymentRepository.Create(tx, charge); err != nil {
			c.Log.Warnf("Failed create initial payment : %+v", err)
			return nil, fiber.ErrInternalServerError
		}
		order.Payment = charge
	}

	if err := tx.Commit().Error; err != nil {
		c.Log.Warnf("Failed commit create order tx : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	if c.OrderProducer != nil {
		c.OrderProducer.SendOrderEvent(ctx, model.EventTypeOrderCreated, order)
	}

	res := converter.ToOrderResponse(order)
	return &res, nil
}

func (c *OrderUseCase) List(ctx context.Context, actorID, actorRole string, query *model.ListOrdersQuery, adminScope bool) ([]model.OrderResponse, *model.PageMetadata, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	query.Status = strings.ToLower(strings.TrimSpace(query.Status))
	if query.Page < 1 {
		query.Page = 1
	}
	if query.Size < 1 {
		query.Size = 10
	}
	if query.Size > 100 {
		query.Size = 100
	}

	if err := c.Validate.Struct(query); err != nil {
		c.Log.Warnf("Invalid list orders query : %+v", err)
		return nil, nil, fiber.NewError(fiber.StatusBadRequest, pkgvalidator.FormatError(err))
	}

	targetUserID := actorID
	if adminScope && actorRole == jwt.RoleAdmin {
		targetUserID = strings.TrimSpace(query.UserID)
	}

	orders, total, err := c.OrderRepository.Search(tx, &repository.OrderListFilter{
		Page:   query.Page,
		Size:   query.Size,
		UserID: targetUserID,
		Status: query.Status,
	})
	if err != nil {
		c.Log.Warnf("Failed search orders : %+v", err)
		return nil, nil, fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		c.Log.Warnf("Failed commit list orders tx : %+v", err)
		return nil, nil, fiber.ErrInternalServerError
	}

	paging := &model.PageMetadata{
		Page:      query.Page,
		Size:      query.Size,
		TotalItem: total,
		TotalPage: int64(math.Ceil(float64(total) / float64(query.Size))),
	}

	return converter.ToOrderResponses(orders), paging, nil
}

func (c *OrderUseCase) GetByID(ctx context.Context, actorID, actorRole, orderIDStr string) (*model.OrderResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	orderID, err := uuid.Parse(orderIDStr)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid order id format")
	}

	order := new(entity.Order)
	if err := c.OrderRepository.FindByIdWithDetails(tx, order, orderID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusNotFound, "order not found")
		}
		return nil, fiber.ErrInternalServerError
	}

	if actorRole != jwt.RoleAdmin && order.UserID.String() != actorID {
		return nil, fiber.NewError(fiber.StatusForbidden, "insufficient permissions to view this order")
	}

	if err := tx.Commit().Error; err != nil {
		return nil, fiber.ErrInternalServerError
	}

	res := converter.ToOrderResponse(order)
	return &res, nil
}

func (c *OrderUseCase) Cancel(ctx context.Context, actorID, actorRole, orderIDStr string) (*model.OrderResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	orderID, err := uuid.Parse(orderIDStr)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid order id format")
	}

	order := new(entity.Order)
	if err := c.OrderRepository.FindByIdWithDetails(tx, order, orderID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusNotFound, "order not found")
		}
		return nil, fiber.ErrInternalServerError
	}

	if actorRole != jwt.RoleAdmin && order.UserID.String() != actorID {
		return nil, fiber.NewError(fiber.StatusForbidden, "insufficient permissions to cancel this order")
	}

	if order.Status != entity.OrderStatusPendingPayment && order.Status != entity.OrderStatusPaymentFailed {
		return nil, fiber.NewError(fiber.StatusBadRequest, "only pending_payment or payment_failed orders can be cancelled")
	}

	now := time.Now().UTC()
	order.Status = entity.OrderStatusCancelled
	order.CancelledAt = &now

	if err := c.OrderRepository.Update(tx, order); err != nil {
		return nil, fiber.ErrInternalServerError
	}

	if order.Payment != nil && order.Payment.Status == entity.PaymentStatusPending {
		order.Payment.Status = entity.PaymentStatusCancelled
		if err := c.PaymentRepository.Update(tx, order.Payment); err != nil {
			return nil, fiber.ErrInternalServerError
		}
	}

	if err := tx.Commit().Error; err != nil {
		return nil, fiber.ErrInternalServerError
	}

	if c.OrderProducer != nil {
		c.OrderProducer.SendOrderEvent(ctx, model.EventTypeOrderCancelled, order)
	}

	res := converter.ToOrderResponse(order)
	return &res, nil
}

func (c *OrderUseCase) Complete(ctx context.Context, actorID, actorRole, orderIDStr string) (*model.OrderResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	orderID, err := uuid.Parse(orderIDStr)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid order id format")
	}

	order := new(entity.Order)
	if err := c.OrderRepository.FindByIdWithDetails(tx, order, orderID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusNotFound, "order not found")
		}
		return nil, fiber.ErrInternalServerError
	}

	if actorRole != jwt.RoleAdmin && order.UserID.String() != actorID {
		return nil, fiber.NewError(fiber.StatusForbidden, "insufficient permissions to complete this order")
	}

	if order.Status != entity.OrderStatusPaid && order.Status != entity.OrderStatusProcessing {
		return nil, fiber.NewError(fiber.StatusBadRequest, "only paid or processing orders can be completed")
	}

	now := time.Now().UTC()
	order.Status = entity.OrderStatusCompleted
	order.CompletedAt = &now

	if err := c.OrderRepository.Update(tx, order); err != nil {
		return nil, fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		return nil, fiber.ErrInternalServerError
	}

	if c.OrderProducer != nil {
		c.OrderProducer.SendOrderEvent(ctx, model.EventTypeOrderCompleted, order)
	}

	res := converter.ToOrderResponse(order)
	return &res, nil
}

func (c *OrderUseCase) UpdateStatusByAdmin(ctx context.Context, orderIDStr string, request *model.UpdateOrderStatusRequest) (*model.OrderResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	orderID, err := uuid.Parse(orderIDStr)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid order id format")
	}

	request.Status = strings.ToLower(strings.TrimSpace(request.Status))
	if err := c.Validate.Struct(request); err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, pkgvalidator.FormatError(err))
	}

	order := new(entity.Order)
	if err := c.OrderRepository.FindByIdWithDetails(tx, order, orderID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusNotFound, "order not found")
		}
		return nil, fiber.ErrInternalServerError
	}

	now := time.Now().UTC()
	var eventType string

	switch request.Status {
	case entity.OrderStatusProcessing:
		if order.Status != entity.OrderStatusPaid {
			return nil, fiber.NewError(fiber.StatusBadRequest, "only paid orders can move to processing")
		}
		order.Status = entity.OrderStatusProcessing
	case entity.OrderStatusCompleted:
		if order.Status != entity.OrderStatusPaid && order.Status != entity.OrderStatusProcessing {
			return nil, fiber.NewError(fiber.StatusBadRequest, "only paid or processing orders can move to completed")
		}
		order.Status = entity.OrderStatusCompleted
		order.CompletedAt = &now
		eventType = model.EventTypeOrderCompleted
	case entity.OrderStatusCancelled:
		if order.Status != entity.OrderStatusPendingPayment && order.Status != entity.OrderStatusPaymentFailed {
			return nil, fiber.NewError(fiber.StatusBadRequest, "only pending_payment or payment_failed orders can be cancelled")
		}
		order.Status = entity.OrderStatusCancelled
		order.CancelledAt = &now
		eventType = model.EventTypeOrderCancelled
		if order.Payment != nil && order.Payment.Status == entity.PaymentStatusPending {
			order.Payment.Status = entity.PaymentStatusCancelled
			if err := c.PaymentRepository.Update(tx, order.Payment); err != nil {
				return nil, fiber.ErrInternalServerError
			}
		}
	}

	if err := c.OrderRepository.Update(tx, order); err != nil {
		return nil, fiber.ErrInternalServerError
	}

	if err := tx.Commit().Error; err != nil {
		return nil, fiber.ErrInternalServerError
	}

	if eventType != "" && c.OrderProducer != nil {
		c.OrderProducer.SendOrderEvent(ctx, eventType, order)
	}

	res := converter.ToOrderResponse(order)
	return &res, nil
}

func (c *OrderUseCase) CheckPurchase(ctx context.Context, userIDStr, productIDStr string) (*model.PurchaseCheckResponse, error) {
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid user_id format")
	}
	productID, err := uuid.Parse(productIDStr)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid product_id format")
	}

	purchased, orderID, purchasedAt, err := c.OrderRepository.HasUserPurchasedProduct(c.DB.WithContext(ctx), userID, productID)
	if err != nil {
		return nil, fiber.ErrInternalServerError
	}
	if !purchased {
		return &model.PurchaseCheckResponse{Purchased: false}, nil
	}
	return &model.PurchaseCheckResponse{
		Purchased:   true,
		OrderID:     orderID,
		PurchasedAt: &purchasedAt,
	}, nil
}

func (c *OrderUseCase) resolveProducts(ctx context.Context, tx *gorm.DB, productIDs []string) (map[string]entity.ProductSnapshot, error) {
	snapshots, err := c.SnapshotRepository.FindActiveByIDs(tx, productIDs)
	if err != nil {
		c.Log.Warnf("Failed load product snapshots : %+v", err)
		return nil, fiber.ErrInternalServerError
	}

	missing := make([]string, 0)
	for _, id := range productIDs {
		if _, ok := snapshots[id]; !ok {
			missing = append(missing, id)
		}
	}

	if len(missing) > 0 && c.ProductGateway != nil {
		fetched, fetchErr := c.ProductGateway.FetchProductsByIDs(ctx, missing)
		if fetchErr != nil {
			c.Log.Warnf("Failed fetch products from product-service : %+v", fetchErr)
		} else {
			for id, snap := range fetched {
				if err := c.SnapshotRepository.Upsert(tx, &snap); err != nil {
					c.Log.WithError(err).WithField("product_id", id).Warn("failed caching product snapshot")
				}
				snapshots[id] = snap
			}
		}
	}

	return snapshots, nil
}
