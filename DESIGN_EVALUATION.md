# Payment System Design — Senior Staff Interview Evaluation

## 1. Whiteboard Design Summary

### Scale Requirements
- **128 billion transactions/year**
- **1M TPS at peak** (steady-state ~10K TPS)
- **50K TPS** buyer-side, **5K TPS** platform processing
- **1M sellers**, each < 1K TPS

### Architecture (from diagram)

```
UI → LB → Checkout Service → Payment Service → Bank (external)
                ↓                    ↓
        Reserve Inventory     Payment Message Queue
        (soft reserve)        (partitioned by txn ID)
                ↑                    ↓
          Queue 2 ←──── Payment Success Message
                                     ↓
                              Payment Records (SQL)
                              + KV Store (hot path)

        Offline: Daily batch reconciliation
```

### Key Design Decisions in Diagram
| Decision | Rationale |
|----------|-----------|
| KV store for hot path | Fast, strong consistency, horizontal scale |
| Partition key = transaction ID | Even distribution, avoids hot partitions |
| NoSQL for inventory | High cardinality, needs horizontal scale |
| SQL for payment records | ACID for financial data, audit trail |
| Two-queue pattern | Decouple inventory reservation from payment confirmation |
| Wallet balance | Quick payment without bank round-trip |
| Daily batch reconciliation | Catch async inconsistencies offline |

---

## 2. Evaluation: Strengths

### ✅ What's Good (Staff-level signals)
1. **Scale math is shown** — 128B/year → ~4K TPS steady, 1M peak. Shows capacity planning thinking.
2. **Two-phase inventory** — Soft reserve on Queue 1, hard confirm on Queue 2 prevents overselling while not blocking payment.
3. **Partition by transaction ID** — Correct choice for even distribution. Avoids seller/buyer hot keys.
4. **Separation of hot path (KV) vs audit trail (SQL)** — Dual-write pattern is standard for payment systems.
5. **Wallet balance** — Reduces bank API latency for repeat buyers. Good UX optimization.
6. **Daily reconciliation** — Essential for payment systems. Shows awareness of eventual consistency realities.
7. **Bank auth token + credit card encryption** — Security awareness noted.

---

## 3. Evaluation: Gaps & Improvements Needed

### ❌ Critical Gaps (would be flagged in staff interview)

#### 3.1 Idempotency — NOT MENTIONED
**Problem:** At 1M TPS with retries, duplicate payments are inevitable.
**Fix:** Every payment request needs an idempotency key (client-generated UUID). Store in KV with TTL. Reject duplicates before hitting bank API.

#### 3.2 Distributed Transaction / Saga Pattern — IMPLICIT BUT NOT EXPLICIT
**Problem:** Checkout → Reserve Inventory → Process Payment → Confirm is a distributed transaction. The two-queue pattern hints at saga, but compensating actions (rollback) are not shown.
**Fix:** Explicitly define:
- **Happy path:** Reserve → Pay → Confirm → Release hold
- **Payment fails:** Reserve → Pay (fail) → Cancel reservation (compensating action)
- **Timeout:** Reserve → Pay (timeout) → Retry with idempotency → Eventually cancel if exhausted

#### 3.3 Exactly-Once Delivery — NOT ADDRESSED
**Problem:** Message queues provide at-least-once. Payment success message could be delivered twice → double inventory release.
**Fix:** Consumer idempotency. Deduplicate by transaction ID at the consumer level.

#### 3.4 Rate Limiting & Circuit Breaker to Bank — NOT SHOWN
**Problem:** Bank API has its own rate limits. At 1M TPS peak, bank can't handle all requests.
**Fix:**
- Token bucket rate limiter per bank endpoint
- Circuit breaker (closed → open → half-open) to prevent cascade failure
- Fallback to wallet balance when bank circuit is open

#### 3.5 Consistency Model — UNCLEAR
**Problem:** "Strong consistency" is mentioned for KV store but the system has eventual consistency between KV, SQL, and queues.
**Fix:** Define consistency boundaries:
- **Strong:** Within payment service (single KV partition)
- **Eventual:** Between payment service ↔ inventory service (via queues)
- **Periodic:** SQL audit trail (async replication + daily reconciliation)

#### 3.6 Failure Modes — NOT DISCUSSED
**Problem:** What happens when:
- Bank API is down? (circuit breaker + retry queue)
- KV store partition fails? (replica failover)
- Queue consumer crashes mid-processing? (dead letter queue + manual review)
- SQL write fails after KV write succeeds? (reconciliation catches it, but need alerting)

