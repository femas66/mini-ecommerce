package config

import (
	"fmt"

	"github.com/femas66/order-service/internal/entity"
	"github.com/sirupsen/logrus"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// NewDatabase opens a PostgreSQL GORM connection, configures pooling, and runs migrations if enabled.
func NewDatabase(cfg DatabaseConfig, log *logrus.Logger) (*gorm.DB, error) {
	gormCfg := &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Warn),
	}

	db, err := gorm.Open(postgres.Open(cfg.DSN()), gormCfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get underlying sql.DB: %w", err)
	}

	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)

	if err := sqlDB.Ping(); err != nil {
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	if cfg.AutoMigrate {
		if err := db.AutoMigrate(
			&entity.Order{},
			&entity.OrderItem{},
			&entity.Payment{},
			&entity.ProductSnapshot{},
		); err != nil {
			return nil, fmt.Errorf("auto migrate order tables: %w", err)
		}
		if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_orders_user_idempotency ON orders (user_id, idempotency_key) WHERE idempotency_key <> ''`).Error; err != nil {
			return nil, fmt.Errorf("create partial unique index on orders.idempotency_key: %w", err)
		}
		log.Info("database auto-migration completed")
	}

	return db, nil
}
