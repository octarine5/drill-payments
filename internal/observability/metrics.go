package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Metrics tracks payment system metrics via Prometheus.
var (
	PaymentTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "payment_total",
			Help: "Total number of payments processed",
		},
		[]string{"status", "method"},
	)

	PaymentLatency = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "payment_latency_seconds",
			Help:    "Payment processing latency in seconds",
			Buckets: []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
		},
		[]string{"method"},
	)

	BankLatency = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "bank_api_latency_seconds",
			Help:    "Bank API call latency in seconds",
			Buckets: []float64{0.05, 0.1, 0.25, 0.5, 1, 2, 5},
		},
		[]string{"operation"}, // "charge", "refund"
	)

	PaymentErrors = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "payment_errors_total",
			Help: "Total payment processing errors",
		},
		[]string{"error_type"},
	)

	CircuitBreakerState = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "circuit_breaker_state",
			Help: "Current circuit breaker state (0=closed, 1=open, 2=half-open)",
		},
		[]string{"service"},
	)

	WalletBalance = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "wallet_balance_cents",
			Help: "Current wallet balance in cents",
		},
		[]string{"buyer_id"},
	)

	QueueDepth = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "queue_depth",
			Help: "Current message queue depth",
		},
		[]string{"queue"},
	)

	ReconciliationDiscrepancies = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "reconciliation_discrepancies",
			Help: "Number of discrepancies found in last reconciliation run",
		},
		[]string{"type"},
	)
)
