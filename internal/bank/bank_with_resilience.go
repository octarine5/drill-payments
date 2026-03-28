package bank

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/payments-system/payments/pkg/circuitbreaker"
	"github.com/payments-system/payments/pkg/ratelimiter"
	"github.com/rs/zerolog/log"
)

// ResilientClient wraps a bank Client with circuit breaker and rate limiting.
type ResilientClient struct {
	inner   Client
	cb      *circuitbreaker.CircuitBreaker
	limiter *ratelimiter.TokenBucket
	maxRetries int
}

func NewResilientClient(inner Client, cb *circuitbreaker.CircuitBreaker, limiter *ratelimiter.TokenBucket) *ResilientClient {
	return &ResilientClient{
		inner:      inner,
		cb:         cb,
		limiter:    limiter,
		maxRetries: 3,
	}
}

func (rc *ResilientClient) Charge(ctx context.Context, req ChargeRequest) (*ChargeResponse, error) {
	if !rc.limiter.Allow() {
		return nil, ErrRateLimited
	}

	var resp *ChargeResponse
	var lastErr error

	for attempt := 0; attempt <= rc.maxRetries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(math.Pow(2, float64(attempt))) * 100 * time.Millisecond
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			log.Warn().Int("attempt", attempt).Str("payment_id", req.PaymentID).Msg("retrying bank charge")
		}

		err := rc.cb.Execute(func() error {
			var chargeErr error
			resp, chargeErr = rc.inner.Charge(ctx, req)
			return chargeErr
		})

		if err == nil {
			return resp, nil
		}

		// Don't retry on declined payments (not a transient error)
		if err == ErrPaymentDeclined {
			return nil, err
		}

		lastErr = err
	}

	return nil, fmt.Errorf("bank charge failed after %d retries: %w", rc.maxRetries, lastErr)
}

func (rc *ResilientClient) Refund(ctx context.Context, req RefundRequest) error {
	if !rc.limiter.Allow() {
		return ErrRateLimited
	}

	return rc.cb.Execute(func() error {
		return rc.inner.Refund(ctx, req)
	})
}

func (rc *ResilientClient) HealthCheck(ctx context.Context) error {
	return rc.inner.HealthCheck(ctx)
}
