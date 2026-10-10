package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/IBM/sarama"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/800-lbs/smart-notes/internal/config"
	"github.com/800-lbs/smart-notes/internal/tracing"
)

const (
	retryBackoff = 250 * time.Millisecond

	headerEventType = "eventType"
	headerEventID   = "eventID"
)

type Producer struct {
	syncProducer sarama.SyncProducer
	propagator   propagation.TextMapPropagator
}

func NewProducer(cfg *config.Config) (*Producer, error) {
	saramaConfig := sarama.NewConfig()

	saramaConfig.ClientID = cfg.Producer.ClientID

	saramaConfig.Producer.Return.Successes = true
	saramaConfig.Producer.RequiredAcks = sarama.WaitForAll

	saramaConfig.Producer.Idempotent = true
	saramaConfig.Net.MaxOpenRequests = 1

	saramaConfig.Producer.Retry.Max = cfg.Producer.MaxRetries

	saramaConfig.Producer.Retry.Backoff = retryBackoff

	syncProducer, err := sarama.NewSyncProducer(cfg.Producer.Brokers, saramaConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to init sarama producer: %w", err)
	}

	return &Producer{
		syncProducer: syncProducer,
		propagator:   otel.GetTextMapPropagator(),
	}, nil
}

func (p *Producer) Publish(ctx context.Context, topic string, key string, data any) error {
	return p.PublishEvent(ctx, topic, key, "", "", data)
}

func (p *Producer) PublishEvent(ctx context.Context, topic, key, eventType, eventID string, data any) error {
	ctx, span := otel.Tracer("kafka-producer").Start(
		ctx,
		topic+"_publish",
		trace.WithSpanKind(trace.SpanKindProducer),
	)
	defer span.End()

	span.SetAttributes(
		attribute.String("messaging.system", "kafka"),
		attribute.String("messaging.destination.name", topic),
		attribute.String("messaging.operation", "publish"),
	)

	payload, err := json.Marshal(data)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("serialize message: %w", err))
	}

	msg := &sarama.ProducerMessage{
		Topic: topic,
		Value: sarama.ByteEncoder(payload),
	}
	if key != "" {
		msg.Key = sarama.StringEncoder(key)
		span.SetAttributes(attribute.String("messaging.kafka.message_key", key))
	}

	if eventType != "" {
		msg.Headers = append(msg.Headers,
			sarama.RecordHeader{Key: []byte(headerEventType), Value: []byte(eventType)},
			sarama.RecordHeader{Key: []byte(headerEventID), Value: []byte(eventID)},
		)
		span.SetAttributes(
			attribute.String("messaging.kafka.event_type", eventType),
			attribute.String("messaging.kafka.event_id", eventID),
		)
	}

	carrier := &RecordHeadersCarrier{Headers: &msg.Headers}
	p.propagator.Inject(ctx, carrier)

	partition, offset, err := p.syncProducer.SendMessage(msg)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("send message to kafka: %w", err))
	}

	span.SetAttributes(
		attribute.Int64("messaging.kafka.partition", int64(partition)),
		attribute.Int64("messaging.kafka.offset", offset),
	)
	span.SetStatus(codes.Ok, "message sent")

	return nil
}

func (p *Producer) Close() error {
	if err := p.syncProducer.Close(); err != nil {
		return fmt.Errorf("close sync producer: %w", err)
	}

	return nil
}
