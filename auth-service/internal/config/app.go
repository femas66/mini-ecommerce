package config

import (
	httpdelivery "github.com/femas66/auth-service/internal/delivery/http"
	"github.com/femas66/auth-service/internal/delivery/http/route"
	"github.com/femas66/auth-service/internal/gateway/messaging"
	"github.com/femas66/auth-service/internal/repository"
	"github.com/femas66/auth-service/internal/usecase"
	"github.com/femas66/mini-ecommerce/pkg/jwt"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// BootstrapConfig holds infrastructure dependencies needed to wire the HTTP application.
type BootstrapConfig struct {
	DB          *gorm.DB
	Redis       *redis.Client
	App         *fiber.App
	Log         *logrus.Logger
	Validate    *validator.Validate
	JWTManager  *jwt.Manager
	KafkaWriter *kafka.Writer
}

// Bootstrap wires repositories, producers, usecases, controllers, and HTTP routes.
func Bootstrap(cfg *BootstrapConfig) {
	userRepository := repository.NewUserRepository(cfg.Log)
	tokenRepository := repository.NewTokenRepository(cfg.Redis, cfg.Log)
	userProducer := messaging.NewUserProducer(cfg.KafkaWriter, cfg.Log)

	authUseCase := usecase.NewAuthUseCase(
		cfg.DB,
		cfg.Log,
		cfg.Validate,
		userRepository,
		tokenRepository,
		cfg.JWTManager,
		userProducer,
	)
	userUseCase := usecase.NewUserUseCase(
		cfg.DB,
		cfg.Log,
		cfg.Validate,
		userRepository,
		tokenRepository,
		userProducer,
	)

	authController := httpdelivery.NewAuthController(authUseCase, cfg.Log)
	userController := httpdelivery.NewUserController(userUseCase, cfg.Log)
	healthController := httpdelivery.NewHealthController(cfg.DB, cfg.Redis, cfg.Log)

	route.Setup(route.Config{
		App:              cfg.App,
		JWTManager:       cfg.JWTManager,
		AuthController:   authController,
		UserController:   userController,
		HealthController: healthController,
	})
}
