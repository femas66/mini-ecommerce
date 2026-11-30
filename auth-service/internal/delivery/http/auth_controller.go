package http

import (
	"net/http"

	"github.com/femas66/auth-service/internal/model"
	"github.com/femas66/auth-service/internal/usecase"
	"github.com/femas66/mini-ecommerce/pkg/middleware"
	"github.com/gofiber/fiber/v2"
	"github.com/sirupsen/logrus"
)

// AuthController handles authentication HTTP endpoints.
type AuthController struct {
	Log     *logrus.Logger
	UseCase *usecase.AuthUseCase
}

// NewAuthController constructs an AuthController.
func NewAuthController(useCase *usecase.AuthUseCase, logger *logrus.Logger) *AuthController {
	return &AuthController{
		Log:     logger,
		UseCase: useCase,
	}
}

// Register handles POST /api/v1/auth/register.
func (c *AuthController) Register(ctx *fiber.Ctx) error {
	request := new(model.RegisterRequest)
	if err := ctx.BodyParser(request); err != nil {
		c.Log.Warnf("Failed to parse register request body : %+v", err)
		return fiber.ErrBadRequest
	}

	res, err := c.UseCase.Register(ctx.UserContext(), request)
	if err != nil {
		c.Log.Warnf("Failed to register user : %+v", err)
		return err
	}

	return ctx.Status(http.StatusCreated).JSON(model.WebResponse[*model.AuthResponse]{Data: res})
}

// Login handles POST /api/v1/auth/login.
func (c *AuthController) Login(ctx *fiber.Ctx) error {
	request := new(model.LoginRequest)
	if err := ctx.BodyParser(request); err != nil {
		c.Log.Warnf("Failed to parse login request body : %+v", err)
		return fiber.ErrBadRequest
	}

	res, err := c.UseCase.Login(ctx.UserContext(), request)
	if err != nil {
		c.Log.Warnf("Failed to login user : %+v", err)
		return err
	}

	return ctx.JSON(model.WebResponse[*model.AuthResponse]{Data: res})
}

// Refresh handles POST /api/v1/auth/refresh.
func (c *AuthController) Refresh(ctx *fiber.Ctx) error {
	request := new(model.RefreshTokenRequest)
	if err := ctx.BodyParser(request); err != nil {
		c.Log.Warnf("Failed to parse refresh request body : %+v", err)
		return fiber.ErrBadRequest
	}

	res, err := c.UseCase.RefreshToken(ctx.UserContext(), request)
	if err != nil {
		c.Log.Warnf("Failed to refresh token : %+v", err)
		return err
	}

	return ctx.JSON(model.WebResponse[*model.AuthResponse]{Data: res})
}

// Logout handles POST /api/v1/auth/logout.
func (c *AuthController) Logout(ctx *fiber.Ctx) error {
	request := new(model.LogoutRequest)
	if err := ctx.BodyParser(request); err != nil {
		c.Log.Warnf("Failed to parse logout request body : %+v", err)
		return fiber.ErrBadRequest
	}

	if err := c.UseCase.Logout(ctx.UserContext(), request); err != nil {
		c.Log.Warnf("Failed to logout user : %+v", err)
		return err
	}

	return ctx.JSON(model.WebResponse[bool]{Data: true})
}

// Me handles GET /api/v1/auth/me.
func (c *AuthController) Me(ctx *fiber.Ctx) error {
	userID := middleware.GetUserID(ctx)
	res, err := c.UseCase.GetProfile(ctx.UserContext(), userID)
	if err != nil {
		c.Log.Warnf("Failed to get user profile : %+v", err)
		return err
	}

	return ctx.JSON(model.WebResponse[*model.UserResponse]{Data: res})
}
