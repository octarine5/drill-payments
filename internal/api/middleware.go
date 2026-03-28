package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/payments-system/payments/pkg/idempotency"
	"github.com/payments-system/payments/pkg/ratelimiter"
	"github.com/rs/zerolog/log"
)

// IdempotencyMiddleware checks for duplicate requests using the Idempotency-Key header.
// Bug fix (Trace 2.2): stores and replays both status code and body.
func IdempotencyMiddleware(store *idempotency.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.GetHeader("Idempotency-Key")
		if key == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Idempotency-Key header required"})
			c.Abort()
			return
		}

		// Check if we've already processed this key
		cached, exists, err := store.Check(c.Request.Context(), key)
		if err != nil {
			log.Error().Err(err).Str("key", key).Msg("idempotency check failed")
			c.Next() // fail open — process the request
			return
		}

		if exists {
			// Replay cached response (includes correct status code — Trace 2.2 fix)
			c.Data(cached.StatusCode, "application/json", cached.Body)
			c.Abort()
			return
		}

		// Try to lock this key for processing
		locked, err := store.Lock(c.Request.Context(), key)
		if err != nil || !locked {
			c.JSON(http.StatusConflict, gin.H{"error": "request already being processed"})
			c.Abort()
			return
		}

		// Store the key in context for the handler to save the response
		c.Set("idempotency_key", key)
		c.Set("idempotency_store", store)

		c.Next()
	}
}

// RateLimitMiddleware enforces per-IP rate limiting.
func RateLimitMiddleware(limiter *ratelimiter.PerClientLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		clientIP := c.ClientIP()
		if !limiter.Allow(clientIP) {
			c.JSON(http.StatusTooManyRequests, gin.H{
				"error": "rate limit exceeded",
			})
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequestIDMiddleware adds a request ID to the context for tracing.
func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetHeader("X-Request-ID")
		if requestID == "" {
			requestID = c.GetHeader("Idempotency-Key") // fallback
		}
		c.Set("request_id", requestID)
		c.Header("X-Request-ID", requestID)
		c.Next()
	}
}
