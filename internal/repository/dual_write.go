package repository

import (
	"context"

	"github.com/payments-system/payments/internal/domain"
	"github.com/rs/zerolog/log"
)

// DualWriteRepository writes to Redis (hot path) first, then async to Postgres (audit).
// Fix (Trace 3.2): Postgres failures are logged and retried, not silently dropped.
type DualWriteRepository struct {
	redis    *RedisRepository
	postgres *PostgresRepository
	retryQ   chan func() // async retry queue for failed Postgres writes
}

func NewDualWriteRepository(redis *RedisRepository, postgres *PostgresRepository) *DualWriteRepository {
	dw := &DualWriteRepository{
		redis:    redis,
		postgres: postgres,
		retryQ:   make(chan func(), 10000),
	}
	go dw.processRetryQueue()
	return dw
}

func (dw *DualWriteRepository) Save(ctx context.Context, payment *domain.Payment) error {
	// Write to Redis first (hot path, must succeed)
	if err := dw.redis.Save(ctx, payment); err != nil {
		return err
	}

	// Async write to Postgres (audit ledger)
	go func() {
		if err := dw.postgres.Save(context.Background(), payment); err != nil {
			log.Error().Err(err).Str("payment_id", payment.ID).Msg("postgres write failed, queuing for retry")
			dw.retryQ <- func() {
				if retryErr := dw.postgres.Save(context.Background(), payment); retryErr != nil {
					log.Error().Err(retryErr).Str("payment_id", payment.ID).Msg("postgres retry also failed, needs reconciliation")
				}
			}
		}
	}()

	return nil
}

func (dw *DualWriteRepository) FindByID(ctx context.Context, id string) (*domain.Payment, error) {
	// Read from Redis (hot path)
	payment, err := dw.redis.FindByID(ctx, id)
	if err == nil {
		return payment, nil
	}

	// Fallback to Postgres if not in Redis
	return dw.postgres.FindByID(ctx, id)
}

func (dw *DualWriteRepository) FindByIdempotencyKey(ctx context.Context, key string) (*domain.Payment, error) {
	payment, err := dw.redis.FindByIdempotencyKey(ctx, key)
	if err == nil {
		return payment, nil
	}
	return dw.postgres.FindByIdempotencyKey(ctx, key)
}

func (dw *DualWriteRepository) UpdateStatus(ctx context.Context, id string, status domain.PaymentStatus, reason string) error {
	if err := dw.redis.UpdateStatus(ctx, id, status, reason); err != nil {
		return err
	}

	go func() {
		if err := dw.postgres.UpdateStatus(context.Background(), id, status, reason); err != nil {
			log.Error().Err(err).Str("payment_id", id).Msg("postgres status update failed, queuing for retry")
			dw.retryQ <- func() {
				if retryErr := dw.postgres.UpdateStatus(context.Background(), id, status, reason); retryErr != nil {
					log.Error().Err(retryErr).Str("payment_id", id).Msg("postgres retry also failed")
				}
			}
		}
	}()

	return nil
}

func (dw *DualWriteRepository) processRetryQueue() {
	for fn := range dw.retryQ {
		fn()
	}
}
