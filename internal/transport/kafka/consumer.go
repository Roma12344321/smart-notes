package kafka

import (
	"context"
	"fmt"

	"github.com/IBM/sarama"
	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/800-lbs/smart-notes/internal/config"
	"github.com/800-lbs/smart-notes/internal/tracing"
)

func NewConsumerGroup(cfg *config.ConsumerConfig) (sarama.ConsumerGroup, error) {
	saramaConfig := sarama.NewConfig()

	saramaConfig.ClientID = cfg.ClientID
	saramaConfig.Consumer.Return.Errors = true
	saramaConfig.Consumer.Offsets.AutoCommit.Enable = true

	if cfg.OffsetInitial == "oldest" {
		saramaConfig.Consumer.Offsets.Initial = sarama.OffsetOldest
	}

	group, err := sarama.NewConsumerGroup(cfg.Brokers, cfg.GroupID, saramaConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to init sarama consumer group: %w", err)
	}

	return group, nil
}

type Consumer struct {
	client     sarama.ConsumerGroup
	router     *Router
	logger     zerolog.Logger
	propagator propagation.TextMapPropagator
}

func NewConsumer(client sarama.ConsumerGroup, router *Router, logger zerolog.Logger) *Consumer {
	return &Consumer{
		client:     client,
		router:     router,
		logger:     logger.With().Str("module", "kafka-consumer").Logger(),
		propagator: otel.GetTextMapPropagator(),
	}
}

//nolint:wrapcheck
func (c *Consumer) Run(ctx context.Context) error {
	topics := c.router.Topics()
	if len(topics) == 0 {
		c.logger.Warn().Msg("no topics to consume")

		return nil
	}

	for {
		if err := c.client.Consume(ctx, topics, c); err != nil {
			return err
		}

		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
}

func (c *Consumer) Setup(sarama.ConsumerGroupSession) error   { return nil }
func (c *Consumer) Cleanup(sarama.ConsumerGroupSession) error { return nil }

func (c *Consumer) ConsumeClaim(session sarama.ConsumerGroupSession, claim sarama.ConsumerGroupClaim) error {
	for {
		select {
		case msg, ok := <-claim.Messages():
			if !ok {
				return nil
			}

			func() {
				carrier := ConsumerMessageCarrier{msg: msg}
				ctx := c.propagator.Extract(context.Background(), carrier)

				ctx, span := otel.Tracer("kafka-consumer").
					Start(ctx, msg.Topic+" process", trace.WithSpanKind(trace.SpanKindConsumer))
				defer span.End()

				eventType := carrier.Get("eventType")
				span.SetAttributes(
					attribute.String("messaging.system", "kafka"),
					attribute.String("messaging.destination.name", msg.Topic),
					attribute.Int64("messaging.kafka.partition", int64(msg.Partition)),
					attribute.Int64("messaging.kafka.offset", msg.Offset),
					attribute.String("messaging.kafka.event_type", eventType),
				)

				if err := c.router.Dispatch(ctx, msg, eventType); err != nil {
					_ = tracing.AddErrorToSpan(span, err)
					c.logger.Error().Ctx(ctx).Err(err).Str("topic", msg.Topic).Msg("failed to process message")

					return
				}

				span.SetStatus(codes.Ok, "success")
				session.MarkMessage(msg, "")
			}()

		case <-session.Context().Done():
			return nil
		}
	}
}
