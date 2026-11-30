package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/femas66/auth-service/internal/config"
	"github.com/femas66/auth-service/internal/delivery/messaging"
	"github.com/femas66/mini-ecommerce/pkg/logger"
	"github.com/femas66/mini-ecommerce/pkg/metrics"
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

	ctx, cancel := context.WithCancel(context.Background())
	metrics.StartWorkerServer(ctx, ":9100", log)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		RunUserConsumer(ctx, cfg, log)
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

// RunUserConsumer starts the Kafka consumer for auth user events.
func RunUserConsumer(ctx context.Context, cfg *config.Config, log *logrus.Logger) {
	log.Info("setup user consumer")
	topic := cfg.Kafka.Topic
	if topic == "" {
		topic = "auth.user.events"
	}
	userConsumerGroup := config.NewKafkaConsumerGroup(cfg.Kafka, topic, log)
	userHandler := messaging.NewUserConsumer(log)
	messaging.ConsumeTopic(ctx, userConsumerGroup, topic, log, userHandler.Consume)
}
