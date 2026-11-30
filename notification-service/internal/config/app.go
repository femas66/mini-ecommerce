package config

import (
	"github.com/femas66/mini-ecommerce/pkg/jwt"
	httpdelivery "github.com/femas66/notification-service/internal/delivery/http"
	"github.com/femas66/notification-service/internal/delivery/http/route"
	"github.com/femas66/notification-service/internal/gateway/auth"
	"github.com/femas66/notification-service/internal/gateway/messaging"
	"github.com/femas66/notification-service/internal/gateway/sender"
	"github.com/femas66/notification-service/internal/repository"
	"github.com/femas66/notification-service/internal/usecase"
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
	AuthGateway *auth.AuthGateway
	SMTPConfig  SMTPConfig
	RedisConfig RedisConfig
}

// BuildUseCase constructs NotificationUseCase shared across HTTP API and Kafka worker.
func BuildUseCase(cfg *BootstrapConfig) *usecase.NotificationUseCase {
	notifRepo := repository.NewNotificationRepository(cfg.Log)
	contactRepo := repository.NewUserContactRepository(cfg.Log)
	unreadCache := repository.NewUnreadCacheRepository(cfg.Redis, cfg.RedisConfig.CacheTTL, cfg.Log)
	producer := messaging.NewNotificationProducer(cfg.KafkaWriter, cfg.Log)
	emailSender := sender.NewEmailSender(sender.SMTPConfig{
		Enabled:  cfg.SMTPConfig.Enabled,
		Host:     cfg.SMTPConfig.Host,
		Port:     cfg.SMTPConfig.Port,
		Username: cfg.SMTPConfig.Username,
		Password: cfg.SMTPConfig.Password,
		From:     cfg.SMTPConfig.From,
	}, cfg.Log)

	return usecase.NewNotificationUseCase(
		cfg.DB,
		cfg.Log,
		cfg.Validate,
		notifRepo,
		contactRepo,
		unreadCache,
		emailSender,
		cfg.AuthGateway,
		producer,
	)
}

// Bootstrap wires repositories, gateways, usecases, controllers, and HTTP routes.
func Bootstrap(cfg *BootstrapConfig) {
	notifUC := BuildUseCase(cfg)
	notifController := httpdelivery.NewNotificationController(notifUC, cfg.Log)
	healthController := httpdelivery.NewHealthController(cfg.DB, cfg.Redis, cfg.Log)

	route.Setup(route.Config{
		App:                    cfg.App,
		JWTManager:             cfg.JWTManager,
		NotificationController: notifController,
		HealthController:       healthController,
	})
}
