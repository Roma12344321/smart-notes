package files

import (
	"context"
	"fmt"
	"io"
	"time"
	"uuid"

	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/service/events"
	"github.com/800-lbs/smart-notes/internal/tracing"
)

type S3Client interface {
	UploadStream(
		ctx context.Context,
		userID, fileID uuid.UUID,
		body io.Reader,
		size int64,
		contentType string,
	) error

	Delete(ctx context.Context, userID, fileID uuid.UUID) error

	DownloadStream(ctx context.Context, userID, fileID uuid.UUID) (io.ReadCloser, error)
}

type Storage interface {
	CreatePending(ctx context.Context, file domain.File) error

	GetByID(ctx context.Context, userID, fileID uuid.UUID) (domain.File, error)
}

type EventRecorder interface {
	Record(ctx context.Context, userID uuid.UUID, event string, props map[string]any)
}

type Service struct {
	logger  zerolog.Logger
	storage Storage
	s3      S3Client
	events  EventRecorder
}

func New(logger zerolog.Logger, storage Storage, s3 S3Client) *Service {
	return &Service{
		logger:  logger.With().Str("component", "files.Service").Logger(),
		storage: storage,
		s3:      s3,
	}
}

// WithEvents подключает рекордер продуктовых событий (nil = выключено).
func (s *Service) WithEvents(rec EventRecorder) *Service {
	s.events = rec

	return s
}

func (s *Service) Upload(
	ctx context.Context,
	userID uuid.UUID,
	filename string,
	size int64,
	mimeType string,
	reader io.Reader,
) (uuid.UUID, error) {
	ctx, span := otel.Tracer("files.Service").Start(
		ctx,
		"Upload",
		trace.WithAttributes(
			attribute.Stringer("userID", userID),
			attribute.String("filename", filename),
			attribute.String("mimeType", mimeType),
			attribute.Int64("size", size),
		),
	)
	defer span.End()

	fileID := uuid.NewV7()
	span.SetAttributes(attribute.Stringer("fileID", fileID))

	if err := s.s3.UploadStream(ctx, userID, fileID, reader, size, mimeType); err != nil {
		return uuid.Nil(), tracing.AddErrorToSpan(span, fmt.Errorf("upload stream: %w", err))
	}

	file := domain.File{
		ID:        fileID,
		UserID:    userID,
		FileName:  filename,
		SizeBytes: size,
		MimeType:  mimeType,
		Status:    domain.FileStatusPending,
		CreatedAt: time.Now(),
	}

	if err := s.storage.CreatePending(ctx, file); err != nil {
		s3Err := s.s3.Delete(ctx, userID, fileID)
		if s3Err != nil {
			span.RecordError(s3Err)
			s.logger.Error().
				Stringer("fileID", fileID).Stringer("userID", userID).Ctx(ctx).Err(s3Err).
				Msg("failed to delete pending file")
		}

		return uuid.Nil(), tracing.AddErrorToSpan(span, fmt.Errorf("save file pending: %w", err))
	}

	if s.events != nil {
		s.events.Record(ctx, userID, events.EventFileUploaded,
			map[string]any{"mime": mimeType, "size": size})
	}

	return fileID, nil
}

// Download — тело файла из S3 + метаданные из БД (для имени и Content-Type).
func (s *Service) Download(
	ctx context.Context,
	userID, fileID uuid.UUID,
) (domain.File, io.ReadCloser, error) {
	ctx, span := otel.Tracer("files.Service").Start(
		ctx,
		"Download",
		trace.WithAttributes(
			attribute.Stringer("userID", userID),
			attribute.Stringer("fileID", fileID),
		),
	)
	defer span.End()

	file, err := s.storage.GetByID(ctx, userID, fileID)
	if err != nil {
		return domain.File{}, nil, tracing.AddErrorToSpan(span, fmt.Errorf("get file: %w", err))
	}

	body, err := s.s3.DownloadStream(ctx, userID, fileID)
	if err != nil {
		return domain.File{}, nil, tracing.AddErrorToSpan(span, fmt.Errorf("s3 download: %w", err))
	}

	return file, body, nil
}
