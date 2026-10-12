package postgres

import (
	"context"
	"fmt"
	"uuid"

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

func (s *Storage) CreatePending(ctx context.Context, file domain.File) error {
	ctx, span := otel.Tracer("files.Storage").Start(
		ctx,
		"CreatePending",
		trace.WithAttributes(attribute.Stringer("fileID", file.ID)),
		trace.WithAttributes(attribute.Stringer("userID", file.UserID)),
		trace.WithAttributes(attribute.String("fileName", file.FileName)),
		trace.WithAttributes(attribute.Int64("fileSizeBytes", file.SizeBytes)),
	)
	defer span.End()

	_, err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).
		Exec(
			ctx,
			`INSERT INTO files(user_id, id, file_name, size_bytes, mime_type, status, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			file.UserID,
			file.ID,
			file.FileName,
			file.SizeBytes,
			file.MimeType,
			file.Status,
			file.CreatedAt,
		)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("storage.CreatePending %w", err))
	}

	return nil
}

func (s *Storage) GetByID(ctx context.Context, userID, fileID uuid.UUID) (domain.File, error) {
	ctx, span := otel.Tracer("files.Storage").Start(
		ctx,
		"GetByID",
		trace.WithAttributes(
			attribute.Stringer("fileID", fileID),
			attribute.Stringer("userID", userID),
		),
	)
	defer span.End()

	var file domain.File
	err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).
		QueryRow(
			ctx,
			`SELECT id, user_id, note_id, file_name, size_bytes, mime_type, status, created_at
			 FROM files
			 WHERE user_id = $1 AND id = $2 AND deleted_at IS NULL`,
			userID, fileID,
		).
		Scan(&file.ID, &file.UserID, &file.NoteID, &file.FileName, &file.SizeBytes,
			&file.MimeType, &file.Status, &file.CreatedAt)
	if err != nil {
		return domain.File{}, tracing.AddErrorToSpan(span, fmt.Errorf("storage.GetByID: %w", err))
	}

	return file, nil
}

func (s *Storage) AttachToNote(ctx context.Context, userID, noteID uuid.UUID, fileIDs []uuid.UUID) (int64, error) {
	ctx, span := otel.Tracer("files.Storage").Start(
		ctx,
		"AttachToNote",
		trace.WithAttributes(attribute.Stringer("userID", userID)),
		trace.WithAttributes(attribute.Stringer("noteID", noteID)),
		trace.WithAttributes(tracing.UUIDSlice("fileIDs", fileIDs)),
	)
	defer span.End()

	const query = `
		UPDATE files
		SET note_id = $1, status = $2
		WHERE user_id = $3
		  AND id = ANY($4::uuid[])
		  AND status = $5`

	cmd, err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).Exec(
		ctx,
		query,
		noteID,
		domain.FileStatusAttached,
		userID,
		fileIDs,
		domain.FileStatusPending,
	)
	if err != nil {
		return 0, tracing.AddErrorToSpan(span, fmt.Errorf("attach files query: %w", err))
	}

	return cmd.RowsAffected(), nil
}
