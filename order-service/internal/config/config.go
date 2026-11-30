package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config holds all configuration settings for order-service.
type Config struct {
	App      AppConfig
	HTTP     HTTPConfig
	Database DatabaseConfig
	Redis    RedisConfig
	Kafka    KafkaConfig
	JWT      JWTConfig
	Product  ProductServiceConfig
	Payment  PaymentConfig
}

type AppConfig struct {
	Name     string `mapstructure:"APP_NAME"`
	Env      string `mapstructure:"APP_ENV"`
	LogLevel string `mapstructure:"LOG_LEVEL"`
}

type HTTPConfig struct {
	Host            string        `mapstructure:"HTTP_HOST"`
	Port            int           `mapstructure:"HTTP_PORT"`
	ReadTimeout     time.Duration `mapstructure:"HTTP_READ_TIMEOUT"`
	WriteTimeout    time.Duration `mapstructure:"HTTP_WRITE_TIMEOUT"`
	ShutdownTimeout time.Duration `mapstructure:"HTTP_SHUTDOWN_TIMEOUT"`
}

type DatabaseConfig struct {
	Host            string        `mapstructure:"DB_HOST"`
	Port            int           `mapstructure:"DB_PORT"`
	User            string        `mapstructure:"DB_USER"`
	Password        string        `mapstructure:"DB_PASSWORD"`
	Name            string        `mapstructure:"DB_NAME"`
	SSLMode         string        `mapstructure:"DB_SSLMODE"`
	MaxIdleConns    int           `mapstructure:"DB_MAX_IDLE_CONNS"`
	MaxOpenConns    int           `mapstructure:"DB_MAX_OPEN_CONNS"`
	ConnMaxLifetime time.Duration `mapstructure:"DB_CONN_MAX_LIFETIME"`
	AutoMigrate     bool          `mapstructure:"DB_AUTO_MIGRATE"`
}

type RedisConfig struct {
	Addr     string `mapstructure:"REDIS_ADDR"`
	Password string `mapstructure:"REDIS_PASSWORD"`
	DB       int    `mapstructure:"REDIS_DB"`
}

type KafkaConfig struct {
	Enabled       bool   `mapstructure:"KAFKA_ENABLED"`
	Brokers       string `mapstructure:"KAFKA_BROKERS"`
	OrderTopic    string `mapstructure:"KAFKA_ORDER_TOPIC"`
	ProductTopic  string `mapstructure:"KAFKA_PRODUCT_TOPIC"`
	ConsumerGroup string `mapstructure:"KAFKA_CONSUMER_GROUP"`
}

type JWTConfig struct {
	AccessSecret  string        `mapstructure:"JWT_ACCESS_SECRET"`
	RefreshSecret string        `mapstructure:"JWT_REFRESH_SECRET"`
	AccessTTL     time.Duration `mapstructure:"JWT_ACCESS_TTL"`
	RefreshTTL    time.Duration `mapstructure:"JWT_REFRESH_TTL"`
	Issuer        string        `mapstructure:"JWT_ISSUER"`
}

type ProductServiceConfig struct {
	HTTPURL     string        `mapstructure:"PRODUCT_HTTP_URL"`
	GRPCEnabled bool          `mapstructure:"PRODUCT_GRPC_ENABLED"`
	GRPCAddr    string        `mapstructure:"PRODUCT_GRPC_ADDR"`
	Timeout     time.Duration `mapstructure:"PRODUCT_TIMEOUT"`
}

type PaymentConfig struct {
	WebhookSecret       string        `mapstructure:"PAYMENT_WEBHOOK_SECRET"`
	ExpiryDuration      time.Duration `mapstructure:"PAYMENT_EXPIRY_DURATION"`
	SimulatorBaseURL    string        `mapstructure:"PAYMENT_SIMULATOR_BASE_URL"`
	AllowSimulatorRoute bool          `mapstructure:"PAYMENT_ALLOW_SIMULATOR"`
}

// DSN returns a PostgreSQL connection string for GORM.
func (d DatabaseConfig) DSN() string {
	return fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%d sslmode=%s TimeZone=UTC",
		d.Host, d.User, d.Password, d.Name, d.Port, d.SSLMode,
	)
}

// BrokerList parses comma-separated Kafka broker addresses.
func (k KafkaConfig) BrokerList() []string {
	parts := strings.Split(k.Brokers, ",")
	brokers := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			brokers = append(brokers, trimmed)
		}
	}
	return brokers
}

