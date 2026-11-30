package config

import (
	"github.com/femas66/mini-ecommerce/pkg/jwt"
	httpdelivery "github.com/femas66/order-service/internal/delivery/http"
	"github.com/femas66/order-service/internal/delivery/http/route"
	"github.com/femas66/order-service/internal/gateway/messaging"
	"github.com/femas66/order-service/internal/gateway/payment"
	"github.com/femas66/order-service/internal/gateway/product"
	"github.com/femas66/order-service/internal/repository"
	"github.com/femas66/order-service/internal/usecase"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// BootstrapConfig holds infrastructure dependencies needed to wire the HTTP application.
type BootstrapConfig struct {
	DB               *gorm.DB
	Redis            *redis.Client
	App              *fiber.App
	Log              *logrus.Logger
	Validate         *validator.Validate
	JWTManager       *jwt.Manager
	KafkaWriter      *kafka.Writer
	ProductGateway   *product.ProductGateway
	PaymentSimulator *payment.Simulator
	PaymentConfig    PaymentConfig
}

// Bootstrap wires repositories, gateways, usecases, controllers, and HTTP routes.
func Bootstrap(cfg *BootstrapConfig) {
	orderRepo := repository.NewOrderRepository(cfg.Log)
	paymentRepo := repository.NewPaymentRepository(cfg.Log)
	snapshotRepo := repository.NewProductSnapshotRepository(cfg.Log)
	orderProducer := messaging.NewOrderProducer(cfg.KafkaWriter, cfg.Log)

	sim := cfg.PaymentSimulator
	if sim == nil {
		sim = payment.NewSimulator(payment.SimulatorConfig{
			WebhookSecret:    cfg.PaymentConfig.WebhookSecret,
			ExpiryDuration:   cfg.PaymentConfig.ExpiryDuration,
			SimulatorBaseURL: cfg.PaymentConfig.SimulatorBaseURL,
		})
	}

	orderUC := usecase.NewOrderUseCase(
		cfg.DB,
		cfg.Log,
		cfg.Validate,
		orderRepo,
		paymentRepo,
		snapshotRepo,
		cfg.ProductGateway,
		sim,
		orderProducer,
	)
	paymentUC := usecase.NewPaymentUseCase(
		cfg.DB,
		cfg.Log,
		cfg.Validate,
		orderRepo,
		paymentRepo,
		sim,
		orderProducer,
	)

	orderController := httpdelivery.NewOrderController(orderUC, cfg.Log)
	paymentController := httpdelivery.NewPaymentController(paymentUC, cfg.Log)
	healthController := httpdelivery.NewHealthController(cfg.DB, cfg.Redis, cfg.Log)

	route.Setup(route.Config{
		App:               cfg.App,
		JWTManager:        cfg.JWTManager,
		AllowSimulator:    cfg.PaymentConfig.AllowSimulatorRoute,
		OrderController:   orderController,
		PaymentController: paymentController,
		HealthController:  healthController,
	})
}
