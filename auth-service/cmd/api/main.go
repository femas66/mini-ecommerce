package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/femas66/auth-service/internal/config"
	"github.com/femas66/auth-service/internal/entity"
	"github.com/femas66/auth-service/internal/repository"
	"github.com/femas66/mini-ecommerce/pkg/jwt"
	"github.com/femas66/mini-ecommerce/pkg/logger"
	"github.com/femas66/mini-ecommerce/pkg/validator"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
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

	validate := validator.New()
	app := config.NewFiberApp(cfg.HTTP, log)

	if err := seedInitialAdmin(context.Background(), cfg.SeedAdmin, db, repository.NewUserRepository(log), log); err != nil {
		log.WithError(err).Fatal("failed to seed initial admin")
	}

	config.Bootstrap(&config.BootstrapConfig{
		DB:          db,
		Redis:       redisClient,
		App:         app,
		Log:         log,
		Validate:    validate,
		JWTManager:  jwtManager,
		KafkaWriter: kafkaWriter,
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

	log.Info("auth-service stopped")
}

func seedInitialAdmin(
	ctx context.Context,
	cfg config.SeedAdminConfig,
	db *gorm.DB,
	userRepo *repository.UserRepository,
	log *logrus.Logger,
) error {
	email := strings.ToLower(strings.TrimSpace(cfg.Email))
	if email == "" || cfg.Password == "" {
		return nil
	}

	total, err := userRepo.CountByEmail(db.WithContext(ctx), email)
	if err != nil {
		return err
	}
	if total > 0 {
		return nil
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(cfg.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	name := strings.TrimSpace(cfg.Name)
	if name == "" {
		name = "Super Admin"
	}

	admin := &entity.User{
		ID:           uuid.New(),
		Email:        email,
		Name:         name,
		PasswordHash: string(hash),
		Role:         jwt.RoleAdmin,
		IsActive:     true,
	}

	if err := userRepo.Create(db.WithContext(ctx), admin); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil
		}
		return err
	}

	log.WithField("email", email).Info("seeded initial admin user")
	return nil
}
