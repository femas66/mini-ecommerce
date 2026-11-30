package http

import (
	"context"
	"time"

	"github.com/femas66/notification-service/internal/model"
	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// HealthController exposes Kubernetes liveness and readiness probe endpoints.
type HealthController struct {
	DB    *gorm.DB
	Redis *redis.Client
	Log   *logrus.Logger
}

// NewHealthController constructs a HealthController.
func NewHealthController(db *gorm.DB, redis *redis.Client, logger *logrus.Logger) *HealthController {
	return &HealthController{
		DB:    db,
		Redis: redis,
		Log:   logger,
	}
}

// Liveness handles GET /healthz.
func (c *HealthController) Liveness(ctx *fiber.Ctx) error {
	return ctx.JSON(model.WebResponse[map[string]string]{
		Data: map[string]string{"status": "ok"},
	})
}

// Readiness handles GET /readyz.
func (c *HealthController) Readiness(ctx *fiber.Ctx) error {
	probeCtx, cancel := context.WithTimeout(ctx.UserContext(), 2*time.Second)
	defer cancel()

	if c.DB != nil {
		sqlDB, err := c.DB.DB()
		if err != nil || sqlDB.PingContext(probeCtx) != nil {
			return fiber.NewError(fiber.StatusServiceUnavailable, "database is not ready")
		}
	}

	if c.Redis != nil {
		if err := c.Redis.Ping(probeCtx).Err(); err != nil {
			return fiber.NewError(fiber.StatusServiceUnavailable, "redis is not ready")
		}
	}

	return ctx.JSON(model.WebResponse[map[string]string]{
		Data: map[string]string{"status": "ready"},
	})
}
