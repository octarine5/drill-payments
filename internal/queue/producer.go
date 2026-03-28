package queue

import (
	"context"
	"encoding/json"

	"github.com/payments-system/payments/internal/domain"
	"github.com/rs/zerolog/log"
	"github.com/segmentio/kafka-go"
)

// Producer publishes payment events to Kafka.
type Producer struct {
	writer *kafka.Writer
}

func NewProducer(brokers []string, topic string) *Producer {
	return &Producer{
		writer: &kafka.Writer{
			Addr:     kafka.TCP(brokers...),
			Topic:    topic,
			Balancer: &kafka.Hash{}, // partition by key (payment_id)
		},
	}
}

// PublishPaymentEvent sends a payment event to Kafka, partitioned by payment ID.
func (p *Producer) PublishPaymentEvent(ctx context.Context, event domain.PaymentEvent) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}

	msg := kafka.Message{
		Key:   []byte(event.PaymentID), // partition by payment_id for ordering
		Value: data,
	}

	if err := p.writer.WriteMessages(ctx, msg); err != nil {
		log.Error().Err(err).
			Str("payment_id", event.PaymentID).
			Str("event_type", event.Type).
			Msg("failed to publish payment event")
		return err
	}

	log.Info().
		Str("payment_id", event.PaymentID).
		Str("event_type", event.Type).
		Msg("published payment event")
	return nil
}

func (p *Producer) Close() error {
	return p.writer.Close()
}
