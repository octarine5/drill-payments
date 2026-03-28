package api

import (
	"github.com/gin-gonic/gin"
	"github.com/payments-system/payments/pkg/idempotency"
	"github.com/payments-system/payments/pkg/ratelimiter"
)

// NewRouter creates the gin router with all routes and middleware.
func NewRouter(handlers *Handlers, idemStore *idempotency.Store, rateLimiter *ratelimiter.PerClientLimiter) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(RequestIDMiddleware())

	// Health check (no auth, no rate limit)
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	// API v1
	v1 := r.Group("/api/v1")
	v1.Use(RateLimitMiddleware(rateLimiter))
	{
		// Checkout requires idempotency
		v1.POST("/checkout", IdempotencyMiddleware(idemStore), handlers.Checkout)

		// Payment queries
		v1.GET("/payments/:id", handlers.GetPayment)

		// Refund requires idempotency
		v1.POST("/payments/:id/refund", IdempotencyMiddleware(idemStore), handlers.Refund)
	}

	return r
}
