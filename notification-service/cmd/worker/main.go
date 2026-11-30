package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/femas66/mini-ecommerce/pkg/logger"
	"github.com/femas66/mini-ecommerce/pkg/metrics"
	"github.com/femas66/mini-ecommerce/pkg/validator"
	"github.com/femas66/notification-service/internal/config"
	"github.com/femas66/notification-service/internal/delivery/messaging"
	"github.com/femas66/notification-service/internal/gateway/auth"
	"github.com/femas66/notification-service/internal/usecase"
	"github.com/sirupsen/logrus"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	log := logger.New(cfg.App.Name+"-worker", cfg.App.LogLevel, cfg.App.Env)
	log.Info("starting worker service")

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
		log.WithError(err).Warn("redis unavailable for worker; continuing without unread cache invalidation")
		redisClient = nil
	} else {
		defer func() {
			if cerr := redisClient.Close(); cerr != nil {
				log.WithError(cerr).Warn("failed to close redis connection")
			}
		}()
	}

	kafkaWriter := config.NewKafkaWriter(cfg.Kafka)
	if kafkaWriter != nil {
		defer func() {
			if cerr := kafkaWriter.Close(); cerr != nil {
				log.WithError(cerr).Warn("failed to close kafka writer")
			}
		}()
	}

	authGateway, closeAuthConn, err := auth.NewAuthGateway(
		cfg.AuthGRPC.Enabled,
		cfg.AuthGRPC.Addr,
		cfg.AuthGRPC.Timeout,
		log,
	)
	if err != nil {
		log.WithError(err).Fatal("failed to initialize auth-service gateway")
	}
	defer func() {
		if cerr := closeAuthConn(); cerr != nil {
			log.WithError(cerr).Warn("failed to close auth-service connection")
		}
	}()

	notifUC := config.BuildUseCase(&config.BootstrapConfig{
		DB:          db,
		Redis:       redisClient,
		Log:         log,
		Validate:    validator.New(),
		KafkaWriter: kafkaWriter,
		AuthGateway: authGateway,
		SMTPConfig:  cfg.SMTP,
		RedisConfig: cfg.Redis,
	})

	ctx, cancel := context.WithCancel(context.Background())
	metrics.StartWorkerServer(ctx, ":9100", log)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		RunUserConsumer(ctx, cfg, notifUC, log)
	}()
	go func() {
		defer wg.Done()
		RunOrderConsumer(ctx, cfg, notifUC, log)
	}()

	terminateSignals := make(chan os.Signal, 1)
	signal.Notify(terminateSignals, syscall.SIGINT, syscall.SIGTERM)

	sig := <-terminateSignals
	log.WithField("signal", sig.String()).Info("shutting down worker gracefully")
	cancel()

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		log.Info("all worker consumers stopped")
	case <-time.After(5 * time.Second):
		log.Warn("worker shutdown timed out waiting for consumers")
	}
}

// RunUserConsumer starts the Kafka consumer for auth user lifecycle events.
func RunUserConsumer(ctx context.Context, cfg *config.Config, uc *usecase.NotificationUseCase, log *logrus.Logger) {
	log.Info("setup user consumer")
	topic := cfg.Kafka.UserTopic
	if topic == "" {
		topic = "auth.user.events"
	}
	reader := config.NewKafkaConsumerGroup(cfg.Kafka, topic, log)
	handler := messaging.NewUserConsumer(uc, log)
	messaging.ConsumeTopic(ctx, reader, topic, log, handler.Consume)
}

// RunOrderConsumer starts the Kafka consumer for order & payment lifecycle events.
func RunOrderConsumer(ctx context.Context, cfg *config.Config, uc *usecase.NotificationUseCase, log *logrus.Logger) {
	log.Info("setup order consumer")
	topic := cfg.Kafka.OrderTopic
	if topic == "" {
		topic = "order.events"
	}
	reader := config.NewKafkaConsumerGroup(cfg.Kafka, topic, log)
	handler := messaging.NewOrderConsumer(uc, log)
	messaging.ConsumeTopic(ctx, reader, topic, log, handler.Consume)
}
