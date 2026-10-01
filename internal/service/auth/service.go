package auth

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/crypto/bcrypt"

	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/jwt"
	"github.com/800-lbs/smart-notes/internal/tracing"
)

type Storage interface {
	GetByUsername(ctx context.Context, username string) (domain.User, error)
	CreateUser(ctx context.Context, user domain.User) error
}

type Service struct {
	jwtManager *jwt.Manager
	storage    Storage
}

func New(jwtManager *jwt.Manager, storage Storage) *Service {
	return &Service{jwtManager: jwtManager, storage: storage}
}

func (s *Service) Login(ctx context.Context, username, password string) (string, error) {
	ctx, span := otel.Tracer("auth.Service").Start(
		ctx,
		"Login",
		trace.WithAttributes(attribute.String("username", username)),
	)
	defer span.End()

	user, err := s.storage.GetByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return "", tracing.AddErrorToSpan(span, domain.ErrInvalidCredentials)
		}

		return "", tracing.AddErrorToSpan(span, fmt.Errorf("storage.GetByUsername %w", err))
	}

	if err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return "", tracing.AddErrorToSpan(span, domain.ErrInvalidCredentials)
	}

	token, err := s.jwtManager.GenerateToken(user)
	if err != nil {
		return "", tracing.AddErrorToSpan(span, fmt.Errorf("generate token: %w", err))
	}

	return token, nil
}

func (s *Service) Registration(ctx context.Context, username, email, password string) error {
	ctx, span := otel.Tracer("auth.Service").Start(
		ctx,
		"Registration",
		trace.WithAttributes(attribute.String("username", username)),
	)
	defer span.End()

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("bcrypt.GenerateFromPassword: %w", err))
	}

	userID := uuid.NewV7()
	span.SetAttributes(attribute.Stringer("userID", userID))

	err = s.storage.CreateUser(ctx, domain.User{
		ID:        userID,
		Username:  username,
		Email:     email,
		Password:  string(passwordHash),
		Role:      domain.RoleUser,
		CreatedAt: time.Now(),
	})
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("storage.CreateUser: %w", err))
	}

	return nil
}
