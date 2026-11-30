package http

import (
	"net/http"
	"strings"

	"github.com/femas66/mini-ecommerce/pkg/middleware"
	"github.com/femas66/order-service/internal/model"
	"github.com/femas66/order-service/internal/usecase"
	"github.com/gofiber/fiber/v2"
	"github.com/sirupsen/logrus"
)

// PaymentController handles simulated payment initiation, lookup, webhook callbacks, and sandbox actions.
type PaymentController struct {
	Log     *logrus.Logger
	UseCase *usecase.PaymentUseCase
}

// NewPaymentController constructs a PaymentController.
func NewPaymentController(useCase *usecase.PaymentUseCase, logger *logrus.Logger) *PaymentController {
	return &PaymentController{
		Log:     logger,
		UseCase: useCase,
	}
}

// CreateForOrder handles POST /api/v1/orders/:id/pay.
func (c *PaymentController) CreateForOrder(ctx *fiber.Ctx) error {
	request := new(model.CreatePaymentRequest)
	if err := ctx.BodyParser(request); err != nil {
		c.Log.Warnf("Failed to parse create payment body : %+v", err)
		return fiber.ErrBadRequest
	}

	res, err := c.UseCase.CreatePayment(ctx.UserContext(), middleware.GetUserID(ctx), ctx.Params("id"), request)
	if err != nil {
		c.Log.Warnf("Failed to create payment : %+v", err)
		return err
	}

	return ctx.Status(http.StatusCreated).JSON(model.WebResponse[*model.PaymentResponse]{Data: res})
}

// GetByOrderID handles GET /api/v1/orders/:id/payment.
func (c *PaymentController) GetByOrderID(ctx *fiber.Ctx) error {
	res, err := c.UseCase.GetByOrderID(ctx.UserContext(), middleware.GetUserID(ctx), middleware.GetUserRole(ctx), ctx.Params("id"))
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[*model.PaymentResponse]{Data: res})
}

// Webhook handles POST /api/v1/payments/webhook.
func (c *PaymentController) Webhook(ctx *fiber.Ctx) error {
	request := new(model.PaymentWebhookRequest)
	if err := ctx.BodyParser(request); err != nil {
		c.Log.Warnf("Failed to parse payment webhook body : %+v", err)
		return fiber.ErrBadRequest
	}

	if strings.TrimSpace(request.Signature) == "" {
		request.Signature = strings.TrimSpace(ctx.Get("X-Signature"))
	}

	res, err := c.UseCase.HandleWebhook(ctx.UserContext(), request)
	if err != nil {
		c.Log.Warnf("Failed to handle payment webhook : %+v", err)
		return err
	}

	return ctx.JSON(model.WebResponse[*model.PaymentResponse]{Data: res})
}

// Simulate handles POST /api/v1/payments/simulate.
func (c *PaymentController) Simulate(ctx *fiber.Ctx) error {
	request := new(model.SimulatePaymentRequest)
	if err := ctx.BodyParser(request); err != nil {
		c.Log.Warnf("Failed to parse simulate payment body : %+v", err)
		return fiber.ErrBadRequest
	}

	res, err := c.UseCase.Simulate(ctx.UserContext(), middleware.GetUserID(ctx), middleware.GetUserRole(ctx), request)
	if err != nil {
		c.Log.Warnf("Failed to simulate payment : %+v", err)
		return err
	}

	return ctx.JSON(model.WebResponse[*model.PaymentResponse]{Data: res})
}
