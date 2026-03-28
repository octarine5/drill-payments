package service

import (
	"context"

	"github.com/payments-system/payments/internal/domain"
)

// GetPayment retrieves a payment by ID.
func (s *PaymentSaga) GetPayment(ctx context.Context, paymentID string) (*domain.Payment, error) {
	return s.repo.FindByID(ctx, paymentID)
}
