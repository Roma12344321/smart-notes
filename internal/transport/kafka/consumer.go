package kafka

import (
	"context"

	"github.com/IBM/sarama"
	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type MessageDispatcher interface {
	Dispatch(ctx context.Context, msg *sarama.ConsumerMessage, eventType string) error
}

type Consumer struct {
	router     MessageDispatcher
	logger     zerolog.Logger
	propagator propagation.TextMapPropagator
	tracer     trace.Tracer
}

func NewConsumer(router MessageDispatcher, logger zerolog.Logger) *Consumer {
	return &Consumer{
		router:     router,
		logger:     logger,
		propagator: otel.GetTextMapPropagator(),
		tracer:     otel.Tracer("kafka-consumer"),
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

				ctx, span := c.tracer.Start(
					ctx,
					msg.Topic+" process",
					trace.WithSpanKind(trace.SpanKindConsumer),
				)
				defer span.End()

				eventType := carrier.Get("event_type")

				span.SetAttributes(
					attribute.String("messaging.system", "kafka"),
					attribute.String("messaging.destination.name", msg.Topic),
					attribute.Int64("messaging.kafka.partition", int64(msg.Partition)),
					attribute.Int64("messaging.kafka.offset", msg.Offset),
					attribute.String("messaging.kafka.event_type", eventType),
				)

				err := c.router.Dispatch(ctx, msg, eventType)
				if err != nil {
					span.RecordError(err)
					span.SetStatus(codes.Error, err.Error())

					c.logger.Error().
						Err(err).
						Str("topic", msg.Topic).
						Str("event_type", eventType).
						Msg("ошибка обработки сообщения")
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
