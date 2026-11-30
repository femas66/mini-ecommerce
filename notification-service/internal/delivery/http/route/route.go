package route

import (
	"github.com/femas66/mini-ecommerce/pkg/jwt"
	"github.com/femas66/mini-ecommerce/pkg/metrics"
	"github.com/femas66/mini-ecommerce/pkg/middleware"
	httpdelivery "github.com/femas66/notification-service/internal/delivery/http"
	"github.com/gofiber/fiber/v2"
)

// Config holds dependencies needed to register HTTP routes.
type Config struct {
	App                    *fiber.App
	JWTManager             *jwt.Manager
	NotificationController *httpdelivery.NotificationController
	HealthController       *httpdelivery.HealthController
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

	notifications := v1.Group("/notifications")
	notifications.Get("", authMW, cfg.NotificationController.ListMine)
	notifications.Get("/unread-count", authMW, cfg.NotificationController.UnreadCount)
	notifications.Post("/read-all", authMW, cfg.NotificationController.MarkAllAsRead)
	notifications.Patch("/:id/read", authMW, cfg.NotificationController.MarkAsRead)
	notifications.Delete("/:id", authMW, cfg.NotificationController.Delete)

	adminNotifications := v1.Group("/admin/notifications")
	adminNotifications.Post("", authMW, adminMW, cfg.NotificationController.Send)
	adminNotifications.Get("", authMW, adminMW, cfg.NotificationController.ListAll)
}
