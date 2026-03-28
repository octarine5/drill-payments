package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	Server   ServerConfig
	Redis    RedisConfig
	Postgres PostgresConfig
	Kafka    KafkaConfig
	Bank     BankConfig
	Wallet   WalletConfig
}

type ServerConfig struct {
	Port            string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	RateLimitPerSec int
	RateLimitBurst  int
}

type RedisConfig struct {
	Addr     string
	Password string
	DB       int
	PoolSize int
}

type PostgresConfig struct {
	DSN             string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

type KafkaConfig struct {
	Brokers        []string
	PaymentTopic   string
	ConsumerGroup  string
	DLQTopic       string
	NumPartitions  int
}

type BankConfig struct {
	BaseURL            string
	AuthToken          string
	TimeoutSec         int
	CircuitBreakerMax  int           // failures before open
	CircuitBreakerWait time.Duration // time in open before half-open
	RateLimitPerSec    int
}

type WalletConfig struct {
	MaxBalance int64 // max wallet balance in cents
}

func Load() *Config {
	return &Config{
		Server: ServerConfig{
			Port:            envOrDefault("SERVER_PORT", "8080"),
			ReadTimeout:     5 * time.Second,
			WriteTimeout:    10 * time.Second,
			RateLimitPerSec: envOrDefaultInt("RATE_LIMIT_PER_SEC", 1000),
			RateLimitBurst:  envOrDefaultInt("RATE_LIMIT_BURST", 50),
		},
		Redis: RedisConfig{
			Addr:     envOrDefault("REDIS_ADDR", "localhost:6379"),
			Password: envOrDefault("REDIS_PASSWORD", ""),
			DB:       envOrDefaultInt("REDIS_DB", 0),
			PoolSize: envOrDefaultInt("REDIS_POOL_SIZE", 100),
		},
		Postgres: PostgresConfig{
			DSN:             envOrDefault("POSTGRES_DSN", "postgres://localhost:5432/payments?sslmode=disable"),
			MaxOpenConns:    envOrDefaultInt("POSTGRES_MAX_OPEN_CONNS", 50),
			MaxIdleConns:    envOrDefaultInt("POSTGRES_MAX_IDLE_CONNS", 10),
			ConnMaxLifetime: 5 * time.Minute,
		},
		Kafka: KafkaConfig{
			Brokers:       []string{envOrDefault("KAFKA_BROKERS", "localhost:9092")},
			PaymentTopic:  envOrDefault("KAFKA_PAYMENT_TOPIC", "payment-events"),
			ConsumerGroup: envOrDefault("KAFKA_CONSUMER_GROUP", "payment-consumers"),
			DLQTopic:      envOrDefault("KAFKA_DLQ_TOPIC", "payment-events-dlq"),
			NumPartitions: envOrDefaultInt("KAFKA_NUM_PARTITIONS", 32),
		},
		Bank: BankConfig{
			BaseURL:            envOrDefault("BANK_BASE_URL", "https://api.bank.example.com"),
			AuthToken:          envOrDefault("BANK_AUTH_TOKEN", ""),
			TimeoutSec:         envOrDefaultInt("BANK_TIMEOUT_SEC", 5),
			CircuitBreakerMax:  envOrDefaultInt("CB_MAX_FAILURES", 5),
			CircuitBreakerWait: 30 * time.Second,
			RateLimitPerSec:    envOrDefaultInt("BANK_RATE_LIMIT", 5000),
		},
		Wallet: WalletConfig{
			MaxBalance: int64(envOrDefaultInt("WALLET_MAX_BALANCE_CENTS", 10000000)), // $100,000
		},
	}
}

func envOrDefault(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

func envOrDefaultInt(key string, defaultVal int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return defaultVal
}
