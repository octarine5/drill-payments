package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/payments-system/payments/internal/bank"
	"github.com/payments-system/payments/internal/domain"
	"github.com/payments-system/payments/internal/inventory"
	"github.com/payments-system/payments/internal/queue"
	"github.com/payments-system/payments/internal/repository"
	"github.com/payments-system/payments/internal/wallet"
	"github.com/rs/zerolog/log"
)

// PaymentSaga orchestrates the checkout flow:
//   Reserve Inventory → Process Payment → Confirm/Compensate
// Uses orchestration-based saga (not choreography) for better observability (Decision #3).
type PaymentSaga struct {
	repo         repository.PaymentRepository
	bankClient   bank.Client
	walletSvc    *wallet.Service
	inventorySvc *inventory.Service
	producer     *queue.Producer
}

func NewPaymentSaga(
	repo repository.PaymentRepository,
	bankClient bank.Client,
	walletSvc *wallet.Service,
	inventorySvc *inventory.Service,
	producer *queue.Producer,
) *PaymentSaga {
	return &PaymentSaga{
		repo:         repo,
		bankClient:   bankClient,
		walletSvc:    walletSvc,
		inventorySvc: inventorySvc,
		producer:     producer,
	}
}

// Execute runs the full checkout saga.
func (s *PaymentSaga) Execute(ctx context.Context, req domain.CheckoutRequest) (*domain.Payment, error) {
	// Step 1: Create payment record
	payment := domain.NewPayment(req)
	if err := s.repo.Save(ctx, payment); err != nil {
		return nil, err
	}

	log.Info().Str("payment_id", payment.ID).Msg("saga: payment created")

	// Step 2: Reserve inventory (soft reserve)
	if err := s.inventorySvc.SoftReserve(ctx, payment.ID, req.Items); err != nil {
		payment.TransitionTo(domain.StatusFailed)
		payment.FailureReason = "inventory reservation failed: " + err.Error()
		s.repo.UpdateStatus(ctx, payment.ID, domain.StatusFailed, payment.FailureReason)
		return payment, err
	}

	log.Info().Str("payment_id", payment.ID).Msg("saga: inventory reserved")

	// Step 3: Transition to processing
	if err := payment.TransitionTo(domain.StatusProcessing); err != nil {
		s.compensateInventory(ctx, payment.ID)
		return payment, err
	}
	s.repo.UpdateStatus(ctx, payment.ID, domain.StatusProcessing, "")

	// Step 4: Process payment (wallet first, then bank)
	var payErr error
	if req.Method == domain.MethodWallet {
		payErr = s.processWalletPayment(ctx, payment)
	} else {
		payErr = s.processBankPayment(ctx, payment, req)
	}

	if payErr != nil {
		// Compensating action: cancel inventory reservation
		s.compensateInventory(ctx, payment.ID)
		payment.TransitionTo(domain.StatusFailed)
		payment.FailureReason = payErr.Error()
		s.repo.UpdateStatus(ctx, payment.ID, domain.StatusFailed, payment.FailureReason)
		s.publishEvent(ctx, payment, "payment.failed")
		return payment, payErr
	}

	// Step 5: Payment succeeded
	payment.TransitionTo(domain.StatusSuccess)
	s.repo.UpdateStatus(ctx, payment.ID, domain.StatusSuccess, "")
	s.publishEvent(ctx, payment, "payment.success")

	log.Info().Str("payment_id", payment.ID).Msg("saga: payment completed successfully")
	return payment, nil
}

func (s *PaymentSaga) processWalletPayment(ctx context.Context, payment *domain.Payment) error {
	usedWallet, err := s.walletSvc.Pay(ctx, payment.BuyerID, payment.Amount)
	if err != nil {
		return err
	}
	if !usedWallet {
		return domain.ErrInsufficientFunds
	}
	return nil
}

func (s *PaymentSaga) processBankPayment(ctx context.Context, payment *domain.Payment, req domain.CheckoutRequest) error {
	// Try wallet first for partial/full payment
	if s.walletSvc != nil {
		usedWallet, err := s.walletSvc.Pay(ctx, payment.BuyerID, payment.Amount)
		if err == nil && usedWallet {
			return nil // fully paid by wallet
		}
	}

	// Fall back to bank
	chargeReq := bank.ChargeRequest{
		PaymentID:   payment.ID,
		CardTokenID: req.CardTokenID,
		Amount:      payment.Amount,
		Currency:    payment.Currency,
		SellerID:    payment.SellerID,
	}

	resp, err := s.bankClient.Charge(ctx, chargeReq)
	if err != nil {
		return err
	}

	payment.BankReferenceID = resp.BankReferenceID
	return nil
}

func (s *PaymentSaga) compensateInventory(ctx context.Context, paymentID string) {
	if err := s.inventorySvc.CancelReservation(ctx, paymentID); err != nil {
		log.Error().Err(err).Str("payment_id", paymentID).Msg("saga: failed to cancel inventory reservation")
	}
}

func (s *PaymentSaga) publishEvent(ctx context.Context, payment *domain.Payment, eventType string) {
	event := domain.PaymentEvent{
		EventID:   uuid.Must(uuid.NewV7()).String(),
		PaymentID: payment.ID,
		Type:      eventType,
		Status:    payment.Status,
		Timestamp: time.Now().UTC(),
	}
	if err := s.producer.PublishPaymentEvent(ctx, event); err != nil {
		log.Error().Err(err).Str("payment_id", payment.ID).Msg("saga: failed to publish event")
	}
}

// Refund processes a refund for a completed payment.
func (s *PaymentSaga) Refund(ctx context.Context, paymentID string, req domain.RefundRequest) error {
	payment, err := s.repo.FindByID(ctx, paymentID)
	if err != nil {
		return err
	}

	if err := payment.TransitionTo(domain.StatusRefunded); err != nil {
		return err
	}

	amount := req.Amount
	if amount == 0 {
		amount = payment.Amount // full refund
	}

	// Refund via bank if bank payment
	if payment.BankReferenceID != "" {
		refundReq := bank.RefundRequest{
			BankReferenceID: payment.BankReferenceID,
			Amount:          amount,
			Currency:        payment.Currency,
		}
		if err := s.bankClient.Refund(ctx, refundReq); err != nil {
			return err
		}
	} else {
		// Refund to wallet
		if err := s.walletSvc.Credit(ctx, payment.BuyerID, amount); err != nil {
			return err
		}
	}

	s.repo.UpdateStatus(ctx, paymentID, domain.StatusRefunded, req.Reason)
	s.publishEvent(ctx, payment, "payment.refunded")
	return nil
}
