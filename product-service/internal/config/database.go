package config

import (
	"fmt"

	"github.com/femas66/product-service/internal/entity"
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
		if err := db.AutoMigrate(&entity.Product{}, &entity.Review{}, &entity.PurchaseRecord{}); err != nil {
			return nil, fmt.Errorf("auto migrate product tables: %w", err)
		}
		if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_reviews_product_user_active ON reviews (product_id, user_id) WHERE deleted_at IS NULL`).Error; err != nil {
			return nil, fmt.Errorf("create partial unique index on reviews: %w", err)
		}
		if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_records_unique ON purchase_records (user_id, product_id, order_id)`).Error; err != nil {
			return nil, fmt.Errorf("create unique index on purchase_records: %w", err)
		}
		log.Info("database auto-migration completed")
	}

	return db, nil
}
