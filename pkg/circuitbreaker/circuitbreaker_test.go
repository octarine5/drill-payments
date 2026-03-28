package circuitbreaker

import (
	"errors"
	"testing"
	"time"
)

var errBankDown = errors.New("bank unavailable")

func TestCircuitBreaker_ClosedToOpen(t *testing.T) {
	cb := New(Config{
		MaxFailures:    3,
		SuccessToClose: 2,
		OpenTimeout:    100 * time.Millisecond,
	})

	if cb.State() != StateClosed {
		t.Fatal("expected initial state to be closed")
	}

	// 3 failures should trip to open
	for i := 0; i < 3; i++ {
		_ = cb.Execute(func() error { return errBankDown })
	}

	if cb.State() != StateOpen {
		t.Fatalf("expected state open after %d failures, got %s", 3, cb.State())
	}

	// Should reject requests when open
	err := cb.Execute(func() error { return nil })
	if !errors.Is(err, ErrCircuitOpen) {
		t.Fatal("expected ErrCircuitOpen when open")
	}
}

func TestCircuitBreaker_OpenToHalfOpen(t *testing.T) {
	cb := New(Config{
		MaxFailures:    2,
		SuccessToClose: 1,
		OpenTimeout:    50 * time.Millisecond,
	})

	// Trip to open
	for i := 0; i < 2; i++ {
		_ = cb.Execute(func() error { return errBankDown })
	}

	// Wait for timeout
	time.Sleep(60 * time.Millisecond)

	// Next request should be allowed (half-open probe)
	err := cb.Execute(func() error { return nil })
	if err != nil {
		t.Fatalf("expected probe request to succeed, got %v", err)
	}

	if cb.State() != StateClosed {
		t.Fatalf("expected closed after successful probe, got %s", cb.State())
	}
}

func TestCircuitBreaker_HalfOpenFailure(t *testing.T) {
	cb := New(Config{
		MaxFailures:    2,
		SuccessToClose: 1,
		OpenTimeout:    50 * time.Millisecond,
	})

	// Trip to open
	for i := 0; i < 2; i++ {
		_ = cb.Execute(func() error { return errBankDown })
	}

	time.Sleep(60 * time.Millisecond)

	// Probe fails → back to open
	_ = cb.Execute(func() error { return errBankDown })

	if cb.State() != StateOpen {
		t.Fatalf("expected open after failed probe, got %s", cb.State())
	}
}

func TestCircuitBreaker_SuccessResetFailureCount(t *testing.T) {
	cb := New(Config{
		MaxFailures:    3,
		SuccessToClose: 1,
		OpenTimeout:    100 * time.Millisecond,
	})

	// 2 failures
	_ = cb.Execute(func() error { return errBankDown })
	_ = cb.Execute(func() error { return errBankDown })

	// 1 success resets count
	_ = cb.Execute(func() error { return nil })

	if cb.FailureCount() != 0 {
		t.Fatalf("expected failure count reset after success, got %d", cb.FailureCount())
	}

	// Should still be closed
	if cb.State() != StateClosed {
		t.Fatalf("expected closed, got %s", cb.State())
	}
}
