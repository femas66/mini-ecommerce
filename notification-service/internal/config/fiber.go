package config

import (
	"time"

	"github.com/femas66/mini-ecommerce/pkg/metrics"
	"github.com/femas66/mini-ecommerce/pkg/response"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/sirupsen/logrus"
)

// NewFiberApp creates a configured Fiber application with standard error handling and middlewares.
func NewFiberApp(cfg HTTPConfig, log *logrus.Logger) *fiber.App {
	app := fiber.New(fiber.Config{
		AppName:      "notification-service",
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			return response.HandleError(c, err)
		},
	})

	app.Use(recover.New())
	app.Use(cors.New())
	app.Use(metrics.Middleware("notification-service"))
	app.Use(requestLogger(log))

	return app
}

func requestLogger(log *logrus.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		latency := time.Since(start)

		entry := log.WithFields(logrus.Fields{
			"method":     c.Method(),
			"path":       c.Path(),
			"status":     c.Response().StatusCode(),
			"latency_ms": latency.Milliseconds(),
			"ip":         c.IP(),
		})
		if err != nil {
			entry.WithError(err).Warn("http request failed")
		} else {
			entry.Info("http request")
		}
		return err
	}
}
