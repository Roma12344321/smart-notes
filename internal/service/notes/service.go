package notes

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/service/events"
	"github.com/800-lbs/smart-notes/internal/tracing"
)

type Storage interface {
	CreateNote(ctx context.Context, note domain.Note) error
	ListNotes(ctx context.Context, userID uuid.UUID) ([]domain.Note, error)
	UpdateNote(ctx context.Context, note domain.Note) error
	DeleteNote(ctx context.Context, userID, noteID uuid.UUID) error
}

type FileStorage interface {
	AttachToNote(ctx context.Context, userID, noteID uuid.UUID, fileIDs []uuid.UUID) (int64, error)
}

type EventPublisher interface {
	PublishNoteCreated(ctx context.Context, note domain.Note) error
	PublishNoteDeleted(ctx context.Context, userID, noteID uuid.UUID) error
}

type TxManager interface {
	Do(ctx context.Context, process func(ctx context.Context) error) error
}

type EventRecorder interface {
	Record(ctx context.Context, userID uuid.UUID, event string, props map[string]any)
}

type Service struct {
	storage   Storage
	files     FileStorage
	publisher EventPublisher
	txManager TxManager
	events    EventRecorder
}

func New(
	storage Storage,
	files FileStorage,
	publisher EventPublisher,
	txManager TxManager,
) *Service {
	return &Service{
		storage:   storage,
		files:     files,
		publisher: publisher,
		txManager: txManager,
	}
}

// WithEvents подключает рекордер продуктовых событий (nil = выключено).
func (s *Service) WithEvents(rec EventRecorder) *Service {
	s.events = rec

	return s
}

func (s *Service) CreateNote(
	ctx context.Context,
	userID uuid.UUID,
	name, text string,
	fileIDs []uuid.UUID,
) (domain.Note, error) {
	ctx, span := otel.Tracer("notes.Service").Start(
		ctx,
		"CreateNote",
		trace.WithAttributes(
			attribute.Stringer("userID", userID),
			attribute.String("name", name),
			tracing.UUIDSlice("fileIDs", fileIDs),
		),
	)
	defer span.End()

	noteID := uuid.NewV7()
	span.SetAttributes(attribute.String("noteID", noteID.String()))

	createdAt := time.Now()
	note := domain.Note{
		ID:          noteID,
		UserID:      userID,
		Name:        name,
		Text:        text,
		FileIDs:     fileIDs,
		GraphStatus: domain.GraphStatusPending,
		CreatedAt:   createdAt,
		UpdatedAt:   createdAt,
	}

	err := s.txManager.Do(ctx, func(ctx context.Context) error {
		if err := s.storage.CreateNote(ctx, note); err != nil {
			return fmt.Errorf("create notes: %w", err)
		}

		if len(fileIDs) > 0 {
			if _, err := s.files.AttachToNote(ctx, userID, note.ID, fileIDs); err != nil {
				return fmt.Errorf("attach files: %w", err)
			}
		}

		// TODO: outbox
		if err := s.publisher.PublishNoteCreated(ctx, note); err != nil {
			return fmt.Errorf("publish notes created: %w", err)
		}

		return nil
	})
	if err != nil {
		return domain.Note{}, tracing.AddErrorToSpan(span, err)
	}

	if s.events != nil {
		s.events.Record(ctx, userID, events.EventNoteCreated,
			map[string]any{"noteID": note.ID.String(), "files": len(fileIDs)})
	}

	return note, nil
}

func (s *Service) ListNotes(ctx context.Context, userID uuid.UUID) ([]domain.Note, error) {
	ctx, span := otel.Tracer("notes.Service").Start(
		ctx,
		"ListNotes",
		trace.WithAttributes(attribute.Stringer("userID", userID)),
	)
	defer span.End()

	notes, err := s.storage.ListNotes(ctx, userID)
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("list notes: %w", err))
	}

	return notes, nil
}

func (s *Service) UpdateNote(
	ctx context.Context,
	userID, noteID uuid.UUID,
	name, text string,
) (domain.Note, error) {
	ctx, span := otel.Tracer("notes.Service").Start(
		ctx,
		"UpdateNote",
		trace.WithAttributes(
			attribute.Stringer("noteID", noteID),
			attribute.Stringer("userID", userID),
		),
	)
	defer span.End()

	note := domain.Note{
		ID:        noteID,
		UserID:    userID,
		Name:      name,
		Text:      text,
		UpdatedAt: time.Now().UTC(),
	}

	err := s.txManager.Do(ctx, func(ctx context.Context) error {
		if err := s.storage.UpdateNote(ctx, note); err != nil {
			return fmt.Errorf("update note: %w", err)
		}

		// переобработка графа: графити дедупит по note:<id>
		if err := s.publisher.PublishNoteCreated(ctx, note); err != nil {
			return fmt.Errorf("publish notes updated: %w", err)
		}

		return nil
	})
	if err != nil {
		return domain.Note{}, tracing.AddErrorToSpan(span, err)
	}

	return note, nil
}

func (s *Service) DeleteNote(ctx context.Context, userID, noteID uuid.UUID) error {
	ctx, span := otel.Tracer("notes.Service").Start(
		ctx,
		"DeleteNote",
		trace.WithAttributes(
			attribute.Stringer("noteID", noteID),
			attribute.Stringer("userID", userID),
		),
	)
	defer span.End()

	if err := s.storage.DeleteNote(ctx, userID, noteID); err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("delete note: %w", err))
	}

	// событие удаления — best-effort: заметка уже удалена, фейл паблиша
	// не должен ломать ответ пользователю (graphiti дочистит при ретрае
	// из очереди мёртвых писем/ручной переотправке)
	_ = s.publisher.PublishNoteDeleted(ctx, userID, noteID)

	return nil
}
