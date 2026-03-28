package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/payments-system/payments/internal/domain"
	"github.com/payments-system/payments/internal/service"
	"github.com/rs/zerolog/log"
)

// Handlers holds the HTTP handlers for the payment API.
type Handlers struct {
	saga *service.PaymentSaga
}

func NewHandlers(saga *service.PaymentSaga) *Handlers {
	return &Handlers{saga: saga}
}

// Checkout handles POST /api/v1/checkout
func (h *Handlers) Checkout(c *gin.Context) {
	var req domain.CheckoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	payment, err := h.saga.Execute(c.Request.Context(), req)
	if err != nil {
		log.Error().Err(err).Str("idempotency_key", req.IdempotencyKey).Msg("checkout failed")

		switch err {
		case domain.ErrDuplicatePayment:
			c.JSON(http.StatusConflict, gin.H{"error": "duplicate payment"})
		case domain.ErrInsufficientFunds:
			c.JSON(http.StatusPaymentRequired, gin.H{"error": "insufficient funds"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "payment processing failed"})
		}
		return
	}

	status := http.StatusCreated
	if payment.Status == domain.StatusFailed {
		status = http.StatusPaymentRequired
	}

	c.JSON(status, payment)
}

// GetPayment handles GET /api/v1/payments/:id
func (h *Handlers) GetPayment(c *gin.Context) {
	paymentID := c.Param("id")
	if paymentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payment ID required"})
		return
	}

	payment, err := h.saga.GetPayment(c.Request.Context(), paymentID)
	if err != nil {
		if err == domain.ErrPaymentNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "payment not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get payment"})
		return
	}

	c.JSON(http.StatusOK, payment)
}

// Refund handles POST /api/v1/payments/:id/refund
func (h *Handlers) Refund(c *gin.Context) {
	paymentID := c.Param("id")
	if paymentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payment ID required"})
		return
	}

	var req domain.RefundRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.saga.Refund(c.Request.Context(), paymentID, req); err != nil {
		if err == domain.ErrPaymentNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "payment not found"})
			return
		}
		if err == domain.ErrInvalidTransition {
			c.JSON(http.StatusConflict, gin.H{"error": "payment cannot be refunded in current state"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "refund failed"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "refunded", "payment_id": paymentID})
}