#### 3.7 Security Deep Dive — SHALLOW
**Problem:** "Auth token from bank API & credit card encryption" is mentioned but:
- No PCI-DSS compliance architecture (tokenization vault)
- No mention of TLS mutual auth to bank
- No fraud detection layer
- No audit logging strategy

#### 3.8 Observability — NOT MENTIONED
**Problem:** At 1M TPS, you need:
- Distributed tracing (every payment gets a trace ID)
- Real-time dashboards (payment success rate, latency P50/P99/P999)
- Alerting on anomalies (sudden drop in success rate = bank issue)

### ⚠️ Minor Gaps
- **No API versioning strategy** for bank integration changes
- **No mention of regional deployment** for latency (users worldwide?)
- **No data retention/archival policy** for payment records
- **Load balancer details** — L4 vs L7, sticky sessions for checkout flow?
- **No caching strategy** for seller/buyer profiles

---

## 4. Scoring (Staff Interview Rubric)

| Dimension | Score | Notes |
|-----------|-------|-------|
| Scale & Capacity Planning | 8/10 | Math shown, partitioning correct |
| Data Model & Storage | 7/10 | KV + SQL good, but consistency model unclear |
| Async Processing | 7/10 | Two-queue pattern solid, but idempotency/exactly-once missing |
| Failure Handling | 4/10 | Reconciliation only, no circuit breakers/DLQ/compensating actions |
| Security | 4/10 | Surface-level only, no PCI/tokenization |
| API Design | 3/10 | Not discussed |
| Observability | 2/10 | Not mentioned |
| Trade-off Communication | 6/10 | Some trade-offs implicit, should be explicit |
| **Overall** | **~6/10** | **Solid foundation but missing critical production concerns** |

### Verdict
**Borderline pass for senior, needs improvement for staff.** The core architecture is sound — the right components are identified and the scale math is reasonable. But a staff-level answer needs explicit discussion of failure modes, idempotency, saga/compensation, and observability. These aren't nice-to-haves; they're the difference between a system that works on a whiteboard and one that works in production at 1M TPS.

---

## 5. Improved Architecture (What Staff-Level Looks Like)

```
                            ┌─────────────┐
                            │  API Gateway │ ← Rate limiting, auth, request validation
                            │  (L7 LB)    │
                            └──────┬──────┘
                                   │
                            ┌──────▼──────┐
                            │  Checkout    │ ← Idempotency check (KV lookup)
                            │  Service     │ ← Generate payment_id (UUID v7)
                            └──────┬──────┘
                                   │
                    ┌──────────────┼──────────────┐
                    ▼              ▼               ▼
            ┌──────────┐  ┌──────────────┐  ┌──────────┐
            │ Inventory │  │   Payment    │  │  Fraud   │
            │ Service   │  │   Service    │  │  Engine  │
            │ (NoSQL)   │  │              │  │          │
            └──────────┘  └──────┬───────┘  └──────────┘
              soft reserve       │
                                 │ ← Circuit breaker
                    ┌────────────┼────────────┐
                    ▼            ▼             ▼
            ┌──────────┐  ┌──────────┐  ┌──────────┐
            │  Wallet   │  │   Bank   │  │ Payment  │
            │  Service  │  │   API    │  │  Token   │
            │  (KV)     │  │(external)│  │  Vault   │
            └──────────┘  └──────────┘  │ (PCI)    │
                                         └──────────┘
                    │
            ┌───────▼────────┐
            │  Event Bus     │ ← Kafka / SQS
            │  (partitioned  │   partition by payment_id
            │   by txn ID)   │
            └───────┬────────┘
                    │
        ┌───────────┼───────────┐
        ▼           ▼           ▼
  ┌──────────┐ ┌──────────┐ ┌──────────┐
  │ Inventory│ │ Payment  │ │ Notif.   │
  │ Confirm  │ │ Ledger   │ │ Service  │
  │ Consumer │ │ (SQL)    │ │          │
  └──────────┘ └──────────┘ └──────────┘
                    │
            ┌───────▼────────┐
            │  Reconciliation│ ← Daily batch job
            │  Service       │   Compares KV ↔ SQL ↔ Bank statement
            └────────────────┘
```

### Key Additions for Staff Level:
1. **Idempotency layer** at checkout (UUID v7 for time-ordered keys)
2. **Saga orchestrator** with explicit compensating actions
3. **Circuit breaker** to bank API with fallback
4. **PCI tokenization vault** — never store raw card numbers
5. **Fraud engine** — rule-based + ML scoring before payment
6. **Dead letter queue** for failed message processing
7. **Distributed tracing** end-to-end
8. **Event sourcing** on payment state machine for audit trail
