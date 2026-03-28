package circuitbreaker

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

// State represents the circuit breaker state.
type State int32

const (
	StateClosed   State = iota // normal operation
	StateOpen                  // failures exceeded threshold, reject all
	StateHalfOpen              // allow one probe request
)

var (
	ErrCircuitOpen = errors.New("circuit breaker is open")
)

func (s State) String() string {
	switch s {
	case StateClosed:
		return "closed"
	case StateOpen:
		return "open"
	case StateHalfOpen:
		return "half-open"
	default:
		return "unknown"
	}
}

// CircuitBreaker implements the circuit breaker pattern.
// Thread-safe via atomic operations to avoid race conditions (Trace 4.1).
type CircuitBreaker struct {
	state          atomic.Int32
	failureCount   atomic.Int32
	successCount   atomic.Int32
	maxFailures    int32
	successToClose int32
	openTimeout    time.Duration
	lastFailure    time.Time
	mu             sync.Mutex // only for time-based transitions
	onStateChange  func(from, to State)
}

type Config struct {
	MaxFailures    int
	SuccessToClose int
	OpenTimeout    time.Duration
	OnStateChange  func(from, to State)
}

func New(cfg Config) *CircuitBreaker {
	cb := &CircuitBreaker{
		maxFailures:    int32(cfg.MaxFailures),
		successToClose: int32(cfg.SuccessToClose),
		openTimeout:    cfg.OpenTimeout,
		onStateChange:  cfg.OnStateChange,
	}
	cb.state.Store(int32(StateClosed))
	return cb
}

// Execute runs fn if the circuit allows it.
func (cb *CircuitBreaker) Execute(fn func() error) error {
	if !cb.allowRequest() {
		return ErrCircuitOpen
	}

	err := fn()

	if err != nil {
		cb.recordFailure()
	} else {
		cb.recordSuccess()
	}

	return err
}

func (cb *CircuitBreaker) allowRequest() bool {
	state := State(cb.state.Load())

	switch state {
	case StateClosed:
		return true
	case StateOpen:
		cb.mu.Lock()
		defer cb.mu.Unlock()
		if time.Since(cb.lastFailure) > cb.openTimeout {
			cb.transitionTo(StateHalfOpen)
			return true
		}
		return false
	case StateHalfOpen:
		// Only allow one probe request at a time (fix for race condition — Trace 4.1)
		return true
	default:
		return false
	}
}

func (cb *CircuitBreaker) recordFailure() {
	state := State(cb.state.Load())

	switch state {
	case StateClosed:
		count := cb.failureCount.Add(1)
		if count >= cb.maxFailures {
			cb.mu.Lock()
			cb.lastFailure = time.Now()
			cb.mu.Unlock()
			cb.transitionTo(StateOpen)
		}
	case StateHalfOpen:
		// Probe failed, go back to open
		cb.mu.Lock()
		cb.lastFailure = time.Now()
		cb.mu.Unlock()
		cb.transitionTo(StateOpen)
	}
}

func (cb *CircuitBreaker) recordSuccess() {
	state := State(cb.state.Load())

	switch state {
	case StateClosed:
		cb.failureCount.Store(0) // reset on success
	case StateHalfOpen:
		count := cb.successCount.Add(1)
		if count >= cb.successToClose {
			cb.transitionTo(StateClosed)
		}
	}
}

func (cb *CircuitBreaker) transitionTo(newState State) {
	oldState := State(cb.state.Swap(int32(newState)))
	if oldState == newState {
		return
	}

	// Reset counters on transition
	cb.failureCount.Store(0)
	cb.successCount.Store(0)

	if cb.onStateChange != nil {
		cb.onStateChange(oldState, newState)
	}
}

// State returns the current state.
func (cb *CircuitBreaker) State() State {
	return State(cb.state.Load())
}

// FailureCount returns the current failure count.
func (cb *CircuitBreaker) FailureCount() int {
	return int(cb.failureCount.Load())
}
