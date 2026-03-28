package fraud

import (
	"context"
	"errors"
	"time"

	"github.com/payments-system/payments/internal/domain"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog/log"
)

var (
	ErrFraudDetected    = errors.New("transaction flagged as potentially fraudulent")
	ErrVelocityExceeded = errors.New("too many transactions in short period")
)

// Rule is a fraud detection rule that returns an error if the transaction is suspicious.
type Rule func(ctx context.Context, req domain.CheckoutRequest) error

// Engine runs fraud detection rules against checkout requests.
type Engine struct {
	rules       []Rule
	redisClient *redis.Client
}

func NewEngine(redisClient *redis.Client) *Engine {
	e := &Engine{redisClient: redisClient}
	e.rules = []Rule{
		e.velocityCheck,
		e.amountThreshold,
		e.duplicateBuyerSeller,
	}
	return e
}

// Check runs all fraud rules. Returns nil if clean, error if suspicious.
func (e *Engine) Check(ctx context.Context, req domain.CheckoutRequest) error {
	for _, rule := range e.rules {
		if err := rule(ctx, req); err != nil {
			log.Warn().
				Err(err).
				Str("buyer_id", req.BuyerID).
				Int64("amount", req.Amount).
				Msg("fraud rule triggered")
			return err
		}
	}
	return nil
}

// velocityCheck: max 10 transactions per buyer per minute.
func (e *Engine) velocityCheck(ctx context.Context, req domain.CheckoutRequest) error {
	key := "fraud:velocity:" + req.BuyerID
	count, err := e.redisClient.Incr(ctx, key).Result()
	if err != nil {
		return nil // fail open
	}
	if count == 1 {
		e.redisClient.Expire(ctx, key, time.Minute)
	}
	if count > 10 {
		return ErrVelocityExceeded
	}
	return nil
}

// amountThreshold: flag transactions over $10,000.
func (e *Engine) amountThreshold(_ context.Context, req domain.CheckoutRequest) error {
	if req.Amount > 1000000 { // $10,000 in cents
		return ErrFraudDetected
	}
	return nil
}

// duplicateBuyerSeller: flag if buyer == seller.
func (e *Engine) duplicateBuyerSeller(_ context.Context, req domain.CheckoutRequest) error {
	if req.BuyerID == req.SellerID {
		return ErrFraudDetected
	}
	return nil
}