// Load reads configuration from .env (if present) and environment variables.
func Load() (*Config, error) {
	v := viper.New()

	v.SetDefault("APP_NAME", "order-service")
	v.SetDefault("APP_ENV", "development")
	v.SetDefault("LOG_LEVEL", "info")

	v.SetDefault("HTTP_HOST", "0.0.0.0")
	v.SetDefault("HTTP_PORT", 8083)
	v.SetDefault("HTTP_READ_TIMEOUT", "15s")
	v.SetDefault("HTTP_WRITE_TIMEOUT", "15s")
	v.SetDefault("HTTP_SHUTDOWN_TIMEOUT", "15s")

	v.SetDefault("DB_HOST", "localhost")
	v.SetDefault("DB_PORT", 5432)
	v.SetDefault("DB_USER", "postgres")
	v.SetDefault("DB_PASSWORD", "postgres")
	v.SetDefault("DB_NAME", "order_db")
	v.SetDefault("DB_SSLMODE", "disable")
	v.SetDefault("DB_MAX_IDLE_CONNS", 10)
	v.SetDefault("DB_MAX_OPEN_CONNS", 50)
	v.SetDefault("DB_CONN_MAX_LIFETIME", "30m")
	v.SetDefault("DB_AUTO_MIGRATE", true)

	v.SetDefault("REDIS_ADDR", "localhost:6379")
	v.SetDefault("REDIS_PASSWORD", "")
	v.SetDefault("REDIS_DB", 0)

	v.SetDefault("KAFKA_ENABLED", false)
	v.SetDefault("KAFKA_BROKERS", "localhost:9092")
	v.SetDefault("KAFKA_ORDER_TOPIC", "order.events")
	v.SetDefault("KAFKA_PRODUCT_TOPIC", "product.events")
	v.SetDefault("KAFKA_CONSUMER_GROUP", "order-service-worker")

	v.SetDefault("JWT_ACCESS_SECRET", "change-me-access-secret-in-production")
	v.SetDefault("JWT_REFRESH_SECRET", "change-me-refresh-secret-in-production")
	v.SetDefault("JWT_ACCESS_TTL", "15m")
	v.SetDefault("JWT_REFRESH_TTL", "168h")
	v.SetDefault("JWT_ISSUER", "mini-ecommerce-auth")

	v.SetDefault("PRODUCT_HTTP_URL", "http://localhost:8082")
	v.SetDefault("PRODUCT_GRPC_ENABLED", false)
	v.SetDefault("PRODUCT_GRPC_ADDR", "product-service:9082")
	v.SetDefault("PRODUCT_TIMEOUT", "3s")

	v.SetDefault("PAYMENT_WEBHOOK_SECRET", "sim-payment-gateway-secret-key")
	v.SetDefault("PAYMENT_EXPIRY_DURATION", "15m")
	v.SetDefault("PAYMENT_SIMULATOR_BASE_URL", "http://localhost:8083/api/v1/payments/simulate")
	v.SetDefault("PAYMENT_ALLOW_SIMULATOR", true)

	v.SetConfigFile(".env")
	v.SetConfigType("env")
	v.AutomaticEnv()

	_ = v.ReadInConfig()

	cfg := &Config{}
	if err := v.Unmarshal(&cfg.App); err != nil {
		return nil, fmt.Errorf("unmarshal app config: %w", err)
	}
	if err := v.Unmarshal(&cfg.HTTP); err != nil {
		return nil, fmt.Errorf("unmarshal http config: %w", err)
	}
	if err := v.Unmarshal(&cfg.Database); err != nil {
		return nil, fmt.Errorf("unmarshal database config: %w", err)
	}
	if err := v.Unmarshal(&cfg.Redis); err != nil {
		return nil, fmt.Errorf("unmarshal redis config: %w", err)
	}
	if err := v.Unmarshal(&cfg.Kafka); err != nil {
		return nil, fmt.Errorf("unmarshal kafka config: %w", err)
	}
	if err := v.Unmarshal(&cfg.JWT); err != nil {
		return nil, fmt.Errorf("unmarshal jwt config: %w", err)
	}
	if err := v.Unmarshal(&cfg.Product); err != nil {
		return nil, fmt.Errorf("unmarshal product config: %w", err)
	}
	if err := v.Unmarshal(&cfg.Payment); err != nil {
		return nil, fmt.Errorf("unmarshal payment config: %w", err)
	}

	return cfg, nil
}
