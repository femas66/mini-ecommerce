package http

import (
	"net/http"

	"github.com/femas66/auth-service/internal/model"
	"github.com/femas66/auth-service/internal/usecase"
	"github.com/femas66/mini-ecommerce/pkg/middleware"
	"github.com/gofiber/fiber/v2"
	"github.com/sirupsen/logrus"
)

// UserController handles admin user management HTTP endpoints.
type UserController struct {
	Log     *logrus.Logger
	UseCase *usecase.UserUseCase
}

// NewUserController constructs a UserController.
func NewUserController(useCase *usecase.UserUseCase, logger *logrus.Logger) *UserController {
	return &UserController{
		Log:     logger,
		UseCase: useCase,
	}
}

// Create handles POST /api/v1/admin/users.
func (c *UserController) Create(ctx *fiber.Ctx) error {
	request := new(model.CreateUserRequest)
	if err := ctx.BodyParser(request); err != nil {
		c.Log.Warnf("Failed to parse create user request body : %+v", err)
		return fiber.ErrBadRequest
	}

	res, err := c.UseCase.CreateUser(ctx.UserContext(), request)
	if err != nil {
		c.Log.Warnf("Failed to create user : %+v", err)
		return err
	}

	return ctx.Status(http.StatusCreated).JSON(model.WebResponse[*model.UserResponse]{Data: res})
}

// List handles GET /api/v1/admin/users.
func (c *UserController) List(ctx *fiber.Ctx) error {
	query := new(model.ListUsersQuery)
	if err := ctx.QueryParser(query); err != nil {
		c.Log.Warnf("Failed to parse list users query : %+v", err)
		return fiber.ErrBadRequest
	}

	res, paging, err := c.UseCase.ListUsers(ctx.UserContext(), query)
	if err != nil {
		c.Log.Warnf("Failed to list users : %+v", err)
		return err
	}

	return ctx.JSON(model.WebResponse[[]model.UserResponse]{
		Data:   res,
		Paging: paging,
	})
}

// GetByID handles GET /api/v1/admin/users/:id.
func (c *UserController) GetByID(ctx *fiber.Ctx) error {
	res, err := c.UseCase.GetUserByID(ctx.UserContext(), ctx.Params("id"))
	if err != nil {
		c.Log.Warnf("Failed to get user by id : %+v", err)
		return err
	}

	return ctx.JSON(model.WebResponse[*model.UserResponse]{Data: res})
}

// Update handles PUT/PATCH /api/v1/admin/users/:id.
func (c *UserController) Update(ctx *fiber.Ctx) error {
	request := new(model.UpdateUserRequest)
	if err := ctx.BodyParser(request); err != nil {
		c.Log.Warnf("Failed to parse update user request body : %+v", err)
		return fiber.ErrBadRequest
	}

	actorID := middleware.GetUserID(ctx)
	res, err := c.UseCase.UpdateUser(ctx.UserContext(), actorID, ctx.Params("id"), request)
	if err != nil {
		c.Log.Warnf("Failed to update user : %+v", err)
		return err
	}

	return ctx.JSON(model.WebResponse[*model.UserResponse]{Data: res})
}

// Delete handles DELETE /api/v1/admin/users/:id.
func (c *UserController) Delete(ctx *fiber.Ctx) error {
	actorID := middleware.GetUserID(ctx)
	if err := c.UseCase.DeleteUser(ctx.UserContext(), actorID, ctx.Params("id")); err != nil {
		c.Log.Warnf("Failed to delete user : %+v", err)
		return err
	}

	return ctx.JSON(model.WebResponse[bool]{Data: true})
}
