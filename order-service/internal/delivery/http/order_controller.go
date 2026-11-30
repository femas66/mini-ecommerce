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

// OrderController handles order HTTP endpoints.
type OrderController struct {
	Log     *logrus.Logger
	UseCase *usecase.OrderUseCase
}

// NewOrderController constructs an OrderController.
func NewOrderController(useCase *usecase.OrderUseCase, logger *logrus.Logger) *OrderController {
	return &OrderController{
		Log:     logger,
		UseCase: useCase,
	}
}

// Create handles POST /api/v1/orders.
func (c *OrderController) Create(ctx *fiber.Ctx) error {
	request := new(model.CreateOrderRequest)
	if err := ctx.BodyParser(request); err != nil {
		c.Log.Warnf("Failed to parse create order body : %+v", err)
		return fiber.ErrBadRequest
	}

	if strings.TrimSpace(request.IdempotencyKey) == "" {
		request.IdempotencyKey = strings.TrimSpace(ctx.Get("Idempotency-Key"))
	}

	res, err := c.UseCase.Create(ctx.UserContext(), middleware.GetUserID(ctx), request)
	if err != nil {
		c.Log.Warnf("Failed to create order : %+v", err)
		return err
	}

	return ctx.Status(http.StatusCreated).JSON(model.WebResponse[*model.OrderResponse]{Data: res})
}

// ListMine handles GET /api/v1/orders.
func (c *OrderController) ListMine(ctx *fiber.Ctx) error {
	query := new(model.ListOrdersQuery)
	if err := ctx.QueryParser(query); err != nil {
		return fiber.ErrBadRequest
	}

	res, paging, err := c.UseCase.List(ctx.UserContext(), middleware.GetUserID(ctx), middleware.GetUserRole(ctx), query, false)
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[[]model.OrderResponse]{
		Data:   res,
		Paging: paging,
	})
}

// ListAll handles GET /api/v1/admin/orders.
func (c *OrderController) ListAll(ctx *fiber.Ctx) error {
	query := new(model.ListOrdersQuery)
	if err := ctx.QueryParser(query); err != nil {
		return fiber.ErrBadRequest
	}

	res, paging, err := c.UseCase.List(ctx.UserContext(), middleware.GetUserID(ctx), middleware.GetUserRole(ctx), query, true)
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[[]model.OrderResponse]{
		Data:   res,
		Paging: paging,
	})
}

// GetByID handles GET /api/v1/orders/:id.
func (c *OrderController) GetByID(ctx *fiber.Ctx) error {
	res, err := c.UseCase.GetByID(ctx.UserContext(), middleware.GetUserID(ctx), middleware.GetUserRole(ctx), ctx.Params("id"))
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[*model.OrderResponse]{Data: res})
}

// Cancel handles POST /api/v1/orders/:id/cancel.
func (c *OrderController) Cancel(ctx *fiber.Ctx) error {
	res, err := c.UseCase.Cancel(ctx.UserContext(), middleware.GetUserID(ctx), middleware.GetUserRole(ctx), ctx.Params("id"))
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[*model.OrderResponse]{Data: res})
}

// Complete handles POST /api/v1/orders/:id/complete.
func (c *OrderController) Complete(ctx *fiber.Ctx) error {
	res, err := c.UseCase.Complete(ctx.UserContext(), middleware.GetUserID(ctx), middleware.GetUserRole(ctx), ctx.Params("id"))
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[*model.OrderResponse]{Data: res})
}

// UpdateStatus handles PATCH /api/v1/admin/orders/:id/status.
func (c *OrderController) UpdateStatus(ctx *fiber.Ctx) error {
	request := new(model.UpdateOrderStatusRequest)
	if err := ctx.BodyParser(request); err != nil {
		return fiber.ErrBadRequest
	}

	res, err := c.UseCase.UpdateStatusByAdmin(ctx.UserContext(), ctx.Params("id"), request)
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[*model.OrderResponse]{Data: res})
}

// CheckPurchase handles GET /api/v1/orders/purchase-check.
func (c *OrderController) CheckPurchase(ctx *fiber.Ctx) error {
	userID := strings.TrimSpace(ctx.Query("user_id"))
	if userID == "" {
		userID = middleware.GetUserID(ctx)
	}
	productID := strings.TrimSpace(ctx.Query("product_id"))

	res, err := c.UseCase.CheckPurchase(ctx.UserContext(), userID, productID)
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[*model.PurchaseCheckResponse]{Data: res})
}
