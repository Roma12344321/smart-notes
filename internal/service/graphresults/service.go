package graphresults

import (
	"context"
	"fmt"
	"uuid"

	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/tracing"
)

//go:generate mockgen -source=./service.go -destination=./mocks/mocks.go -package mocks

type Storage interface {
	ReplaceNoteLabels(ctx context.Context, userID, noteID uuid.UUID, labels []domain.NoteEntity) error
	UpsertEntities(ctx context.Context, userID uuid.UUID, entities []domain.GraphEntity) error
	UpsertFacts(ctx context.Context, userID uuid.UUID, facts []domain.GraphFact) error
	SetGraphStatus(ctx context.Context, userID, noteID uuid.UUID, status domain.GraphStatus) error
}

type Publisher interface {
	Publish(ctx context.Context, channel string, data any) error
}

type TxManager interface {
	Do(ctx context.Context, process func(ctx context.Context) error) error
}

const (
	eventTypeIngested = "NoteGraphIngested"
	eventTypeFailed   = "NoteGraphFailed"

	channelNamespaceGraph         = "graph"
	channelNamespaceNotifications = "notifications"
)

type envelope[T any] struct {
	Type string `json:"type"`
	Data T      `json:"data"`
}

type Service struct {
	logger    zerolog.Logger
	storage   Storage
	publisher Publisher
	txManager TxManager
}

func New(logger zerolog.Logger, storage Storage, publisher Publisher, txManager TxManager) *Service {
	return &Service{
		logger:    logger.With().Str("module", "graphresults.Service").Logger(),
		storage:   storage,
		publisher: publisher,
		txManager: txManager,
	}
}

func (s *Service) HandleIngested(ctx context.Context, event domain.NoteGraphIngested) error {
	ctx, span := otel.Tracer("graphresults.Service").Start(
		ctx,
		"HandleIngested",
		trace.WithAttributes(
			attribute.Stringer("noteID", event.NoteID),
			attribute.Stringer("userID", event.UserID),
		),
	)
	defer span.End()

	err := s.txManager.Do(ctx, func(ctx context.Context) error {
		if err := s.storage.ReplaceNoteLabels(ctx, event.UserID, event.NoteID, event.Note.Entities); err != nil {
			return fmt.Errorf("replace note labels: %w", err)
		}

		if err := s.storage.UpsertEntities(ctx, event.UserID, event.GraphDelta.Entities); err != nil {
			return fmt.Errorf("upsert graph entities: %w", err)
		}

		if err := s.storage.UpsertFacts(ctx, event.UserID, event.GraphDelta.Facts); err != nil {
			return fmt.Errorf("upsert graph facts: %w", err)
		}

		if err := s.storage.SetGraphStatus(ctx, event.UserID, event.NoteID, domain.GraphStatusProcessed); err != nil {
			return fmt.Errorf("set graph status: %w", err)
		}

		// TODO: outbox
		if err := s.publisher.Publish(ctx, graphChannel(event.UserID), envelope[domain.NoteGraphIngested]{
			Type: eventTypeIngested,
			Data: event,
		}); err != nil {
			return fmt.Errorf("publish ingested event to centrifugo: %w", err)
		}

		return nil
	})
	if err != nil {
		return tracing.AddErrorToSpan(span, err)
	}

	return nil
}

func (s *Service) HandleFailed(ctx context.Context, event domain.NoteGraphFailed) error {
	ctx, span := otel.Tracer("graphresults.Service").Start(
		ctx,
		"HandleFailed",
		trace.WithAttributes(
			attribute.Stringer("noteID", event.NoteID),
			attribute.Stringer("userID", event.UserID),
			attribute.String("errorType", event.ErrorType),
		),
	)
	defer span.End()

	err := s.txManager.Do(ctx, func(ctx context.Context) error {
		if err := s.storage.SetGraphStatus(ctx, event.UserID, event.NoteID, domain.GraphStatusFailed); err != nil {
			return fmt.Errorf("set graph status: %w", err)
		}

		// TODO: outbox
		if err := s.publisher.Publish(ctx, notificationsChannel(event.UserID), envelope[domain.NoteGraphFailed]{
			Type: eventTypeFailed,
			Data: event,
		}); err != nil {
			return fmt.Errorf("publish failed event to centrifugo: %w", err)
		}

		return nil
	})
	if err != nil {
		return tracing.AddErrorToSpan(span, err)
	}

	return nil
}

func graphChannel(userID uuid.UUID) string {
	return channelNamespaceGraph + ":" + userID.String()
}

func notificationsChannel(userID uuid.UUID) string {
	return channelNamespaceNotifications + ":" + userID.String()
}
