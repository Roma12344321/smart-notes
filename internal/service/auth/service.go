package auth

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"
	"uuid"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/crypto/bcrypt"

	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/jwt"
	"github.com/800-lbs/smart-notes/internal/telegram"
	"github.com/800-lbs/smart-notes/internal/tracing"
)

type Storage interface {
	GetByUsername(ctx context.Context, username string) (domain.User, error)
	GetUserByOAuth(ctx context.Context, provider, providerUserID string) (domain.User, error)
	CreateUser(ctx context.Context, user domain.User) error
	CreateUserWithOAuthConnection(ctx context.Context, user domain.User, connection domain.OAuthConnection) error
}

type Service struct {
	jwtManager *jwt.Manager
	storage    Storage
	botToken   string
	maxAge     time.Duration
}

func New(jwtManager *jwt.Manager, storage Storage, botToken string, maxAge time.Duration) *Service {
	return &Service{jwtManager: jwtManager, storage: storage, botToken: botToken, maxAge: maxAge}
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

	if user.PasswordHash == nil {
		return "", tracing.AddErrorToSpan(span, domain.ErrInvalidCredentials)
	}

	if err = bcrypt.CompareHashAndPassword([]byte(*user.PasswordHash), []byte(password)); err != nil {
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

	hash := string(passwordHash)

	err = s.storage.CreateUser(ctx, domain.User{
		ID:           userID,
		Username:     username,
		Email:        &email,
		PasswordHash: &hash,
		Role:         domain.RoleUser,
		CreatedAt:    time.Now(),
	})
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("storage.CreateUser: %w", err))
	}

	return nil
}

// LoginByTelegram выполняет вход по initData: подпись → поиск по oauth → создание юзера → JWT.
//
//nolint:lll
func (s *Service) LoginByTelegram(ctx context.Context, initData string) (string, domain.User, *domain.TelegramUser, error) {
	ctx, span := otel.Tracer("auth.Service").Start(ctx, "LoginByTelegram")
	defer span.End()

	tgUser, err := telegram.VerifyInitData(initData, s.botToken, s.maxAge)
	if err != nil {
		return "", domain.User{}, nil, tracing.AddErrorToSpan(span, fmt.Errorf("verify initData: %w", err))
	}

	providerUserID := strconv.FormatInt(tgUser.ID, 10)

	user, err := s.storage.GetUserByOAuth(ctx, domain.ProviderTelegram, providerUserID)
	if err == nil {
		return s.generateToken(span, user, tgUser)
	}

	if !errors.Is(err, domain.ErrUserNotFound) {
		return "", domain.User{}, nil, tracing.AddErrorToSpan(span, fmt.Errorf("storage.GetUserByOAuth %w", err))
	}

	username := tgUser.Username
	if username == "" {
		username = fmt.Sprintf("tg_%d", tgUser.ID)
	}

	user = domain.User{
		ID:        uuid.NewV7(),
		Username:  username,
		Role:      domain.RoleUser,
		CreatedAt: time.Now(),
	}
	span.SetAttributes(attribute.Stringer("userID", user.ID))

	connection := domain.OAuthConnection{
		ID:             uuid.NewV7(),
		UserID:         user.ID,
		Provider:       domain.ProviderTelegram,
		ProviderUserID: providerUserID,
		CreatedAt:      time.Now(),
	}

	err = s.storage.CreateUserWithOAuthConnection(ctx, user, connection)
	if errors.Is(err, domain.ErrUserAlreadyExists) && tgUser.Username != "" {
		// username занят — фолбэк на tg_<id>
		user.Username = fmt.Sprintf("tg_%d", tgUser.ID)
		err = s.storage.CreateUserWithOAuthConnection(ctx, user, connection)
	}

	if err != nil {
		return "", domain.User{}, nil, tracing.AddErrorToSpan(span, fmt.Errorf("storage.CreateUserWithOAuthConnection %w", err))
	}

	return s.generateToken(span, user, tgUser)
}

//nolint:lll
func (s *Service) generateToken(span trace.Span, user domain.User, tgUser *domain.TelegramUser) (string, domain.User, *domain.TelegramUser, error) {
	token, err := s.jwtManager.GenerateToken(user)
	if err != nil {
		return "", domain.User{}, nil, tracing.AddErrorToSpan(span, fmt.Errorf("generate token: %w", err))
	}

	return token, user, tgUser, nil
}
