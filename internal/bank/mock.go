package bank

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// MockClient simulates a bank API for testing.
type MockClient struct {
	ShouldFail    bool
	ShouldDecline bool
	Latency       time.Duration
}

func NewMockClient() *MockClient {
	return &MockClient{
		Latency: 50 * time.Millisecond,
	}
}

func (m *MockClient) Charge(ctx context.Context, req ChargeRequest) (*ChargeResponse, error) {
	select {
	case <-time.After(m.Latency):
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	if m.ShouldFail {
		return nil, ErrBankUnavailable
	}

	if m.ShouldDecline {
		return &ChargeResponse{
			Status:        "declined",
			DeclineReason: "insufficient funds",
			ProcessedAt:   time.Now().UTC(),
		}, ErrPaymentDeclined
	}

	return &ChargeResponse{
		BankReferenceID: "bank_" + uuid.Must(uuid.NewV7()).String(),
		Status:          "approved",
		ProcessedAt:     time.Now().UTC(),
	}, nil
}

func (m *MockClient) Refund(ctx context.Context, req RefundRequest) error {
	if m.ShouldFail {
		return ErrBankUnavailable
	}
	return nil
}

func (m *MockClient) HealthCheck(ctx context.Context) error {
	if m.ShouldFail {
		return ErrBankUnavailable
	}
	return nil
}
