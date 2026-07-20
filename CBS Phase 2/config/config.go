// Package config loads and validates all CBS configuration from environment variables.
package config

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

// Config is the root configuration for the entire CBS system.
type Config struct {
	Server      ServerConfig
	Postgres    PostgresConfig
	Redis       RedisConfig
	Kafka       KafkaConfig
	EventStore  EventStoreConfig
	Telemetry   TelemetryConfig
	Logger      LoggerConfig
	Auth        AuthConfig
	System      SystemConfig
}

type ServerConfig struct {
	Host         string `mapstructure:"host"`
	Port         int    `mapstructure:"port"`
	ReadTimeout  int    `mapstructure:"read_timeout_seconds"`
	WriteTimeout int    `mapstructure:"write_timeout_seconds"`
}

type PostgresConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	Database string `mapstructure:"database"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
	SSLMode  string `mapstructure:"ssl_mode"`
	MaxConns int32  `mapstructure:"max_conns"`
	MinConns int32  `mapstructure:"min_conns"`
}

type RedisConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
}

type KafkaConfig struct {
	Brokers []string `mapstructure:"brokers"`
	GroupID string   `mapstructure:"group_id"`
}

type EventStoreConfig struct {
	ConnectionString string `mapstructure:"connection_string"`
}

type TelemetryConfig struct {
	Enabled      bool   `mapstructure:"enabled"`
	OTLPEndpoint string `mapstructure:"otlp_endpoint"`
	ServiceName  string `mapstructure:"service_name"`
}

type LoggerConfig struct {
	Level  string `mapstructure:"level"`
	Pretty bool   `mapstructure:"pretty"`
}

// Load reads config from environment variables.
// All vars are prefixed with CBS_ (e.g. CBS_POSTGRES_HOST).
func Load() (*Config, error) {
	v := viper.New()
	v.SetEnvPrefix("CBS")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	// Server
	v.SetDefault("server.host", "0.0.0.0")
	v.SetDefault("server.port", 8000)
	v.SetDefault("server.read_timeout_seconds", 30)
	v.SetDefault("server.write_timeout_seconds", 30)

	// PostgreSQL
	v.SetDefault("postgres.host", "localhost")
	v.SetDefault("postgres.port", 5432)
	v.SetDefault("postgres.database", "cbs")
	v.SetDefault("postgres.user", "cbs")
	v.SetDefault("postgres.password", "cbs_secret")
	v.SetDefault("postgres.ssl_mode", "disable")
	v.SetDefault("postgres.max_conns", 20)
	v.SetDefault("postgres.min_conns", 2)

	// Redis
	v.SetDefault("redis.host", "localhost")
	v.SetDefault("redis.port", 6379)
	v.SetDefault("redis.password", "")
	v.SetDefault("redis.db", 0)

	// Kafka
	v.SetDefault("kafka.brokers", []string{"localhost:9092"})
	v.SetDefault("kafka.group_id", "cbs-core")

	// EventStore
	v.SetDefault("eventstore.connection_string", "esdb://localhost:2113?tls=false")

	// Telemetry
	v.SetDefault("telemetry.enabled", true)
	v.SetDefault("telemetry.otlp_endpoint", "localhost:4317")
	v.SetDefault("telemetry.service_name", "cbs-core")

	// Logger
	v.SetDefault("logger.level", "info")
	v.SetDefault("logger.pretty", false)

	// Auth — must be overridden in production
	v.SetDefault("auth.secret", "")

	// System accounts — set after seeding
	v.SetDefault("system.cash_suspense_account_id", "")
	v.SetDefault("system.nostro_ngn_account_id", "")
	v.SetDefault("system.vostro_firstbank_account_id", "")

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("config: unmarshal failed: %w", err)
	}
	return &cfg, nil
}

// AuthConfig holds JWT authentication configuration.
type AuthConfig struct {
	Secret string `mapstructure:"secret"`
}

// SystemConfig holds system account UUIDs required at startup.
type SystemConfig struct {
	CashSuspenseAccountID    string `mapstructure:"cash_suspense_account_id"`
	NostroNGNAccountID       string `mapstructure:"nostro_ngn_account_id"`
	VostroFirstBankAccountID string `mapstructure:"vostro_firstbank_account_id"`
}
