# Payment System — Implementation Plan

## Tech Stack
- **Language:** Go (high concurrency, low latency, standard for payment systems)
- **HTTP:** gin framework
- **KV Store:** Redis (hot path, idempotency, wallet balances)
- **SQL:** PostgreSQL (payment ledger, audit trail)
- **Queue:** Kafka (partitioned by transaction ID)
- **NoSQL:** DynamoDB/Cassandra interface (inventory — high cardinality)

## Phases

### Phase 1: Core Domain Models & Payment State Machine
- [ ] Project scaffolding (go mod, directory structure)
- [ ] Payment domain models (Payment, Transaction, PaymentStatus)
- [ ] Payment state machine (CREATED → PROCESSING → SUCCESS/FAILED/TIMEOUT)
- [ ] Idempotency key model
- [ ] Unit tests for state machine

### Phase 2: Checkout & Payment Service (API Layer)
- [ ] API Gateway / Router setup (gin)
- [ ] POST /api/v1/checkout — create payment
- [ ] GET /api/v1/payments/:id — get payment status
- [ ] POST /api/v1/payments/:id/refund — refund payment
- [ ] Idempotency middleware
- [ ] Rate limiting middleware
- [ ] Request validation
- [ ] Unit tests for handlers

### Phase 3: Storage Layer (KV + SQL Dual Write)
- [ ] Redis client wrapper (connection pool, health check)
- [ ] PostgreSQL client + migrations
- [ ] Payment repository interface
- [ ] Redis repository (hot path reads/writes)
- [ ] PostgreSQL repository (ledger writes)
- [ ] Dual-write coordinator (write KV first, then SQL async)
- [ ] Unit tests with mocks

### Phase 4: Bank Integration & Circuit Breaker
- [ ] Bank API client interface
- [ ] Mock bank implementation (for testing)
- [ ] Circuit breaker implementation (closed/open/half-open)
- [ ] Token bucket rate limiter for bank calls
- [ ] Retry logic with exponential backoff
- [ ] Credit card tokenization (PCI vault interface)
- [ ] Unit tests

### Phase 5: Wallet Service
- [ ] Wallet balance model
- [ ] Wallet top-up / debit operations (atomic via Redis MULTI)
- [ ] Wallet payment flow (bypass bank when sufficient balance)
- [ ] Fallback: wallet → bank when balance insufficient
- [ ] Unit tests

### Phase 6: Inventory Reservation (Two-Phase)
- [ ] Inventory service interface
- [ ] Soft reserve (Phase 1: hold stock)
- [ ] Hard confirm (Phase 2: after payment success)
- [ ] Cancel reservation (compensating action on payment failure)
- [ ] Reservation TTL (auto-expire if no confirmation)
- [ ] Unit tests

### Phase 7: Message Queue & Event-Driven Flow
- [ ] Kafka producer (payment events)
- [ ] Kafka consumer (payment success → inventory confirm)
- [ ] Consumer idempotency (deduplicate by transaction ID)
- [ ] Dead letter queue for failed messages
- [ ] Saga orchestrator (coordinate checkout → reserve → pay → confirm)
- [ ] Unit tests

### Phase 8: Reconciliation (Batch Processing)
- [ ] Daily reconciliation job
- [ ] Compare KV ↔ SQL ↔ Bank statement
- [ ] Discrepancy report generation
- [ ] Auto-fix for known discrepancy patterns
- [ ] Unit tests

### Phase 9: Observability & Fraud
- [ ] Structured logging (payment_id in every log line)
- [ ] Metrics (payment success rate, latency histograms)
- [ ] Distributed tracing (OpenTelemetry)
- [ ] Basic fraud rules (velocity check, amount threshold)
- [ ] Health check endpoints
- [ ] Unit tests

### Phase 10: Integration Tests & Load Tests
- [ ] End-to-end payment flow test
- [ ] Failure injection tests (bank down, queue down)
- [ ] Load test harness (target: 10K TPS on single node)
- [ ] Documentation

## Directory Structure
```
payments/
├── cmd/
│   └── server/          # main.go entry point
├── internal/
│   ├── domain/          # core models, state machine
│   ├── api/             # HTTP handlers, middleware
│   ├── service/         # business logic orchestration
│   ├── repository/      # storage layer (redis, postgres)
│   ├── bank/            # bank API client, circuit breaker
│   ├── wallet/          # wallet service
│   ├── inventory/       # inventory reservation
│   ├── queue/           # kafka producer/consumer
│   ├── reconciliation/  # batch reconciliation
│   ├── fraud/           # fraud detection
│   └── observability/   # logging, metrics, tracing
├── pkg/
│   ├── idempotency/     # idempotency key management
│   ├── circuitbreaker/  # circuit breaker pattern
│   └── ratelimiter/     # token bucket rate limiter
├── migrations/          # SQL migrations
├── config/              # configuration
├── test/                # integration tests
├── DESIGN_EVALUATION.md
├── IMPLEMENTATION_PLAN.md
├── TRACE_LOG.md         # all traces, problems, bug fixes
├── go.mod
└── go.sum
```
