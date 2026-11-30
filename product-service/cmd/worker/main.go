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
	"github.com/femas66/product-service/internal/config"
	"github.com/femas66/product-service/internal/delivery/messaging"
	"github.com/femas66/product-service/internal/repository"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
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

	ctx, cancel := context.WithCancel(context.Background())
	metrics.StartWorkerServer(ctx, ":9100", log)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		RunOrderConsumer(ctx, cfg, db, log)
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

// RunOrderConsumer starts the Kafka consumer for order completion events.
func RunOrderConsumer(ctx context.Context, cfg *config.Config, db *gorm.DB, log *logrus.Logger) {
	log.Info("setup order consumer")
	topic := cfg.Kafka.OrderTopic
	if topic == "" {
		topic = "order.events"
	}
	orderConsumerGroup := config.NewKafkaConsumerGroup(cfg.Kafka, topic, log)
	purchaseRepo := repository.NewPurchaseRecordRepository(log)
	orderHandler := messaging.NewOrderConsumer(db, purchaseRepo, log)
	messaging.ConsumeTopic(ctx, orderConsumerGroup, topic, log, orderHandler.Consume)
}
