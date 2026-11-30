package config

import (
	httpdelivery "github.com/femas66/product-service/internal/delivery/http"
	"github.com/femas66/product-service/internal/delivery/http/route"
	"github.com/femas66/product-service/internal/gateway/messaging"
	"github.com/femas66/product-service/internal/gateway/order"
	"github.com/femas66/product-service/internal/gateway/storage"
	"github.com/femas66/product-service/internal/repository"
	"github.com/femas66/product-service/internal/usecase"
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
	DB           *gorm.DB
	Redis        *redis.Client
	App          *fiber.App
	Log          *logrus.Logger
	Validate     *validator.Validate
	JWTManager   *jwt.Manager
	KafkaWriter  *kafka.Writer
	ImageStorage *storage.ImageStorage
	OrderGateway *order.OrderGateway
	UploadConfig UploadConfig
	RedisConfig  RedisConfig
}

// Bootstrap wires repositories, gateways, usecases, controllers, and HTTP routes.
func Bootstrap(cfg *BootstrapConfig) {
	productRepo := repository.NewProductRepository(cfg.Log)
	reviewRepo := repository.NewReviewRepository(cfg.Log)
	purchaseRepo := repository.NewPurchaseRecordRepository(cfg.Log)
	cacheRepo := repository.NewProductCacheRepository(cfg.Redis, cfg.RedisConfig.CacheTTL, cfg.Log)
	productProducer := messaging.NewProductProducer(cfg.KafkaWriter, cfg.Log)

	productUC := usecase.NewProductUseCase(
		cfg.DB,
		cfg.Log,
		cfg.Validate,
		productRepo,
		cacheRepo,
		cfg.ImageStorage,
		productProducer,
	)
	reviewUC := usecase.NewReviewUseCase(
		cfg.DB,
		cfg.Log,
		cfg.Validate,
		productRepo,
		reviewRepo,
		purchaseRepo,
		cacheRepo,
		cfg.OrderGateway,
		productProducer,
	)

	productController := httpdelivery.NewProductController(productUC, cfg.UploadConfig.MaxSizeBytes, cfg.Log)
	reviewController := httpdelivery.NewReviewController(reviewUC, cfg.Log)
	healthController := httpdelivery.NewHealthController(cfg.DB, cfg.Redis, cfg.Log)

	route.Setup(route.Config{
		App:               cfg.App,
		JWTManager:        cfg.JWTManager,
		ImageStorage:      cfg.ImageStorage,
		ProductController: productController,
		ReviewController:  reviewController,
		HealthController:  healthController,
	})
}
