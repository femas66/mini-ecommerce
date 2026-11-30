package route

import (
	"github.com/femas66/mini-ecommerce/pkg/jwt"
	"github.com/femas66/mini-ecommerce/pkg/metrics"
	"github.com/femas66/mini-ecommerce/pkg/middleware"
	httpdelivery "github.com/femas66/product-service/internal/delivery/http"
	"github.com/femas66/product-service/internal/gateway/storage"
	"github.com/gofiber/fiber/v2"
)

// Config holds dependencies needed to register HTTP routes.
type Config struct {
	App               *fiber.App
	JWTManager        *jwt.Manager
	ImageStorage      *storage.ImageStorage
	ProductController *httpdelivery.ProductController
	ReviewController  *httpdelivery.ReviewController
	HealthController  *httpdelivery.HealthController
}

// Setup registers all HTTP endpoints, static asset headers, and middlewares.
func Setup(cfg Config) {
	if cfg.HealthController != nil {
		cfg.App.Get("/healthz", cfg.HealthController.Liveness)
		cfg.App.Get("/readyz", cfg.HealthController.Readiness)
	}
	cfg.App.Get("/metrics", metrics.Handler())

	if cfg.ImageStorage != nil {
		cfg.App.Use(cfg.ImageStorage.PublicPrefix(), func(c *fiber.Ctx) error {
			c.Set("X-Content-Type-Options", "nosniff")
			c.Set("Content-Security-Policy", "default-src 'none'")
			return c.Next()
		})
		cfg.App.Static(cfg.ImageStorage.PublicPrefix(), cfg.ImageStorage.Dir())
	}

	authMW := middleware.AuthRequired(cfg.JWTManager)
	adminMW := middleware.RequireRoles(jwt.RoleAdmin)

	v1 := cfg.App.Group("/api/v1")

	products := v1.Group("/products")
	// Public read endpoints
	products.Get("", cfg.ProductController.List)
	products.Get("/:id", cfg.ProductController.GetByID)
	products.Get("/:id/reviews", cfg.ReviewController.List)

	// Admin/seller product management endpoints
	products.Post("", authMW, adminMW, cfg.ProductController.Create)
	products.Put("/:id", authMW, adminMW, cfg.ProductController.Update)
	products.Patch("/:id", authMW, adminMW, cfg.ProductController.Update)
	products.Delete("/:id", authMW, adminMW, cfg.ProductController.Delete)

	// Authenticated customer review endpoints (purchase verified inside ReviewUseCase)
	products.Post("/:id/reviews", authMW, cfg.ReviewController.Create)
	products.Put("/:id/reviews/:reviewId", authMW, cfg.ReviewController.Update)
	products.Patch("/:id/reviews/:reviewId", authMW, cfg.ReviewController.Update)
	products.Delete("/:id/reviews/:reviewId", authMW, cfg.ReviewController.Delete)
}
