package oauthconnections

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	txmanager "github.com/800-lbs/smart-notes/internal/storage/tx-manager"
	"github.com/800-lbs/smart-notes/internal/tracing"
)

type ConnManager interface {
	GetConn() *pgxpool.Pool
}

type Connection struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	Provider       string
	ProviderUserID string
	AccessToken    *string
	RefreshToken   *string
	CreatedAt      time.Time
}

type Storage struct {
	connManager ConnManager
}

func New(connManager ConnManager) *Storage {
	return &Storage{connManager: connManager}
}

type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (s *Storage) querier(ctx context.Context) querier {
	if tx, ok := txmanager.FromContext(ctx); ok {
		return tx
	}

	return s.connManager.GetConn()
}

//nolint:lll
func (s *Storage) CreateConnection(ctx context.Context, connection Connection) error {
	ctx, span := otel.Tracer("oauthconnections.Storage").Start(
		ctx,
		"CreateConnection",
		trace.WithAttributes(attribute.Stringer("userID", connection.UserID)),
		trace.WithAttributes(attribute.String("provider", connection.Provider)),
	)
	defer span.End()

	_, err := s.querier(ctx).
		Exec(ctx, "INSERT INTO oauth_connections(id, user_id, provider, provider_user_id, access_token, refresh_token, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7)",
			connection.ID, connection.UserID, connection.Provider, connection.ProviderUserID, connection.AccessToken, connection.RefreshToken, connection.CreatedAt)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("CreateConnection: %w", err))
	}

	return nil
}
