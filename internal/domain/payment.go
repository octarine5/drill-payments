package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// PaymentStatus represents the state of a payment in the state machine.
type PaymentStatus string

const (
	StatusCreated    PaymentStatus = "CREATED"
	StatusProcessing PaymentStatus = "PROCESSING"
	StatusSuccess    PaymentStatus = "SUCCESS"
	StatusFailed     PaymentStatus = "FAILED"
	StatusTimeout    PaymentStatus = "TIMEOUT"
	StatusRefunded   PaymentStatus = "REFUNDED"
)

// PaymentMethod represents how the buyer is paying.
type PaymentMethod string

const (
	MethodCreditCard PaymentMethod = "CREDIT_CARD"
	MethodWallet     PaymentMethod = "WALLET"
	MethodBankTransfer PaymentMethod = "BANK_TRANSFER"
)

// Payment is the core domain entity.
type Payment struct {
	ID              string        `json:"id"`
	IdempotencyKey  string        `json:"idempotency_key"`
	BuyerID         string        `json:"buyer_id"`
	SellerID        string        `json:"seller_id"`
	Amount          int64         `json:"amount"` // cents to avoid float
	Currency        string        `json:"currency"`
	Status          PaymentStatus `json:"status"`
	Method          PaymentMethod `json:"method"`
	CardTokenID     string        `json:"card_token_id,omitempty"` // PCI tokenized
	BankReferenceID string        `json:"bank_reference_id,omitempty"`
	FailureReason   string        `json:"failure_reason,omitempty"`
	CreatedAt       time.Time     `json:"created_at"`
	UpdatedAt       time.Time     `json:"updated_at"`
}

// CheckoutRequest is the inbound API request for creating a payment.
type CheckoutRequest struct {
	IdempotencyKey string        `json:"idempotency_key" binding:"required"`
	BuyerID        string        `json:"buyer_id" binding:"required"`
	SellerID       string        `json:"seller_id" binding:"required"`
	Amount         int64         `json:"amount" binding:"required,gt=0"`
	Currency       string        `json:"currency" binding:"required"`
	Method         PaymentMethod `json:"method" binding:"required"`
	CardTokenID    string        `json:"card_token_id,omitempty"`
	Items          []OrderItem   `json:"items" binding:"required,min=1"`
}

// OrderItem represents a line item in the checkout.
type OrderItem struct {
	SKU      string `json:"sku" binding:"required"`
	Quantity int    `json:"quantity" binding:"required,gt=0"`
	Price    int64  `json:"price" binding:"required,gt=0"`
}

// RefundRequest is the inbound API request for refunding a payment.
type RefundRequest struct {
	Reason string `json:"reason" binding:"required"`
	Amount int64  `json:"amount,omitempty"` // 0 = full refund
}

// PaymentEvent represents a domain event emitted by the payment system.
type PaymentEvent struct {
	EventID   string        `json:"event_id"`
	PaymentID string        `json:"payment_id"`
	Type      string        `json:"type"` // payment.created, payment.success, payment.failed
	Status    PaymentStatus `json:"status"`
	Timestamp time.Time     `json:"timestamp"`
	Payload   interface{}   `json:"payload,omitempty"`
}

// NewPayment creates a new Payment from a checkout request.
func NewPayment(req CheckoutRequest) *Payment {
	return &Payment{
		ID:             uuid.Must(uuid.NewV7()).String(),
		IdempotencyKey: req.IdempotencyKey,
		BuyerID:        req.BuyerID,
		SellerID:       req.SellerID,
		Amount:         req.Amount,
		Currency:       req.Currency,
		Status:         StatusCreated,
		Method:         req.Method,
		CardTokenID:    req.CardTokenID,
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
	}
}

// validTransitions defines the allowed state machine transitions.
var validTransitions = map[PaymentStatus][]PaymentStatus{
	StatusCreated:    {StatusProcessing, StatusFailed},
	StatusProcessing: {StatusSuccess, StatusFailed, StatusTimeout},
	StatusTimeout:    {StatusSuccess, StatusFailed}, // late response or manual review
	StatusSuccess:    {StatusRefunded},
	StatusFailed:     {}, // terminal
	StatusRefunded:   {}, // terminal
}

var (
	ErrInvalidTransition = errors.New("invalid payment status transition")
	ErrPaymentNotFound   = errors.New("payment not found")
	ErrDuplicatePayment  = errors.New("duplicate payment (idempotency key already used)")
	ErrInsufficientFunds = errors.New("insufficient wallet balance")
)

// TransitionTo attempts to move the payment to a new status.
// Returns ErrInvalidTransition if the transition is not allowed.
func (p *Payment) TransitionTo(newStatus PaymentStatus) error {
	allowed, ok := validTransitions[p.Status]
	if !ok {
		return ErrInvalidTransition
	}
	for _, s := range allowed {
		if s == newStatus {
			p.Status = newStatus
			p.UpdatedAt = time.Now().UTC()
			return nil
		}
	}
	return ErrInvalidTransition
}

// IsTerminal returns true if the payment is in a terminal state.
func (p *Payment) IsTerminal() bool {
	return p.Status == StatusFailed || p.Status == StatusRefunded
}
