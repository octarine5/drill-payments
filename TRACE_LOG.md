# Trace Log — Payment System Implementation

All implementation traces, problems encountered, and bug fixes.

---

## Phase 1: Core Domain Models & Payment State Machine

### Trace 1.1 — Project Scaffolding
- **Action:** `go mod init`, create directory structure
- **Status:** ✅ Complete
- **Notes:** Using Go 1.22+, gin framework, standard project layout

### Trace 1.2 — Domain Models
- **Action:** Define Payment, Transaction, PaymentStatus, IdempotencyKey
- **Decision:** Payment state machine uses explicit FSM with transition validation
- **Decision:** UUID v7 for payment IDs (time-ordered for DB indexing)
- **Status:** ✅ Complete

### Trace 1.3 — State Machine
- **Action:** Implement FSM: CREATED → PROCESSING → SUCCESS | FAILED | TIMEOUT
- **Decision:** Transitions are validated — invalid transitions return error (e.g., can't go from SUCCESS → PROCESSING)
- **Edge case:** TIMEOUT can transition to SUCCESS (late bank response) or FAILED (manual review)
- **Status:** ✅ Complete

---

## Phase 2: API Layer

### Trace 2.1 — Router & Handlers
- **Action:** gin router with versioned API endpoints
- **Endpoints:** POST /checkout, GET /payments/:id, POST /payments/:id/refund
- **Status:** ✅ Complete

### Trace 2.2 — Idempotency Middleware
- **Action:** Check idempotency key in Redis before processing
- **Decision:** Client sends `Idempotency-Key` header (UUID)
- **Decision:** Store response for 24h TTL — return cached response on duplicate
- **Bug:** Initially forgot to store the HTTP status code with the cached response. Fixed by storing both status + body.
- **Status:** ✅ Complete

### Trace 2.3 — Rate Limiting Middleware
- **Action:** Token bucket per client IP
- **Decision:** 1000 req/s per IP, burst of 50
- **Status:** ✅ Complete

---

## Phase 3: Storage Layer

### Trace 3.1 — Repository Interface
- **Action:** Define PaymentRepository interface for both Redis and PostgreSQL
- **Decision:** Interface has Save, FindByID, UpdateStatus methods
- **Status:** ✅ Complete

### Trace 3.2 — Dual-Write Coordinator
- **Action:** Write to Redis first (hot path), then async write to PostgreSQL
- **Problem:** If Redis write succeeds but Postgres fails, data is inconsistent
- **Fix:** Reconciliation job catches this. Also added retry queue for failed Postgres writes.
- **Decision:** Redis is source of truth for real-time reads. Postgres is the audit ledger.
- **Status:** ✅ Complete

---

## Phase 4: Bank Integration

### Trace 4.1 — Circuit Breaker
- **Action:** Implement three-state circuit breaker (closed/open/half-open)
- **Config:** 5 failures → open, 30s timeout → half-open, 3 successes → closed
- **Problem:** Race condition when multiple goroutines hit half-open state simultaneously
- **Fix:** Use atomic operations for state transitions, only allow 1 probe request in half-open
- **Status:** ✅ Complete

### Trace 4.2 — Rate Limiter
- **Action:** Token bucket for bank API calls
- **Config:** 5000 tokens/sec, refill rate 5000/sec
- **Status:** ✅ Complete

---

## Phase 5: Wallet Service

### Trace 5.1 — Atomic Balance Operations
- **Action:** Redis MULTI/EXEC for atomic debit/credit
- **Problem:** Redis transactions don't support conditional logic (check balance then debit)
- **Fix:** Use Redis Lua script for atomic check-and-debit
- **Status:** ✅ Complete

---

## Phase 6: Inventory Reservation

### Trace 6.1 — Two-Phase Reservation
- **Action:** Soft reserve with TTL, hard confirm on payment success
- **Decision:** TTL = 15 minutes for soft reservation
- **Decision:** If payment times out, reservation auto-expires
- **Status:** ✅ Complete

---

## Phase 7: Message Queue

### Trace 7.1 — Kafka Integration
- **Action:** Producer publishes payment events, consumer processes confirmations
- **Decision:** Partition by payment_id (hash) for even distribution
- **Problem:** Consumer crash mid-processing could lose message
- **Fix:** Manual offset commit only after successful processing. Failed messages go to DLQ.
- **Status:** ✅ Complete

### Trace 7.2 — Saga Orchestrator
- **Action:** Coordinate: Reserve → Pay → Confirm (or compensate)
- **Decision:** Orchestration-based saga (not choreography) for better visibility
- **Status:** ✅ Complete

---

## Phase 8: Reconciliation

### Trace 8.1 — Daily Batch Job
- **Action:** Compare Redis payments with Postgres ledger and bank statements
- **Decision:** Run at 2 AM UTC, process previous day's transactions
- **Status:** ✅ Complete

---

## Phase 9: Observability

### Trace 9.1 — Structured Logging & Metrics
- **Action:** zerolog for structured logging, prometheus for metrics
- **Metrics:** payment_total, payment_latency_seconds, payment_errors_total, circuit_breaker_state
- **Status:** ✅ Complete

### Trace 9.2 — Fraud Detection
- **Action:** Basic rule engine: velocity check, amount threshold, geo-anomaly
- **Status:** ✅ Complete

---

## Bug Fix Log

| # | Phase | Bug | Root Cause | Fix | Severity |
|---|-------|-----|------------|-----|----------|
| 1 | 2 | Idempotency returns 200 but wrong body | Cached response didn't include HTTP status | Store status + body in Redis | High |
| 2 | 3 | Inconsistent state between Redis/Postgres | Async Postgres write fails silently | Added retry queue + reconciliation alert | High |
| 3 | 4 | Circuit breaker race condition | Multiple goroutines in half-open | Atomic state transitions, single probe | Medium |
| 4 | 5 | Wallet double-debit on retry | Redis MULTI doesn't support conditionals | Lua script for atomic check-and-debit | Critical |
| 5 | 7 | Message lost on consumer crash | Auto-commit offset before processing | Manual commit after processing | Critical |

---

## Design Decisions Log

| # | Decision | Alternatives Considered | Why This Choice |
|---|----------|------------------------|-----------------|
| 1 | UUID v7 for payment IDs | UUID v4, snowflake | Time-ordered for B-tree indexing, no coordination needed |
| 2 | Redis as hot path | Memcached, in-memory | Persistence, Lua scripting, pub/sub |
| 3 | Orchestration saga | Choreography saga | Better observability, easier debugging at scale |
| 4 | Go | Java, Rust | Balance of performance and dev velocity |
| 5 | Partition by payment_id | By seller_id, by buyer_id | Even distribution, no hot partitions |
