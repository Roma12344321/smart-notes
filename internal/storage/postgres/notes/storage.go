package postgres

import (
	"context"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"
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
		Exec(ctx, query, note.ID, note.UserID, note.Name, note.Text, note.CreatedAt, note.UpdatedAt)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("storage.CreateNote: %w", err))
	}

	return nil
}

func (s *Storage) ListNotes(ctx context.Context, userID uuid.UUID) ([]domain.Note, error) {
	ctx, span := otel.Tracer("notes.Storage").Start(
		ctx,
		"ListNotes",
		trace.WithAttributes(attribute.Stringer("userID", userID)),
	)
	defer span.End()

	const query = `
		SELECT n.id, n.user_id, n.name, n.text, n.created_at, n.updated_at,
			COALESCE(n.graph_status, 'pending'),
			COALESCE(array_agg(DISTINCT f.id) FILTER (WHERE f.id IS NOT NULL), '{}') AS file_ids,
			COALESCE(jsonb_agg(DISTINCT jsonb_build_object(
				'id', f.id, 'name', f.file_name, 'mime', f.mime_type, 'size', f.size_bytes))
				FILTER (WHERE f.id IS NOT NULL), '[]') AS files,
			COALESCE(jsonb_agg(DISTINCT jsonb_build_object('name', l.name, 'summary', l.summary))
				FILTER (WHERE l.name IS NOT NULL), '[]') AS labels
		FROM notes n
		LEFT JOIN files f ON f.note_id = n.id AND f.deleted_at IS NULL
		LEFT JOIN note_labels l ON l.note_id = n.id
		WHERE n.user_id = $1 AND n.deleted_at IS NULL
		GROUP BY n.id
		ORDER BY n.created_at DESC`

	rows, err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).Query(ctx, query, userID)
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("storage.ListNotes: %w", err))
	}

	notes, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Note, error) {
		var note domain.Note
		err := row.Scan(
			&note.ID, &note.UserID, &note.Name, &note.Text, &note.CreatedAt, &note.UpdatedAt,
			&note.GraphStatus, &note.FileIDs, &note.Files, &note.Labels,
		)
		if err != nil {
			return note, fmt.Errorf("scan note: %w", err)
		}

		return note, nil
	})
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("storage.ListNotes collect: %w", err))
	}

	return notes, nil
}

func (s *Storage) UpdateNote(ctx context.Context, note domain.Note) error {
	ctx, span := otel.Tracer("notes.Storage").Start(
		ctx,
		"UpdateNote",
		trace.WithAttributes(
			attribute.Stringer("noteID", note.ID),
			attribute.Stringer("userID", note.UserID),
		),
	)
	defer span.End()

	const query = `
		UPDATE notes
		SET name = $1, text = $2, graph_status = 'pending', updated_at = $3
		WHERE id = $4 AND user_id = $5 AND deleted_at IS NULL`

	tag, err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).Exec(
		ctx, query, note.Name, note.Text, note.UpdatedAt, note.ID, note.UserID)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("storage.UpdateNote: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return tracing.AddErrorToSpan(span, domain.ErrNoteNotFound)
	}

	return nil
}

func (s *Storage) DeleteNote(ctx context.Context, userID, noteID uuid.UUID) error {
	ctx, span := otel.Tracer("notes.Storage").Start(
		ctx,
		"DeleteNote",
		trace.WithAttributes(
			attribute.Stringer("noteID", noteID),
			attribute.Stringer("userID", userID),
		),
	)
	defer span.End()

	const query = `
		UPDATE notes
		SET deleted_at = now(), updated_at = now()
		WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL`

	tag, err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).Exec(ctx, query, noteID, userID)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("storage.DeleteNote: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return tracing.AddErrorToSpan(span, domain.ErrNoteNotFound)
	}

	return nil
}
