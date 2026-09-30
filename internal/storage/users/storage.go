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

func (s *Storage) GetByUsername(ctx context.Context, username string) (domain.User, error) {
	ctx, span := otel.Tracer("users.Storage").Start(
		ctx,
		"GetByUsername",
		trace.WithAttributes(attribute.String("username", username)),
	)
	defer span.End()

	var user domain.User
	err := s.connManager.GetConn().
		QueryRow(ctx, "SELECT id, username, email, password, role, created_at FROM users WHERE username = $1 AND deleted_at IS NULL", username).
		Scan(&user.ID, &user.Username, &user.Email, &user.Password, &user.Role, &user.CreatedAt)
	if err != nil {
		fmt.Println(err.Error())
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, tracing.AddErrorToSpan(span, domain.ErrUserNotFound)
		}

		return domain.User{}, tracing.AddErrorToSpan(span, fmt.Errorf("GetByUsername: %w", err))
	}

	return user, nil
}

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
		Exec(ctx, "INSERT INTO users(id ,username, email, password, role, created_at) VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT DO NOTHING",
			user.ID, user.Username, user.Email, user.Password, user.Role, user.CreatedAt)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("CreateUser: %w", err))
	}
	fmt.Println(user)

	if cmd.RowsAffected() == 0 {
		return tracing.AddErrorToSpan(span, domain.ErrUserAlreadyExists)
	}

	return nil
}
