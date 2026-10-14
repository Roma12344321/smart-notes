package graphresults

import (
	"context"
	"fmt"

	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/tracing"
)

//go:generate mockgen -source=./handler.go -destination=./mocks/mocks.go -package mocks

type Service interface {
	Ingested(ctx context.Context, event domain.NoteGraphIngested) error
	Failed(ctx context.Context, event domain.NoteGraphFailed) error
	Deleted(ctx context.Context, event domain.NoteGraphDeleted) error
}

type IngestedHandler struct {
	service Service
	logger  zerolog.Logger
}

func NewIngestedHandler(service Service, logger zerolog.Logger) *IngestedHandler {
	return &IngestedHandler{
		service: service,
		logger:  logger.With().Str("module", "graph-results-ingested-handler").Logger(),
	}
}

func (h *IngestedHandler) Handle(ctx context.Context, event noteGraphIngested) error {
	ctx, span := otel.Tracer("graphresults.IngestedHandler").Start(
		ctx,
		"Handle",
		trace.WithAttributes(
			attribute.Stringer("noteID", event.NoteID),
			attribute.Stringer("userID", event.UserID),
		),
	)
	defer span.End()

	if err := h.service.Ingested(ctx, event.toDomain()); err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("handle ingested event: %w", err))
	}

	h.logger.Debug().
		Str("noteID", event.NoteID.String()).
		Str("userID", event.UserID.String()).
		Msg("graph ingested event handled")

	return nil
}

type FailedHandler struct {
	service Service
	logger  zerolog.Logger
}

func NewFailedHandler(service Service, logger zerolog.Logger) *FailedHandler {
	return &FailedHandler{
		service: service,
		logger:  logger.With().Str("module", "graph-results-failed-handler").Logger(),
	}
}

func (h *FailedHandler) Handle(ctx context.Context, event noteGraphFailed) error {
	ctx, span := otel.Tracer("graphresults.FailedHandler").Start(
		ctx,
		"Handle",
		trace.WithAttributes(
			attribute.Stringer("noteID", event.NoteID),
			attribute.Stringer("userID", event.UserID),
			attribute.String("errorType", event.ErrorType),
		),
	)
	defer span.End()

	if err := h.service.Failed(ctx, event.toDomain()); err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("handle failed event: %w", err))
	}

	h.logger.Debug().
		Str("noteID", event.NoteID.String()).
		Str("userID", event.UserID.String()).
		Str("errorType", event.ErrorType).
		Msg("graph failed event handled")

	return nil
}

type DeletedHandler struct {
	service Service
	logger  zerolog.Logger
}

func NewDeletedHandler(service Service, logger zerolog.Logger) *DeletedHandler {
	return &DeletedHandler{
		service: service,
		logger:  logger.With().Str("module", "graph-results-deleted-handler").Logger(),
	}
}

func (h *DeletedHandler) Handle(ctx context.Context, event noteGraphDeleted) error {
	ctx, span := otel.Tracer("graphresults.DeletedHandler").Start(
		ctx,
		"Handle",
		trace.WithAttributes(
			attribute.Stringer("noteID", event.NoteID),
			attribute.Stringer("userID", event.UserID),
		),
	)
	defer span.End()

	if err := h.service.Deleted(ctx, event.toDomain()); err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("handle deleted event: %w", err))
	}

	h.logger.Debug().
		Str("noteID", event.NoteID.String()).
		Int("removedEntities", len(event.RemovedEntities)).
		Int("removedFacts", len(event.RemovedFacts)).
		Msg("graph deleted event handled")

	return nil
}
