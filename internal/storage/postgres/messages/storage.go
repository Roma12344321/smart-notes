package postgres

import (
	"context"
	"encoding/json"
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
			attribute.Bool("isBot", msg.IsBot),
		),
	)
	defer span.End()

	sourcesJSON, err := json.Marshal(msg.Sources)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("storage.CreateMessage marshal sources: %w", err))
	}

	const query = `
		INSERT INTO messages (id, user_id, is_bot, text, sources, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`

	_, err = txmanager.GetQuerier(ctx, s.connManager.GetConn()).Exec(
		ctx, query, msg.ID, msg.UserID, msg.IsBot, msg.Text, sourcesJSON, msg.CreatedAt, msg.UpdatedAt)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("storage.CreateMessage: %w", err))
	}

	return nil
}

func (s *Storage) ListMessages(ctx context.Context, userID uuid.UUID) ([]domain.AgentMessage, error) {
	ctx, span := otel.Tracer("messages.Storage").Start(
		ctx,
		"ListMessages",
		trace.WithAttributes(attribute.Stringer("userID", userID)),
	)
	defer span.End()

	const query = `
		SELECT id, user_id, is_bot, text, sources, created_at, updated_at
		FROM messages
		WHERE user_id = $1 AND deleted_at IS NULL
		ORDER BY created_at`

	rows, err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).Query(ctx, query, userID)
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("storage.ListMessages: %w", err))
	}

	messages, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.AgentMessage, error) {
		var msg domain.AgentMessage
		var sourcesJSON []byte
		err := row.Scan(&msg.ID, &msg.UserID, &msg.IsBot, &msg.Text, &sourcesJSON, &msg.CreatedAt, &msg.UpdatedAt)
		if err != nil {
			return msg, fmt.Errorf("scan message: %w", err)
		}
		if err := json.Unmarshal(sourcesJSON, &msg.Sources); err != nil {
			return msg, fmt.Errorf("unmarshal sources: %w", err)
		}

		return msg, nil
	})
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("storage.ListMessages collect: %w", err))
	}

	return messages, nil
}
