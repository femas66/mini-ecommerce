package route

import (
	httpdelivery "github.com/femas66/auth-service/internal/delivery/http"
	"github.com/femas66/mini-ecommerce/pkg/jwt"
	"github.com/femas66/mini-ecommerce/pkg/metrics"
	"github.com/femas66/mini-ecommerce/pkg/middleware"
	"github.com/gofiber/fiber/v2"
)

// Config holds dependencies needed to register HTTP routes.
type Config struct {
	App              *fiber.App
	JWTManager       *jwt.Manager
	AuthController   *httpdelivery.AuthController
	UserController   *httpdelivery.UserController
	HealthController *httpdelivery.HealthController
}

// Setup registers all HTTP endpoints and middlewares on the Fiber app.
func Setup(cfg Config) {
	if cfg.HealthController != nil {
		cfg.App.Get("/healthz", cfg.HealthController.Liveness)
		cfg.App.Get("/readyz", cfg.HealthController.Readiness)
	}
	cfg.App.Get("/metrics", metrics.Handler())

	v1 := cfg.App.Group("/api/v1")

	auth := v1.Group("/auth")
	auth.Post("/register", cfg.AuthController.Register)
	auth.Post("/login", cfg.AuthController.Login)
	auth.Post("/refresh", cfg.AuthController.Refresh)

	authProtected := auth.Group("", middleware.AuthRequired(cfg.JWTManager))
	authProtected.Post("/logout", cfg.AuthController.Logout)
	authProtected.Get("/me", cfg.AuthController.Me)

	adminUsers := v1.Group(
		"/admin/users",
		middleware.AuthRequired(cfg.JWTManager),
		middleware.RequireRoles(jwt.RoleAdmin),
	)
	adminUsers.Post("", cfg.UserController.Create)
	adminUsers.Get("", cfg.UserController.List)
	adminUsers.Get("/:id", cfg.UserController.GetByID)
	adminUsers.Put("/:id", cfg.UserController.Update)
	adminUsers.Patch("/:id", cfg.UserController.Update)
	adminUsers.Delete("/:id", cfg.UserController.Delete)
}
