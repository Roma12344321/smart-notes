package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/800-lbs/smart-notes/internal/domain"
	txmanager "github.com/800-lbs/smart-notes/internal/storage/postgres/tx-manager"
	"github.com/800-lbs/smart-notes/internal/tracing"
)

type ConnManager interface {
	GetConn() *pgxpool.Pool
}

type Storage struct {
	connManager ConnManager
}

func New(connManager ConnManager) *Storage {
	return &Storage{connManager: connManager}
}

func (s *Storage) CreateNote(ctx context.Context, note domain.Note) error {
	ctx, span := otel.Tracer("notes.Storage").Start(
		ctx,
		"CreateNote",
		trace.WithAttributes(
			attribute.Stringer("noteID", note.ID),
			attribute.Stringer("userID", note.UserID),
			attribute.String("noteName", note.Name),
		),
	)
	defer span.End()

	const query = `
		INSERT INTO notes(id, user_id, name, text, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)`

	_, err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).
		Exec(ctx, query, note.ID, note.UserID, note.Name, note.Text, note.CreatedAt, note.UpdatedAt).
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("storage.CreateNote: %w", err))
	}

	return nil
}
