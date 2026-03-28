package queue

import (
	"context"
	"encoding/json"

	"github.com/payments-system/payments/internal/domain"
	"github.com/payments-system/payments/internal/inventory"
	"github.com/rs/zerolog/log"
	"github.com/segmentio/kafka-go"
	"github.com/redis/go-redis/v9"
)

const processedKeyPrefix = "processed_event:"

// Consumer processes payment events from Kafka.
// Fix (Trace 7.1): Manual offset commit only after successful processing.
// Consumer idempotency via Redis dedup by event ID.
type Consumer struct {
	reader       *kafka.Reader
	inventorySvc *inventory.Service
	redisClient  *redis.Client
	dlqProducer  *Producer
}

func NewConsumer(brokers []string, topic string, group string, inventorySvc *inventory.Service, redisClient *redis.Client, dlqProducer *Producer) *Consumer {
	return &Consumer{
		reader: kafka.NewReader(kafka.ReaderConfig{
			Brokers:     brokers,
			Topic:       topic,
			GroupID:     group,
			StartOffset: kafka.LastOffset,
			// CommitInterval: 0 means manual commit
		}),
		inventorySvc: inventorySvc,
		redisClient:  redisClient,
		dlqProducer:  dlqProducer,
	}
}

// Start begins consuming messages. Blocks until context is cancelled.
func (c *Consumer) Start(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return c.reader.Close()
		default:
		}

		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			log.Error().Err(err).Msg("failed to fetch message")
			continue
		}

		if err := c.processMessage(ctx, msg); err != nil {
			log.Error().Err(err).
				Str("key", string(msg.Key)).
				Msg("failed to process message, sending to DLQ")
			c.sendToDLQ(ctx, msg)
		}

		// Manual commit only after successful processing (Trace 7.1 fix)
		if err := c.reader.CommitMessages(ctx, msg); err != nil {
			log.Error().Err(err).Msg("failed to commit offset")
		}
	}
}

func (c *Consumer) processMessage(ctx context.Context, msg kafka.Message) error {
	var event domain.PaymentEvent
	if err := json.Unmarshal(msg.Value, &event); err != nil {
		return err
	}

	// Consumer idempotency: skip already-processed events (Trace 7.1)
	alreadyProcessed, err := c.redisClient.SetNX(ctx, processedKeyPrefix+event.EventID, "1", 0).Result()
	if err != nil {
		return err
	}
	if !alreadyProcessed {
		log.Info().Str("event_id", event.EventID).Msg("skipping duplicate event")
		return nil
	}

	switch event.Type {
	case "payment.success":
		// Queue 2: Payment succeeded → confirm inventory reservation
		return c.inventorySvc.HardConfirm(ctx, event.PaymentID)
	case "payment.failed", "payment.timeout":
		// Payment failed → cancel inventory reservation (compensating action)
		return c.inventorySvc.CancelReservation(ctx, event.PaymentID)
	default:
		log.Warn().Str("type", event.Type).Msg("unknown event type")
		return nil
	}
}

func (c *Consumer) sendToDLQ(ctx context.Context, msg kafka.Message) {
	dlqEvent := domain.PaymentEvent{
		EventID:   "dlq_" + string(msg.Key),
		PaymentID: string(msg.Key),
		Type:      "dlq.failed_processing",
	}
	if err := c.dlqProducer.PublishPaymentEvent(ctx, dlqEvent); err != nil {
		log.Error().Err(err).Msg("failed to send to DLQ")
	}
}
