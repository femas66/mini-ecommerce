package http

import (
	"net/http"

	"github.com/femas66/mini-ecommerce/pkg/middleware"
	"github.com/femas66/notification-service/internal/model"
	"github.com/femas66/notification-service/internal/usecase"
	"github.com/gofiber/fiber/v2"
	"github.com/sirupsen/logrus"
)

// NotificationController handles user inbox and admin notification dispatch endpoints.
type NotificationController struct {
	Log     *logrus.Logger
	UseCase *usecase.NotificationUseCase
}

// NewNotificationController constructs a NotificationController.
func NewNotificationController(useCase *usecase.NotificationUseCase, logger *logrus.Logger) *NotificationController {
	return &NotificationController{
		Log:     logger,
		UseCase: useCase,
	}
}

// Send handles POST /api/v1/admin/notifications.
func (c *NotificationController) Send(ctx *fiber.Ctx) error {
	request := new(model.SendNotificationRequest)
	if err := ctx.BodyParser(request); err != nil {
		c.Log.Warnf("Failed to parse send notification body : %+v", err)
		return fiber.ErrBadRequest
	}

	res, err := c.UseCase.Send(ctx.UserContext(), request)
	if err != nil {
		c.Log.Warnf("Failed to send notification : %+v", err)
		return err
	}

	return ctx.Status(http.StatusCreated).JSON(model.WebResponse[*model.NotificationResponse]{Data: res})
}

// ListMine handles GET /api/v1/notifications.
func (c *NotificationController) ListMine(ctx *fiber.Ctx) error {
	query := new(model.ListNotificationsQuery)
	if err := ctx.QueryParser(query); err != nil {
		return fiber.ErrBadRequest
	}

	res, paging, err := c.UseCase.List(ctx.UserContext(), middleware.GetUserID(ctx), middleware.GetUserRole(ctx), query, false)
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[[]model.NotificationResponse]{
		Data:   res,
		Paging: paging,
	})
}

// ListAll handles GET /api/v1/admin/notifications.
func (c *NotificationController) ListAll(ctx *fiber.Ctx) error {
	query := new(model.ListNotificationsQuery)
	if err := ctx.QueryParser(query); err != nil {
		return fiber.ErrBadRequest
	}

	res, paging, err := c.UseCase.List(ctx.UserContext(), middleware.GetUserID(ctx), middleware.GetUserRole(ctx), query, true)
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[[]model.NotificationResponse]{
		Data:   res,
		Paging: paging,
	})
}

// UnreadCount handles GET /api/v1/notifications/unread-count.
func (c *NotificationController) UnreadCount(ctx *fiber.Ctx) error {
	res, err := c.UseCase.UnreadCount(ctx.UserContext(), middleware.GetUserID(ctx))
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[*model.UnreadCountResponse]{Data: res})
}

// MarkAsRead handles PATCH /api/v1/notifications/:id/read.
func (c *NotificationController) MarkAsRead(ctx *fiber.Ctx) error {
	res, err := c.UseCase.MarkAsRead(ctx.UserContext(), middleware.GetUserID(ctx), middleware.GetUserRole(ctx), ctx.Params("id"))
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[*model.NotificationResponse]{Data: res})
}

// MarkAllAsRead handles POST /api/v1/notifications/read-all.
func (c *NotificationController) MarkAllAsRead(ctx *fiber.Ctx) error {
	if err := c.UseCase.MarkAllAsRead(ctx.UserContext(), middleware.GetUserID(ctx)); err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[bool]{Data: true})
}

// Delete handles DELETE /api/v1/notifications/:id.
func (c *NotificationController) Delete(ctx *fiber.Ctx) error {
	if err := c.UseCase.Delete(ctx.UserContext(), middleware.GetUserID(ctx), middleware.GetUserRole(ctx), ctx.Params("id")); err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[bool]{Data: true})
}
