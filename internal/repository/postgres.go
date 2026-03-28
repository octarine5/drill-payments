package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/payments-system/payments/internal/domain"
)

// PostgresRepository implements PaymentRepository for the audit ledger.
type PostgresRepository struct {
	db *sql.DB
}

func NewPostgresRepository(db *sql.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) Save(ctx context.Context, payment *domain.Payment) error {
	query := `
		INSERT INTO payments (
			id, idempotency_key, buyer_id, seller_id, amount, currency,
			status, method, card_token_id, bank_reference_id, failure_reason,
			created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		ON CONFLICT (idempotency_key) DO NOTHING`

	_, err := r.db.ExecContext(ctx, query,
		payment.ID, payment.IdempotencyKey, payment.BuyerID, payment.SellerID,
		payment.Amount, payment.Currency, payment.Status, payment.Method,
		payment.CardTokenID, payment.BankReferenceID, payment.FailureReason,
		payment.CreatedAt, payment.UpdatedAt,
	)
	return err
}

func (r *PostgresRepository) FindByID(ctx context.Context, id string) (*domain.Payment, error) {
	query := `
		SELECT id, idempotency_key, buyer_id, seller_id, amount, currency,
			   status, method, card_token_id, bank_reference_id, failure_reason,
			   created_at, updated_at
		FROM payments WHERE id = $1`

	return r.scanPayment(r.db.QueryRowContext(ctx, query, id))
}

func (r *PostgresRepository) FindByIdempotencyKey(ctx context.Context, key string) (*domain.Payment, error) {
	query := `
		SELECT id, idempotency_key, buyer_id, seller_id, amount, currency,
			   status, method, card_token_id, bank_reference_id, failure_reason,
			   created_at, updated_at
		FROM payments WHERE idempotency_key = $1`

	return r.scanPayment(r.db.QueryRowContext(ctx, query, key))
}

func (r *PostgresRepository) UpdateStatus(ctx context.Context, id string, status domain.PaymentStatus, reason string) error {
	query := `UPDATE payments SET status = $1, failure_reason = $2, updated_at = $3 WHERE id = $4`
	result, err := r.db.ExecContext(ctx, query, status, reason, time.Now().UTC(), id)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return domain.ErrPaymentNotFound
	}
	return nil
}

func (r *PostgresRepository) scanPayment(row *sql.Row) (*domain.Payment, error) {
	var p domain.Payment
	err := row.Scan(
		&p.ID, &p.IdempotencyKey, &p.BuyerID, &p.SellerID,
		&p.Amount, &p.Currency, &p.Status, &p.Method,
		&p.CardTokenID, &p.BankReferenceID, &p.FailureReason,
		&p.CreatedAt, &p.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, domain.ErrPaymentNotFound
	}
	return &p, err
}
