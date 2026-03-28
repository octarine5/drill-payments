package ratelimiter

import (
	"sync"
	"time"
)

// TokenBucket implements a token bucket rate limiter.
type TokenBucket struct {
	rate       float64 // tokens per second
	maxTokens  float64
	tokens     float64
	lastRefill time.Time
	mu         sync.Mutex
}

func New(ratePerSec int, burst int) *TokenBucket {
	return &TokenBucket{
		rate:       float64(ratePerSec),
		maxTokens:  float64(burst),
		tokens:     float64(burst),
		lastRefill: time.Now(),
	}
}

// Allow checks if a request is allowed. Returns true if a token is available.
func (tb *TokenBucket) Allow() bool {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	tb.refill()

	if tb.tokens >= 1 {
		tb.tokens--
		return true
	}
	return false
}

// AllowN checks if n tokens are available.
func (tb *TokenBucket) AllowN(n int) bool {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	tb.refill()

	needed := float64(n)
	if tb.tokens >= needed {
		tb.tokens -= needed
		return true
	}
	return false
}

func (tb *TokenBucket) refill() {
	now := time.Now()
	elapsed := now.Sub(tb.lastRefill).Seconds()
	tb.tokens += elapsed * tb.rate
	if tb.tokens > tb.maxTokens {
		tb.tokens = tb.maxTokens
	}
	tb.lastRefill = now
}

// Tokens returns the current number of available tokens.
func (tb *TokenBucket) Tokens() float64 {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.refill()
	return tb.tokens
}

// PerClientLimiter manages per-client rate limiters (e.g., per IP).
type PerClientLimiter struct {
	limiters map[string]*TokenBucket
	rate     int
	burst    int
	mu       sync.RWMutex
}

func NewPerClient(ratePerSec int, burst int) *PerClientLimiter {
	return &PerClientLimiter{
		limiters: make(map[string]*TokenBucket),
		rate:     ratePerSec,
		burst:    burst,
	}
}

// Allow checks if a request from the given client is allowed.
func (pcl *PerClientLimiter) Allow(clientID string) bool {
	pcl.mu.RLock()
	limiter, exists := pcl.limiters[clientID]
	pcl.mu.RUnlock()

	if !exists {
		pcl.mu.Lock()
		// Double-check after acquiring write lock
		if limiter, exists = pcl.limiters[clientID]; !exists {
			limiter = New(pcl.rate, pcl.burst)
			pcl.limiters[clientID] = limiter
		}
		pcl.mu.Unlock()
	}

	return limiter.Allow()
}
