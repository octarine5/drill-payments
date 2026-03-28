package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/payments-system/payments/config"
	"github.com/payments-system/payments/internal/api"
	"github.com/payments-system/payments/internal/bank"
	"github.com/payments-system/payments/internal/inventory"
	"github.com/payments-system/payments/internal/observability"
	"github.com/payments-system/payments/internal/queue"
	"github.com/payments-system/payments/internal/repository"
	"github.com/payments-system/payments/internal/service"
	"github.com/payments-system/payments/internal/wallet"
	"github.com/payments-system/payments/pkg/circuitbreaker"
	"github.com/payments-system/payments/pkg/idempotency"
	"github.com/payments-system/payments/pkg/ratelimiter"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog/log"
)

func main() {
	cfg := config.Load()
	observability.InitLogging(os.Getenv("ENV"))

	log.Info().Str("port", cfg.Server.Port).Msg("starting payment service")

	// Redis
	redisClient := redis.NewClient(&redis.Options{
		Addr:     cfg.Redis.Addr,
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
		PoolSize: cfg.Redis.PoolSize,
	})
	defer redisClient.Close()

	ctx := context.Background()
	if err := redisClient.Ping(ctx).Err(); err != nil {
		log.Fatal().Err(err).Msg("failed to connect to Redis")
	}

	// PostgreSQL
	db, err := sql.Open("postgres", cfg.Postgres.DSN)
	if err != nil {
		log.Fatal().Err(err).Msg("failed to open PostgreSQL connection")
	}
	defer db.Close()
	db.SetMaxOpenConns(cfg.Postgres.MaxOpenConns)
	db.SetMaxIdleConns(cfg.Postgres.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.Postgres.ConnMaxLifetime)

	if err := db.PingContext(ctx); err != nil {
		log.Fatal().Err(err).Msg("failed to ping PostgreSQL")
	}

	// Repositories
	redisRepo := repository.NewRedisRepository(redisClient)
	postgresRepo := repository.NewPostgresRepository(db)
	dualRepo := repository.NewDualWriteRepository(redisRepo, postgresRepo)

	// Bank client with circuit breaker and rate limiter
	cb := circuitbreaker.New(circuitbreaker.Config{
		MaxFailures:    cfg.Bank.CircuitBreakerMax,
		SuccessToClose: 3,
		OpenTimeout:    cfg.Bank.CircuitBreakerWait,
		OnStateChange: func(from, to circuitbreaker.State) {
			log.Warn().
				Str("from", from.String()).
				Str("to", to.String()).
				Msg("circuit breaker state changed")
			observability.CircuitBreakerState.WithLabelValues("bank").Set(float64(to))
		},
	})
	bankLimiter := ratelimiter.New(cfg.Bank.RateLimitPerSec, cfg.Bank.RateLimitPerSec)
	mockBank := bank.NewMockClient()
	resilientBank := bank.NewResilientClient(mockBank, cb, bankLimiter)

	// Services
	walletSvc := wallet.NewService(redisClient, cfg.Wallet.MaxBalance)
	inventorySvc := inventory.NewService(redisClient)
	producer := queue.NewProducer(cfg.Kafka.Brokers, cfg.Kafka.PaymentTopic)
	defer producer.Close()

	saga := service.NewPaymentSaga(dualRepo, resilientBank, walletSvc, inventorySvc, producer)

	// API
	idemStore := idempotency.NewStore(redisClient)
	rateLimiterMiddleware := ratelimiter.NewPerClient(cfg.Server.RateLimitPerSec, cfg.Server.RateLimitBurst)
	handlers := api.NewHandlers(saga)
	router := api.NewRouter(handlers, idemStore, rateLimiterMiddleware)

	// Start Kafka consumer in background
	dlqProducer := queue.NewProducer(cfg.Kafka.Brokers, cfg.Kafka.DLQTopic)
	consumer := queue.NewConsumer(
		cfg.Kafka.Brokers, cfg.Kafka.PaymentTopic, cfg.Kafka.ConsumerGroup,
		inventorySvc, redisClient, dlqProducer,
	)
	consumerCtx, consumerCancel := context.WithCancel(ctx)
	defer consumerCancel()
	go func() {
		if err := consumer.Start(consumerCtx); err != nil {
			log.Error().Err(err).Msg("kafka consumer stopped")
		}
	}()

	// HTTP server with graceful shutdown
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%s", cfg.Server.Port),
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal().Err(err).Msg("server failed")
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info().Msg("shutting down server...")
	shutdownCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	consumerCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatal().Err(err).Msg("server forced to shutdown")
	}

	log.Info().Msg("server stopped")
}
