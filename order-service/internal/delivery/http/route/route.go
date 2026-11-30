package route

import (
	"github.com/femas66/mini-ecommerce/pkg/jwt"
	"github.com/femas66/mini-ecommerce/pkg/metrics"
	"github.com/femas66/mini-ecommerce/pkg/middleware"
	httpdelivery "github.com/femas66/order-service/internal/delivery/http"
	"github.com/gofiber/fiber/v2"
)

// Config holds dependencies needed to register HTTP routes.
type Config struct {
	App               *fiber.App
	JWTManager        *jwt.Manager
	AllowSimulator    bool
	OrderController   *httpdelivery.OrderController
	PaymentController *httpdelivery.PaymentController
	HealthController  *httpdelivery.HealthController
}

// Setup registers all HTTP endpoints and middlewares on the Fiber app.
func Setup(cfg Config) {
	if cfg.HealthController != nil {
		cfg.App.Get("/healthz", cfg.HealthController.Liveness)
		cfg.App.Get("/readyz", cfg.HealthController.Readiness)
	}
	cfg.App.Get("/metrics", metrics.Handler())

	authMW := middleware.AuthRequired(cfg.JWTManager)
	adminMW := middleware.RequireRoles(jwt.RoleAdmin)

	v1 := cfg.App.Group("/api/v1")

	// Customer & authenticated order routes
	orders := v1.Group("/orders")
	orders.Post("", authMW, cfg.OrderController.Create)
	orders.Get("", authMW, cfg.OrderController.ListMine)
	orders.Get("/purchase-check", authMW, cfg.OrderController.CheckPurchase)
	orders.Get("/:id", authMW, cfg.OrderController.GetByID)
	orders.Post("/:id/cancel", authMW, cfg.OrderController.Cancel)
	orders.Post("/:id/complete", authMW, cfg.OrderController.Complete)
	orders.Post("/:id/pay", authMW, cfg.PaymentController.CreateForOrder)
	orders.Get("/:id/payment", authMW, cfg.PaymentController.GetByOrderID)

	// Admin/seller order management routes
	adminOrders := v1.Group("/admin/orders")
	adminOrders.Get("", authMW, adminMW, cfg.OrderController.ListAll)
	adminOrders.Patch("/:id/status", authMW, adminMW, cfg.OrderController.UpdateStatus)

	// Payment gateway webhook & sandbox simulator routes
	payments := v1.Group("/payments")
	payments.Post("/webhook", cfg.PaymentController.Webhook)
	if cfg.AllowSimulator {
		payments.Post("/simulate", authMW, cfg.PaymentController.Simulate)
	}
}
