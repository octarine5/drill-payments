package bank

import (
	"context"
	"errors"
	"time"
)

var (
	ErrBankUnavailable = errors.New("bank service unavailable")
	ErrPaymentDeclined = errors.New("payment declined by bank")
	ErrRateLimited     = errors.New("bank rate limit exceeded")
)

// ChargeRequest represents a payment charge request to the bank.
type ChargeRequest struct {
	PaymentID   string `json:"payment_id"`
	CardTokenID string `json:"card_token_id"`
	Amount      int64  `json:"amount"`
	Currency    string `json:"currency"`
	SellerID    string `json:"seller_id"`
}

// ChargeResponse represents the bank's response to a charge request.
type ChargeResponse struct {
	BankReferenceID string    `json:"bank_reference_id"`
	Status          string    `json:"status"` // "approved", "declined"
	DeclineReason   string    `json:"decline_reason,omitempty"`
	ProcessedAt     time.Time `json:"processed_at"`
}

// RefundRequest represents a refund request to the bank.
type RefundRequest struct {
	BankReferenceID string `json:"bank_reference_id"`
	Amount          int64  `json:"amount"`
	Currency        string `json:"currency"`
}

// Client defines the bank API interface.
type Client interface {
	Charge(ctx context.Context, req ChargeRequest) (*ChargeResponse, error)
	Refund(ctx context.Context, req RefundRequest) error
	HealthCheck(ctx context.Context) error
}
