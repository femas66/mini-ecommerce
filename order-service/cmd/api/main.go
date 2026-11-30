package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/femas66/mini-ecommerce/pkg/jwt"
	"github.com/femas66/mini-ecommerce/pkg/logger"
	"github.com/femas66/mini-ecommerce/pkg/validator"
	"github.com/femas66/order-service/internal/config"
	"github.com/femas66/order-service/internal/gateway/payment"
	"github.com/femas66/order-service/internal/gateway/product"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	log := logger.New(cfg.App.Name, cfg.App.LogLevel, cfg.App.Env)

	db, err := config.NewDatabase(cfg.Database, log)
	if err != nil {
		log.WithError(err).Fatal("failed to initialize database")
	}
	sqlDB, err := db.DB()
	if err != nil {
		log.WithError(err).Fatal("failed to retrieve underlying sql.DB")
	}
	defer func() {
		if cerr := sqlDB.Close(); cerr != nil {
			log.WithError(cerr).Warn("failed to close database connection")
		}
	}()

	redisClient, err := config.NewRedis(cfg.Redis)
	if err != nil {
		log.WithError(err).Fatal("failed to initialize redis")
	}
	defer func() {
		if cerr := redisClient.Close(); cerr != nil {
			log.WithError(cerr).Warn("failed to close redis connection")
		}
	}()

	kafkaWriter := config.NewKafkaWriter(cfg.Kafka)
	if kafkaWriter != nil {
		defer func() {
			if cerr := kafkaWriter.Close(); cerr != nil {
				log.WithError(cerr).Warn("failed to close kafka writer")
			}
		}()
	}

	jwtManager, err := jwt.NewManager(jwt.Config{
		AccessSecret:  cfg.JWT.AccessSecret,
		RefreshSecret: cfg.JWT.RefreshSecret,
		AccessTTL:     cfg.JWT.AccessTTL,
		RefreshTTL:    cfg.JWT.RefreshTTL,
		Issuer:        cfg.JWT.Issuer,
	})
	if err != nil {
		log.WithError(err).Fatal("failed to initialize jwt manager")
	}

	productGateway, closeProductConn, err := product.NewProductGateway(
		cfg.Product.HTTPURL,
		cfg.Product.GRPCEnabled,
		cfg.Product.GRPCAddr,
		cfg.Product.Timeout,
		log,
	)
	if err != nil {
		log.WithError(err).Fatal("failed to initialize product-service gateway")
	}
	defer func() {
		if cerr := closeProductConn(); cerr != nil {
			log.WithError(cerr).Warn("failed to close product-service connection")
		}
	}()

	sim := payment.NewSimulator(payment.SimulatorConfig{
		WebhookSecret:    cfg.Payment.WebhookSecret,
		ExpiryDuration:   cfg.Payment.ExpiryDuration,
		SimulatorBaseURL: cfg.Payment.SimulatorBaseURL,
	})

	validate := validator.New()
	app := config.NewFiberApp(cfg.HTTP, log)

	config.Bootstrap(&config.BootstrapConfig{
		DB:               db,
		Redis:            redisClient,
		App:              app,
		Log:              log,
		Validate:         validate,
		JWTManager:       jwtManager,
		KafkaWriter:      kafkaWriter,
		ProductGateway:   productGateway,
		PaymentSimulator: sim,
		PaymentConfig:    cfg.Payment,
	})

	errCh := make(chan error, 1)
	httpAddr := fmt.Sprintf("%s:%d", cfg.HTTP.Host, cfg.HTTP.Port)
	go func() {
		log.WithField("addr", httpAddr).Info("starting HTTP server")
		if listenErr := app.Listen(httpAddr); listenErr != nil {
			errCh <- fmt.Errorf("http server error: %w", listenErr)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-quit:
		log.WithField("signal", sig.String()).Info("shutting down server")
	case srvErr := <-errCh:
		log.WithError(srvErr).Error("server terminated unexpectedly")
	}

	shutdownTimeout := cfg.HTTP.ShutdownTimeout
	if shutdownTimeout <= 0 {
		shutdownTimeout = 15 * time.Second
	}
	if err := app.ShutdownWithTimeout(shutdownTimeout); err != nil {
		log.WithError(err).Warn("HTTP graceful shutdown failed")
	}

	log.Info("order-service stopped")
}
