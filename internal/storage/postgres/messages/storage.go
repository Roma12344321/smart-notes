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

func (s *Storage) CreateMessage(ctx context.Context, msg domain.AgentMessage) error {
	ctx, span := otel.Tracer("messages.Storage").Start(
		ctx,
		"CreateMessage",
		trace.WithAttributes(
			attribute.Stringer("messageID", msg.ID),
			attribute.Stringer("chatUserID", msg.ChatUserID),
		),
	)
	defer span.End()

	const query = `
		INSERT INTO messages (id, user_id, chat_user_id, text, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)`

	_, err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).Exec(
		ctx, query, msg.ID, msg.UserID, msg.ChatUserID, msg.Text, msg.CreatedAt, msg.UpdatedAt)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("storage.CreateMessage: %w", err))
	}

	return nil
}

func (s *Storage) ListMessages(ctx context.Context, chatUserID uuid.UUID) ([]domain.AgentMessage, error) {
	ctx, span := otel.Tracer("messages.Storage").Start(
		ctx,
		"ListMessages",
		trace.WithAttributes(attribute.Stringer("chatUserID", chatUserID)),
	)
	defer span.End()

	const query = `
		SELECT id, user_id, chat_user_id, text, created_at, updated_at
		FROM messages
		WHERE chat_user_id = $1 AND deleted_at IS NULL
		ORDER BY created_at`

	rows, err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).Query(ctx, query, chatUserID)
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("storage.ListMessages: %w", err))
	}

	messages, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.AgentMessage, error) {
		var msg domain.AgentMessage
		err := row.Scan(&msg.ID, &msg.UserID, &msg.ChatUserID, &msg.Text, &msg.CreatedAt, &msg.UpdatedAt)
		if err != nil {
			return msg, fmt.Errorf("scan message: %w", err)
		}

		return msg, nil
	})
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("storage.ListMessages collect: %w", err))
	}

	return messages, nil
}
