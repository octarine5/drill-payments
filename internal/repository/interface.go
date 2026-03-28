package repository

import (
	"context"

	"github.com/payments-system/payments/internal/domain"
)

// PaymentRepository defines the storage interface for payments.
type PaymentRepository interface {
	Save(ctx context.Context, payment *domain.Payment) error
	FindByID(ctx context.Context, id string) (*domain.Payment, error)
	FindByIdempotencyKey(ctx context.Context, key string) (*domain.Payment, error)
	UpdateStatus(ctx context.Context, id string, status domain.PaymentStatus, reason string) error
}
