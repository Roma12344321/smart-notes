package notes

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"go.opentelemetry.io/otel"

	"github.com/800-lbs/smart-notes/internal/config"
	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/kafka"
	"github.com/800-lbs/smart-notes/internal/tracing"
)

const (
	eventTypeNoteCreated = "CreateNote"
	eventTypeNoteDeleted = "DeleteNote"
	schemaVersion        = 1
)

type Publisher struct {
	producer *kafka.Producer
	topic    string
}

func NewPublisher(cfg *config.Config, producer *kafka.Producer) *Publisher {
	return &Publisher{producer: producer, topic: cfg.Producer.TopicNotes}
}

type noteCreatedEvent struct {
	ID        uuid.UUID   `json:"id"`
	Name      string      `json:"name"`
	FileIDs   []uuid.UUID `json:"fileIDs"`
	Text      string      `json:"text"`
	CreatedAt time.Time   `json:"createdAt"`
	UserID    uuid.UUID   `json:"userID"`
}

func (p *Publisher) PublishNoteCreated(ctx context.Context, note domain.Note) error {
	ctx, span := otel.Tracer("notes.Publisher").Start(ctx, "PublishNoteCreated")
	defer span.End()

	event := noteCreatedEvent{
		ID:        note.ID,
		Name:      note.Name,
		FileIDs:   note.FileIDs,
		Text:      note.Text,
		CreatedAt: note.CreatedAt,
		UserID:    note.UserID,
	}

	err := p.producer.PublishEvent(
		ctx,
		p.topic,
		note.UserID.String(),
		eventTypeNoteCreated,
		note.ID.String(),
		schemaVersion,
		event,
	)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("publish notes created event: %w", err))
	}

	return nil
}

type noteDeletedEvent struct {
	ID     uuid.UUID `json:"id"`
	UserID uuid.UUID `json:"userID"`
}

func (p *Publisher) PublishNoteDeleted(ctx context.Context, userID, noteID uuid.UUID) error {
	ctx, span := otel.Tracer("notes.Publisher").Start(ctx, "PublishNoteDeleted")
	defer span.End()

	err := p.producer.PublishEvent(
		ctx,
		p.topic,
		userID.String(),
		eventTypeNoteDeleted,
		noteID.String(),
		schemaVersion,
		noteDeletedEvent{ID: noteID, UserID: userID},
	)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("publish notes deleted event: %w", err))
	}

	return nil
}
