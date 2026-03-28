-- Migration: Create payments table
-- Payment records stored in PostgreSQL as the audit ledger (ACID compliance)

CREATE TABLE IF NOT EXISTS payments (
    id                VARCHAR(36) PRIMARY KEY,
    idempotency_key   VARCHAR(64) NOT NULL UNIQUE,
    buyer_id          VARCHAR(64) NOT NULL,
    seller_id         VARCHAR(64) NOT NULL,
    amount            BIGINT NOT NULL CHECK (amount > 0),  -- cents
    currency          VARCHAR(3) NOT NULL DEFAULT 'USD',
    status            VARCHAR(20) NOT NULL DEFAULT 'CREATED',
    method            VARCHAR(20) NOT NULL,
    card_token_id     VARCHAR(128),  -- PCI tokenized, never raw card numbers
    bank_reference_id VARCHAR(128),
    failure_reason    TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Indexes for common query patterns
CREATE INDEX idx_payments_buyer_id ON payments(buyer_id);
CREATE INDEX idx_payments_seller_id ON payments(seller_id);
CREATE INDEX idx_payments_status ON payments(status);
CREATE INDEX idx_payments_created_at ON payments(created_at);
CREATE INDEX idx_payments_idempotency ON payments(idempotency_key);

-- Partition by created_at for time-range queries (reconciliation)
-- In production, use declarative partitioning by month:
-- CREATE TABLE payments (...) PARTITION BY RANGE (created_at);
