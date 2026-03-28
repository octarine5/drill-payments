package test

import (
	"testing"

	"github.com/payments-system/payments/internal/domain"
	"github.com/payments-system/payments/pkg/circuitbreaker"
)

// TestEndToEndPaymentFlow simulates the full checkout flow.
// In production, this would use testcontainers for Redis/Postgres/Kafka.
func TestEndToEndPaymentFlow(t *testing.T) {
	t.Skip("requires running Redis, Postgres, and Kafka — use docker-compose")

	// This test would:
	// 1. Create a checkout request
	// 2. Verify inventory is soft-reserved
	// 3. Verify payment transitions through CREATED → PROCESSING → SUCCESS
	// 4. Verify Kafka event is published
	// 5. Verify inventory is hard-confirmed
	// 6. Verify payment record exists in both Redis and Postgres
}

// TestPaymentFailureCompensation verifies the saga compensates on failure.
func TestPaymentFailureCompensation(t *testing.T) {
	t.Skip("requires running infrastructure")

	// This test would:
	// 1. Create a checkout request
	// 2. Mock bank to return failure
	// 3. Verify inventory reservation is cancelled (compensating action)
	// 4. Verify payment status is FAILED
	// 5. Verify Kafka failure event is published
}

// TestIdempotency verifies duplicate requests return cached responses.
func TestIdempotency(t *testing.T) {
	t.Skip("requires running Redis")

	// This test would:
	// 1. Send checkout with idempotency key "abc"
	// 2. Send same checkout with idempotency key "abc"
	// 3. Verify second request returns cached response
	// 4. Verify only one payment was created
}

// TestCircuitBreakerIntegration verifies circuit breaker behavior with bank.
func TestCircuitBreakerIntegration(t *testing.T) {
	// This test doesn't need external infra
	cb := circuitbreaker.New(circuitbreaker.Config{
		MaxFailures:    3,
		SuccessToClose: 2,
		OpenTimeout:    0, // immediate for testing
	})

	// Simulate bank failures
	bankErr := domain.ErrInsufficientFunds
	for i := 0; i < 3; i++ {
		_ = cb.Execute(func() error { return bankErr })
	}

	if cb.State() != circuitbreaker.StateOpen {
		t.Fatalf("expected circuit breaker to be open, got %s", cb.State())
	}
}
