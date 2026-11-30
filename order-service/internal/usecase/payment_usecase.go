package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/femas66/mini-ecommerce/pkg/jwt"
	pkgvalidator "github.com/femas66/mini-ecommerce/pkg/validator"
	"github.com/femas66/order-service/internal/entity"
	"github.com/femas66/order-service/internal/gateway/messaging"
	"github.com/femas66/order-service/internal/gateway/payment"
	"github.com/femas66/order-service/internal/model"
	"github.com/femas66/order-service/internal/model/converter"
	"github.com/femas66/order-service/internal/repository"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// PaymentUseCase handles simulated payment initiation, webhook callbacks, and sandbox settlement.
type PaymentUseCase struct {
	DB                *gorm.DB
	Log               *logrus.Logger
	Validate          *validator.Validate
	OrderRepository   *repository.OrderRepository
	PaymentRepository *repository.PaymentRepository
	PaymentSimulator  *payment.Simulator
	OrderProducer     *messaging.OrderProducer
}

// NewPaymentUseCase constructs a PaymentUseCase.
func NewPaymentUseCase(
	db *gorm.DB,
	logger *logrus.Logger,
	validate *validator.Validate,
	orderRepo *repository.OrderRepository,
	paymentRepo *repository.PaymentRepository,
	paymentSimulator *payment.Simulator,
	orderProducer *messaging.OrderProducer,
) *PaymentUseCase {
	return &PaymentUseCase{
		DB:                db,
		Log:               logger,
		Validate:          validate,
		OrderRepository:   orderRepo,
		PaymentRepository: paymentRepo,
		PaymentSimulator:  paymentSimulator,
		OrderProducer:     orderProducer,
	}
}

func (c *PaymentUseCase) CreatePayment(ctx context.Context, actorID, orderIDStr string, request *model.CreatePaymentRequest) (*model.PaymentResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	orderID, err := uuid.Parse(orderIDStr)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid order id format")
	}

	request.Method = strings.ToLower(strings.TrimSpace(request.Method))
	request.Channel = strings.ToLower(strings.TrimSpace(request.Channel))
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

	if order.UserID.String() != actorID {
		return nil, fiber.NewError(fiber.StatusForbidden, "insufficient permissions to pay this order")
	}

	if order.Status != entity.OrderStatusPendingPayment &&
		order.Status != entity.OrderStatusPaymentFailed &&
		order.Status != entity.OrderStatusExpired {
		return nil, fiber.NewError(fiber.StatusBadRequest, "order cannot accept payment in its current status")
	}

	now := time.Now().UTC()
	existing := new(entity.Payment)
	err = c.PaymentRepository.FindByOrderID(tx, existing, order.ID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fiber.ErrInternalServerError
	}

	// If an active pending charge already matches the requested method/channel, return it idempotently.
	if err == nil && existing.Status == entity.PaymentStatusPending && now.Before(existing.ExpiresAt) &&
		existing.Method == request.Method && (request.Channel == "" || existing.Channel == request.Channel) {
		_ = tx.Commit().Error
		res := converter.ToPaymentResponse(existing)
		return &res, nil
	}

	charge, err := c.PaymentSimulator.IssueCharge(order, request.Method, request.Channel)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	if existing.ID != uuid.Nil {
		existing.ExternalTxID = charge.ExternalTxID
		existing.Method = charge.Method
		existing.Channel = charge.Channel
		existing.Amount = charge.Amount
		existing.Status = entity.PaymentStatusPending
		existing.VirtualAccountNo = charge.VirtualAccountNo
		existing.QRString = charge.QRString
		existing.PaymentURL = charge.PaymentURL
		existing.Instructions = charge.Instructions
		existing.FailureReason = ""
		existing.ExpiresAt = charge.ExpiresAt
		existing.PaidAt = nil
		if err := c.PaymentRepository.Update(tx, existing); err != nil {
			return nil, fiber.ErrInternalServerError
		}
		charge = existing
	} else {
		charge.ID = uuid.New()
		if err := c.PaymentRepository.Create(tx, charge); err != nil {
			return nil, fiber.ErrInternalServerError
		}
	}

	if order.Status != entity.OrderStatusPendingPayment {
		order.Status = entity.OrderStatusPendingPayment
		if err := c.OrderRepository.Update(tx, order); err != nil {
			return nil, fiber.ErrInternalServerError
		}
	}

	if err := tx.Commit().Error; err != nil {
		return nil, fiber.ErrInternalServerError
	}

	res := converter.ToPaymentResponse(charge)
	return &res, nil
}

func (c *PaymentUseCase) GetByOrderID(ctx context.Context, actorID, actorRole, orderIDStr string) (*model.PaymentResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	orderID, err := uuid.Parse(orderIDStr)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid order id format")
	}

	p := new(entity.Payment)
	if err := c.PaymentRepository.FindByOrderID(tx, p, orderID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusNotFound, "payment not found for this order")
		}
		return nil, fiber.ErrInternalServerError
	}

	if actorRole != jwt.RoleAdmin && p.UserID.String() != actorID {
		return nil, fiber.NewError(fiber.StatusForbidden, "insufficient permissions to view this payment")
	}

	if err := tx.Commit().Error; err != nil {
		return nil, fiber.ErrInternalServerError
	}

	res := converter.ToPaymentResponse(p)
	return &res, nil
}

