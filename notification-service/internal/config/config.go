package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config holds all configuration settings for notification-service.
type Config struct {
	App      AppConfig
	HTTP     HTTPConfig
	Database DatabaseConfig
	Redis    RedisConfig
	Kafka    KafkaConfig
	JWT      JWTConfig
	SMTP     SMTPConfig
	AuthGRPC AuthGRPCConfig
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
	Addr     string        `mapstructure:"REDIS_ADDR"`
	Password string        `mapstructure:"REDIS_PASSWORD"`
	DB       int           `mapstructure:"REDIS_DB"`
	CacheTTL time.Duration `mapstructure:"REDIS_CACHE_TTL"`
}

type KafkaConfig struct {
	Enabled       bool   `mapstructure:"KAFKA_ENABLED"`
	Brokers       string `mapstructure:"KAFKA_BROKERS"`
	Topic         string `mapstructure:"KAFKA_NOTIFICATION_TOPIC"`
	UserTopic     string `mapstructure:"KAFKA_USER_TOPIC"`
	OrderTopic    string `mapstructure:"KAFKA_ORDER_TOPIC"`
	ConsumerGroup string `mapstructure:"KAFKA_CONSUMER_GROUP"`
}

type JWTConfig struct {
	AccessSecret  string        `mapstructure:"JWT_ACCESS_SECRET"`
	RefreshSecret string        `mapstructure:"JWT_REFRESH_SECRET"`
	AccessTTL     time.Duration `mapstructure:"JWT_ACCESS_TTL"`
	RefreshTTL    time.Duration `mapstructure:"JWT_REFRESH_TTL"`
	Issuer        string        `mapstructure:"JWT_ISSUER"`
}

type SMTPConfig struct {
	Enabled  bool   `mapstructure:"SMTP_ENABLED"`
	Host     string `mapstructure:"SMTP_HOST"`
	Port     int    `mapstructure:"SMTP_PORT"`
	Username string `mapstructure:"SMTP_USERNAME"`
	Password string `mapstructure:"SMTP_PASSWORD"`
	From     string `mapstructure:"SMTP_FROM"`
}

type AuthGRPCConfig struct {
	Enabled bool          `mapstructure:"AUTH_GRPC_ENABLED"`
	Addr    string        `mapstructure:"AUTH_GRPC_ADDR"`
	Timeout time.Duration `mapstructure:"AUTH_GRPC_TIMEOUT"`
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

	v.SetDefault("APP_NAME", "notification-service")
	v.SetDefault("APP_ENV", "development")
	v.SetDefault("LOG_LEVEL", "info")

	v.SetDefault("HTTP_HOST", "0.0.0.0")
	v.SetDefault("HTTP_PORT", 8084)
	v.SetDefault("HTTP_READ_TIMEOUT", "15s")
	v.SetDefault("HTTP_WRITE_TIMEOUT", "15s")
	v.SetDefault("HTTP_SHUTDOWN_TIMEOUT", "15s")

	v.SetDefault("DB_HOST", "localhost")
	v.SetDefault("DB_PORT", 5432)
	v.SetDefault("DB_USER", "postgres")
	v.SetDefault("DB_PASSWORD", "postgres")
	v.SetDefault("DB_NAME", "notification_db")
	v.SetDefault("DB_SSLMODE", "disable")
	v.SetDefault("DB_MAX_IDLE_CONNS", 10)
	v.SetDefault("DB_MAX_OPEN_CONNS", 50)
	v.SetDefault("DB_CONN_MAX_LIFETIME", "30m")
	v.SetDefault("DB_AUTO_MIGRATE", true)

	v.SetDefault("REDIS_ADDR", "localhost:6379")
	v.SetDefault("REDIS_PASSWORD", "")
	v.SetDefault("REDIS_DB", 0)
	v.SetDefault("REDIS_CACHE_TTL", "5m")

	v.SetDefault("KAFKA_ENABLED", false)
	v.SetDefault("KAFKA_BROKERS", "localhost:9092")
	v.SetDefault("KAFKA_NOTIFICATION_TOPIC", "notification.events")
	v.SetDefault("KAFKA_USER_TOPIC", "auth.user.events")
	v.SetDefault("KAFKA_ORDER_TOPIC", "order.events")
	v.SetDefault("KAFKA_CONSUMER_GROUP", "notification-service-worker")

	v.SetDefault("JWT_ACCESS_SECRET", "change-me-access-secret-in-production")
	v.SetDefault("JWT_REFRESH_SECRET", "change-me-refresh-secret-in-production")
	v.SetDefault("JWT_ACCESS_TTL", "15m")
	v.SetDefault("JWT_REFRESH_TTL", "168h")
	v.SetDefault("JWT_ISSUER", "mini-ecommerce-auth")

	v.SetDefault("SMTP_ENABLED", false)
	v.SetDefault("SMTP_HOST", "localhost")
	v.SetDefault("SMTP_PORT", 1025)
	v.SetDefault("SMTP_USERNAME", "")
	v.SetDefault("SMTP_PASSWORD", "")
	v.SetDefault("SMTP_FROM", "noreply@mini-ecommerce.local")

	v.SetDefault("AUTH_GRPC_ENABLED", false)
	v.SetDefault("AUTH_GRPC_ADDR", "auth-service:9081")
	v.SetDefault("AUTH_GRPC_TIMEOUT", "3s")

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
	if err := v.Unmarshal(&cfg.SMTP); err != nil {
		return nil, fmt.Errorf("unmarshal smtp config: %w", err)
	}
	if err := v.Unmarshal(&cfg.AuthGRPC); err != nil {
		return nil, fmt.Errorf("unmarshal auth grpc config: %w", err)
	}

	return cfg, nil
}
