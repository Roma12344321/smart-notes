package users

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/800-lbs/smart-notes/internal/domain"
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

//nolint:lll
func (s *Storage) GetByUsername(ctx context.Context, username string) (domain.User, error) {
	ctx, span := otel.Tracer("users.Storage").Start(
		ctx,
		"GetByUsername",
		trace.WithAttributes(attribute.String("username", username)),
	)
	defer span.End()

	var user domain.User

	err := s.connManager.GetConn().
		QueryRow(ctx, "SELECT id, username, email, password_hash, role, created_at FROM users WHERE username = $1 AND deleted_at IS NULL", username).
		Scan(&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.Role, &user.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, tracing.AddErrorToSpan(span, domain.ErrUserNotFound)
		}

		return domain.User{}, tracing.AddErrorToSpan(span, fmt.Errorf("GetByUsername: %w", err))
	}

	return user, nil
}

//nolint:lll
func (s *Storage) GetUserByOAuth(ctx context.Context, provider, providerUserID string) (domain.User, error) {
	ctx, span := otel.Tracer("users.Storage").Start(
		ctx,
		"GetUserByOAuth",
		trace.WithAttributes(attribute.String("provider", provider)),
	)
	defer span.End()

	var user domain.User

	err := s.connManager.GetConn().
		QueryRow(ctx, "SELECT u.id, u.username, u.email, u.password_hash, u.role, u.created_at FROM users u JOIN oauth_connections c ON c.user_id = u.id WHERE c.provider = $1 AND c.provider_user_id = $2 AND u.deleted_at IS NULL", provider, providerUserID).
		Scan(&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.Role, &user.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, tracing.AddErrorToSpan(span, domain.ErrUserNotFound)
		}

		return domain.User{}, tracing.AddErrorToSpan(span, fmt.Errorf("GetUserByOAuth: %w", err))
	}

	return user, nil
}

//nolint:lll
func (s *Storage) CreateUser(ctx context.Context, user domain.User) error {
	ctx, span := otel.Tracer("users.Storage").Start(
		ctx,
		"CreateUser",
		trace.WithAttributes(attribute.Stringer("userID", user.ID)),
		trace.WithAttributes(attribute.String("username", user.Username)),
		trace.WithAttributes(attribute.String("role", string(user.Role))),
	)
	defer span.End()

	cmd, err := s.connManager.GetConn().
		Exec(ctx, "INSERT INTO users(id ,username, email, password_hash, role, created_at) VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT DO NOTHING",
			user.ID, user.Username, user.Email, user.PasswordHash, user.Role, user.CreatedAt)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("CreateUser: %w", err))
	}

	if cmd.RowsAffected() == 0 {
		return tracing.AddErrorToSpan(span, domain.ErrUserAlreadyExists)
	}

	return nil
}

//nolint:lll
func (s *Storage) CreateUserWithOAuthConnection(ctx context.Context, user domain.User, connection domain.OAuthConnection) error {
	ctx, span := otel.Tracer("users.Storage").Start(
		ctx,
		"CreateUserWithOAuthConnection",
		trace.WithAttributes(attribute.Stringer("userID", user.ID)),
		trace.WithAttributes(attribute.String("provider", connection.Provider)),
	)
	defer span.End()

	tx, err := s.connManager.GetConn().Begin(ctx)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("begin: %w", err))
	}

	defer func() { _ = tx.Rollback(ctx) }()

	cmd, err := tx.Exec(ctx, "INSERT INTO users(id ,username, email, password_hash, role, created_at) VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT DO NOTHING",
		user.ID, user.Username, user.Email, user.PasswordHash, user.Role, user.CreatedAt)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("insert user: %w", err))
	}

	if cmd.RowsAffected() == 0 {
		return tracing.AddErrorToSpan(span, domain.ErrUserAlreadyExists)
	}

	_, err = tx.Exec(ctx, "INSERT INTO oauth_connections(id, user_id, provider, provider_user_id, access_token, refresh_token, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7)",
		connection.ID, connection.UserID, connection.Provider, connection.ProviderUserID, connection.AccessToken, connection.RefreshToken, connection.CreatedAt)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("insert oauth connection: %w", err))
	}

	if err = tx.Commit(ctx); err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("commit: %w", err))
	}

	return nil
}
