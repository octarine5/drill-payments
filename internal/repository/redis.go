package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/payments-system/payments/internal/domain"
	"github.com/redis/go-redis/v9"
)

const (
	paymentKeyPrefix      = "payment:"
	idempotencyKeyPrefix  = "idem:"
	paymentTTL            = 7 * 24 * time.Hour // 7 days in hot cache
)

// RedisRepository implements PaymentRepository for the hot path.
type RedisRepository struct {
	client *redis.Client
}

func NewRedisRepository(client *redis.Client) *RedisRepository {
	return &RedisRepository{client: client}
}

func (r *RedisRepository) Save(ctx context.Context, payment *domain.Payment) error {
	data, err := json.Marshal(payment)
	if err != nil {
		return err
	}

	pipe := r.client.Pipeline()
	pipe.Set(ctx, paymentKeyPrefix+payment.ID, data, paymentTTL)
	pipe.Set(ctx, idempotencyKeyPrefix+payment.IdempotencyKey, payment.ID, paymentTTL)
	_, err = pipe.Exec(ctx)
	return err
}

func (r *RedisRepository) FindByID(ctx context.Context, id string) (*domain.Payment, error) {
	data, err := r.client.Get(ctx, paymentKeyPrefix+id).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, domain.ErrPaymentNotFound
	}
	if err != nil {
		return nil, err
	}

	var payment domain.Payment
	if err := json.Unmarshal(data, &payment); err != nil {
		return nil, err
	}
	return &payment, nil
}

func (r *RedisRepository) FindByIdempotencyKey(ctx context.Context, key string) (*domain.Payment, error) {
	id, err := r.client.Get(ctx, idempotencyKeyPrefix+key).Result()
	if errors.Is(err, redis.Nil) {
		return nil, domain.ErrPaymentNotFound
	}
	if err != nil {
		return nil, err
	}
	return r.FindByID(ctx, id)
}

func (r *RedisRepository) UpdateStatus(ctx context.Context, id string, status domain.PaymentStatus, reason string) error {
	payment, err := r.FindByID(ctx, id)
	if err != nil {
		return err
	}

	if err := payment.TransitionTo(status); err != nil {
		return err
	}
	payment.FailureReason = reason

	data, err := json.Marshal(payment)
	if err != nil {
		return err
	}
	return r.client.Set(ctx, paymentKeyPrefix+id, data, paymentTTL).Err()
}
