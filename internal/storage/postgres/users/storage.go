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
	"uuid"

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

//nolint:lll
func (s *Storage) GetByUsername(ctx context.Context, username string) (domain.User, error) {
	ctx, span := otel.Tracer("users.Storage").Start(
		ctx,
		"GetByUsername",
		trace.WithAttributes(attribute.String("username", username)),
	)
	defer span.End()

	var user domain.User

	err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).
		QueryRow(ctx, "SELECT id, username, email, password, role, created_at FROM users WHERE username = $1 AND deleted_at IS NULL", username).
		Scan(&user.ID, &user.Username, &user.Email, &user.Password, &user.Role, &user.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, domain.ErrUserNotFound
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

	err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).
		QueryRow(ctx, "SELECT u.id, u.username, u.email, u.password, u.role, u.created_at FROM users u JOIN oauth_connections c ON c.user_id = u.id WHERE c.provider = $1 AND c.provider_user_id = $2 AND u.deleted_at IS NULL", provider, providerUserID).
		Scan(&user.ID, &user.Username, &user.Email, &user.Password, &user.Role, &user.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, domain.ErrUserNotFound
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

	cmd, err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).
		Exec(ctx, "INSERT INTO users(id ,username, email, password, role, created_at) VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT DO NOTHING",
			user.ID, user.Username, user.Email, user.Password, user.Role, user.CreatedAt)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("CreateUser: %w", err))
	}

	if cmd.RowsAffected() == 0 {
		return domain.ErrUserAlreadyExists
	}

	return nil
}

// UpdateUsername переименовывает пользователя (например, tg_<id> ->
// настоящее имя, когда оно стало известно). Конфликт имён отдаём наверх.
func (s *Storage) UpdateUsername(ctx context.Context, userID uuid.UUID, username string) error {
	ctx, span := otel.Tracer("users.Storage").Start(ctx, "UpdateUsername")
	defer span.End()

	tag, err := s.connManager.GetConn().Exec(ctx,
		`UPDATE users SET username = $1 WHERE id = $2`, username, userID)
	if err != nil {
		return fmt.Errorf("update username: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrUserNotFound
	}
	return nil
}

// FindOAuthlessByUsername ищет пользователя с точным именем, у которого
// нет ни одной oauth-связки (легаси-аккаунт до включения Telegram-входа).
func (s *Storage) FindOAuthlessByUsername(ctx context.Context, username string) (*domain.User, error) {
	ctx, span := otel.Tracer("users.Storage").Start(ctx, "FindOAuthlessByUsername")
	defer span.End()

	rows := s.connManager.GetConn().QueryRow(ctx,
		`SELECT u.id, u.username, u.role, u.created_at
		 FROM users u
		 WHERE u.username = $1
		   AND NOT EXISTS (SELECT 1 FROM oauth_connections c WHERE c.user_id = u.id)`,
		username)

	var user domain.User
	if err := rows.Scan(&user.ID, &user.Username, &user.Role, &user.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("find oauth-less by username: %w", err)
	}
	return &user, nil
}
