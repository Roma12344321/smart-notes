package graphs

import (
	"context"
	"fmt"
	"uuid"

	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/800-lbs/smart-notes/internal/clients/centrifugo"
	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/tracing"
)

//go:generate mockgen -source=./service.go -destination=./mocks/mocks.go -package mocks

type Storage interface {
	ReplaceNoteLabels(ctx context.Context, userID, noteID uuid.UUID, labels []domain.NoteEntity) error
	UpsertEntities(ctx context.Context, userID uuid.UUID, entities []domain.GraphEntity) error
	UpsertFacts(ctx context.Context, userID uuid.UUID, facts []domain.GraphFact) error
	SetGraphStatus(ctx context.Context, userID, noteID uuid.UUID, status domain.GraphStatus) error
	ApplySuggestedTitle(ctx context.Context, userID, noteID uuid.UUID, title string) error
	DeleteNoteGraph(ctx context.Context, userID, noteID uuid.UUID, entities, facts []uuid.UUID) error
	ListEntities(ctx context.Context, userID uuid.UUID) ([]domain.GraphEntity, error)
	ListFacts(ctx context.Context, userID uuid.UUID) ([]domain.GraphFact, error)
}

type Client interface {
	Publish(ctx context.Context, channel string, data any) error
}

type TxManager interface {
	Do(ctx context.Context, process func(ctx context.Context) error) error
}

const (
	eventTypeIngested = "NoteGraphIngested"
	eventTypeFailed   = "NoteGraphFailed"
)

type Service struct {
	logger    zerolog.Logger
	storage   Storage
	client    Client
	txManager TxManager
}

func New(logger zerolog.Logger, storage Storage, client Client, txManager TxManager) *Service {
	return &Service{
		logger:    logger.With().Str("module", "graphs.Service").Logger(),
		storage:   storage,
		client:    client,
		txManager: txManager,
	}
}

func (s *Service) Ingested(ctx context.Context, event domain.NoteGraphIngested) error {
	ctx, span := otel.Tracer("graphs.Service").Start(
		ctx,
		"Ingested",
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

		// Заголовок от graphiti: применяем только к заметкам с дефолтным
		// именем (настоящие названия не затираем); 0 строк — норма.
		if event.SuggestedTitle != nil && *event.SuggestedTitle != "" {
			if err := s.storage.ApplySuggestedTitle(ctx, event.UserID, event.NoteID, *event.SuggestedTitle); err != nil {
				return fmt.Errorf("apply suggested title: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return tracing.AddErrorToSpan(span, err)
	}

	go func(ctx context.Context) {
		if err := s.client.Publish(ctx, centrifugo.GraphChannel(event.UserID), centrifugo.Notification{
			Type: eventTypeIngested,
			Data: newIngestedNotification(event),
		}); err != nil {
			s.logger.Error().Err(err).Ctx(ctx).
				Stringer("userID", event.UserID).
				Stringer("noteID", event.NoteID).
				Msg("publish Ingested event to centrifugo")
		}
	}(context.WithoutCancel(ctx))

	return nil
}

func (s *Service) Deleted(ctx context.Context, event domain.NoteGraphDeleted) error {
	ctx, span := otel.Tracer("graphs.Service").Start(
		ctx,
		"Deleted",
		trace.WithAttributes(
			attribute.Stringer("noteID", event.NoteID),
			attribute.Stringer("userID", event.UserID),
		),
	)
	defer span.End()

	err := s.txManager.Do(ctx, func(ctx context.Context) error {
		return s.storage.DeleteNoteGraph(ctx, event.UserID, event.NoteID,
			event.RemovedEntities, event.RemovedFacts)
	})
	if err != nil {
		return tracing.AddErrorToSpan(span, err)
	}

	return nil
}

func (s *Service) Failed(ctx context.Context, event domain.NoteGraphFailed) error {
	ctx, span := otel.Tracer("graphs.Service").Start(
		ctx,
		"Failed",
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

		return nil
	})
	if err != nil {
		return tracing.AddErrorToSpan(span, err)
	}

	go func(ctx context.Context) {
		if err := s.client.Publish(ctx, centrifugo.NotificationsChannel(event.UserID), centrifugo.Notification{
			Type: eventTypeFailed,
			Data: newFailedNotification(event),
		}); err != nil {
			s.logger.Error().Err(err).Ctx(ctx).
				Stringer("userID", event.UserID).
				Stringer("noteID", event.NoteID).
				Msg("publish Failed event to centrifugo")
		}
	}(context.WithoutCancel(ctx))

	return nil
}

func (s *Service) Entities(ctx context.Context, userID uuid.UUID) ([]domain.GraphEntity, error) {
	ctx, span := otel.Tracer("graphs.Service").Start(
		ctx,
		"Entities",
		trace.WithAttributes(attribute.Stringer("userID", userID)),
	)
	defer span.End()

	entities, err := s.storage.ListEntities(ctx, userID)
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("list entities: %w", err))
	}

	return entities, nil
}

func (s *Service) Facts(ctx context.Context, userID uuid.UUID) ([]domain.GraphFact, error) {
	ctx, span := otel.Tracer("graphs.Service").Start(
		ctx,
		"Facts",
		trace.WithAttributes(attribute.Stringer("userID", userID)),
	)
	defer span.End()

	facts, err := s.storage.ListFacts(ctx, userID)
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("list facts: %w", err))
	}

	return facts, nil
}
