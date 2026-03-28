package domain

import (
	"testing"
)

func TestPaymentStateMachine_ValidTransitions(t *testing.T) {
	tests := []struct {
		name     string
		from     PaymentStatus
		to       PaymentStatus
		wantErr  bool
	}{
		{"created to processing", StatusCreated, StatusProcessing, false},
		{"created to failed", StatusCreated, StatusFailed, false},
		{"processing to success", StatusProcessing, StatusSuccess, false},
		{"processing to failed", StatusProcessing, StatusFailed, false},
		{"processing to timeout", StatusProcessing, StatusTimeout, false},
		{"timeout to success", StatusTimeout, StatusSuccess, false},
		{"timeout to failed", StatusTimeout, StatusFailed, false},
		{"success to refunded", StatusSuccess, StatusRefunded, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Payment{Status: tt.from}
			err := p.TransitionTo(tt.to)
			if (err != nil) != tt.wantErr {
				t.Errorf("TransitionTo(%s → %s) error = %v, wantErr %v", tt.from, tt.to, err, tt.wantErr)
			}
			if err == nil && p.Status != tt.to {
				t.Errorf("expected status %s, got %s", tt.to, p.Status)
			}
		})
	}
}

func TestPaymentStateMachine_InvalidTransitions(t *testing.T) {
	tests := []struct {
		name string
		from PaymentStatus
		to   PaymentStatus
	}{
		{"created to success (skip processing)", StatusCreated, StatusSuccess},
		{"created to refunded", StatusCreated, StatusRefunded},
		{"processing to created (backwards)", StatusProcessing, StatusCreated},
		{"success to processing (backwards)", StatusSuccess, StatusProcessing},
		{"failed to success", StatusFailed, StatusSuccess},
		{"failed to processing", StatusFailed, StatusProcessing},
		{"refunded to success", StatusRefunded, StatusSuccess},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Payment{Status: tt.from}
			err := p.TransitionTo(tt.to)
			if err != ErrInvalidTransition {
				t.Errorf("TransitionTo(%s → %s) expected ErrInvalidTransition, got %v", tt.from, tt.to, err)
			}
		})
	}
}

func TestNewPayment(t *testing.T) {
	req := CheckoutRequest{
		IdempotencyKey: "test-key-123",
		BuyerID:        "buyer-1",
		SellerID:       "seller-1",
		Amount:         5000,
		Currency:       "USD",
		Method:         MethodCreditCard,
		CardTokenID:    "tok_abc123",
		Items: []OrderItem{
			{SKU: "ITEM-001", Quantity: 2, Price: 2500},
		},
	}

	p := NewPayment(req)

	if p.ID == "" {
		t.Error("expected non-empty payment ID")
	}
	if p.Status != StatusCreated {
		t.Errorf("expected status CREATED, got %s", p.Status)
	}
	if p.Amount != 5000 {
		t.Errorf("expected amount 5000, got %d", p.Amount)
	}
	if p.IdempotencyKey != "test-key-123" {
		t.Errorf("expected idempotency key test-key-123, got %s", p.IdempotencyKey)
	}
}

func TestPaymentIsTerminal(t *testing.T) {
	tests := []struct {
		status   PaymentStatus
		terminal bool
	}{
		{StatusCreated, false},
		{StatusProcessing, false},
		{StatusSuccess, false},
		{StatusTimeout, false},
		{StatusFailed, true},
		{StatusRefunded, true},
	}

	for _, tt := range tests {
		p := &Payment{Status: tt.status}
		if p.IsTerminal() != tt.terminal {
			t.Errorf("IsTerminal() for %s = %v, want %v", tt.status, p.IsTerminal(), tt.terminal)
		}
	}
}