func (c *PaymentUseCase) HandleWebhook(ctx context.Context, request *model.PaymentWebhookRequest) (*model.PaymentResponse, error) {
	tx := c.DB.WithContext(ctx).Begin()
	defer tx.Rollback()

	request.Status = strings.ToLower(strings.TrimSpace(request.Status))
	if err := c.Validate.Struct(request); err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, pkgvalidator.FormatError(err))
	}

	if !c.PaymentSimulator.VerifySignature(
		request.ExternalTxID,
		request.OrderID,
		request.Status,
		request.Amount,
		request.Signature,
	) {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "invalid payment webhook signature")
	}

	p := new(entity.Payment)
	if err := c.PaymentRepository.FindByExternalTxID(tx, p, request.ExternalTxID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusNotFound, "payment transaction not found")
		}
		return nil, fiber.ErrInternalServerError
	}

	if p.OrderID.String() != request.OrderID || p.Amount != request.Amount {
		return nil, fiber.NewError(fiber.StatusBadRequest, "payment order_id or amount mismatch")
	}

	// Idempotent handling if already settled as paid.
	if p.Status == entity.PaymentStatusPaid {
		_ = tx.Commit().Error
		res := converter.ToPaymentResponse(p)
		return &res, nil
	}

	if p.Status != entity.PaymentStatusPending {
		return nil, fiber.NewError(fiber.StatusBadRequest, "payment is no longer pending")
	}

	order := new(entity.Order)
	if err := c.OrderRepository.FindByIdWithDetails(tx, order, p.OrderID); err != nil {
		return nil, fiber.ErrInternalServerError
	}

	rawPayload, _ := json.Marshal(request)
	p.LastWebhookPayload = string(rawPayload)

	now := time.Now().UTC()
	effectiveStatus := request.Status
	if effectiveStatus == entity.PaymentStatusPaid && now.After(p.ExpiresAt) {
		effectiveStatus = entity.PaymentStatusExpired
	}

	var eventType string
	switch effectiveStatus {
	case entity.PaymentStatusPaid:
		p.Status = entity.PaymentStatusPaid
		p.PaidAt = &now
		p.FailureReason = ""
		order.Status = entity.OrderStatusPaid
		order.PaidAt = &now
		eventType = model.EventTypeOrderPaid
	case entity.PaymentStatusFailed:
		p.Status = entity.PaymentStatusFailed
		p.FailureReason = strings.TrimSpace(request.FailureReason)
		if p.FailureReason == "" {
			p.FailureReason = "payment declined by simulated gateway"
		}
		order.Status = entity.OrderStatusPaymentFailed
		eventType = model.EventTypePaymentFailed
	case entity.PaymentStatusExpired:
		p.Status = entity.PaymentStatusExpired
		p.FailureReason = "payment window expired"
		order.Status = entity.OrderStatusExpired
		eventType = model.EventTypePaymentExpired
	}

	if err := c.PaymentRepository.Update(tx, p); err != nil {
		return nil, fiber.ErrInternalServerError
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

	if request.Status == entity.PaymentStatusPaid && effectiveStatus == entity.PaymentStatusExpired {
		return nil, fiber.NewError(fiber.StatusGone, "payment window has expired")
	}

	res := converter.ToPaymentResponse(p)
	return &res, nil
}

func (c *PaymentUseCase) Simulate(ctx context.Context, actorID, actorRole string, request *model.SimulatePaymentRequest) (*model.PaymentResponse, error) {
	request.Action = strings.ToLower(strings.TrimSpace(request.Action))
	if err := c.Validate.Struct(request); err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, pkgvalidator.FormatError(err))
	}

	if request.PaymentID == "" && request.OrderID == "" {
		return nil, fiber.NewError(fiber.StatusBadRequest, "payment_id or order_id is required")
	}

	tx := c.DB.WithContext(ctx).Begin()
	p := new(entity.Payment)
	var err error
	if request.PaymentID != "" {
		pid, parseErr := uuid.Parse(request.PaymentID)
		if parseErr != nil {
			tx.Rollback()
			return nil, fiber.NewError(fiber.StatusBadRequest, "invalid payment_id")
		}
		err = c.PaymentRepository.FindById(tx, p, pid)
	} else {
		oid, parseErr := uuid.Parse(request.OrderID)
		if parseErr != nil {
			tx.Rollback()
			return nil, fiber.NewError(fiber.StatusBadRequest, "invalid order_id")
		}
		err = c.PaymentRepository.FindByOrderID(tx, p, oid)
	}
	tx.Rollback()

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusNotFound, "payment not found")
		}
		return nil, fiber.ErrInternalServerError
	}

	if actorRole != jwt.RoleAdmin && p.UserID.String() != actorID {
		return nil, fiber.NewError(fiber.StatusForbidden, "insufficient permissions to simulate this payment")
	}

	var targetStatus string
	switch request.Action {
	case "pay":
		targetStatus = entity.PaymentStatusPaid
	case "fail":
		targetStatus = entity.PaymentStatusFailed
	case "expire":
		targetStatus = entity.PaymentStatusExpired
	}

	sig := c.PaymentSimulator.ComputeSignature(p.ExternalTxID, p.OrderID.String(), targetStatus, p.Amount)
	return c.HandleWebhook(ctx, &model.PaymentWebhookRequest{
		ExternalTxID:  p.ExternalTxID,
		OrderID:       p.OrderID.String(),
		Status:        targetStatus,
		Amount:        p.Amount,
		FailureReason: request.FailureReason,
		Signature:     sig,
	})
}
