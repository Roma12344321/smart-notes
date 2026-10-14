//go:generate mockgen -source=./service.go -destination=./mocks/mocks.go -package mocks
package auth

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"uuid"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/crypto/bcrypt"

	"github.com/800-lbs/smart-notes/internal/clients/telegram"
	"github.com/800-lbs/smart-notes/internal/config"
	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/jwt"
	"github.com/800-lbs/smart-notes/internal/service/events"
	"github.com/800-lbs/smart-notes/internal/tracing"
)

type Storage interface {
	GetByUsername(ctx context.Context, username string) (domain.User, error)
	UpdateUsername(ctx context.Context, userID uuid.UUID, username string) error
	GetUserByOAuth(ctx context.Context, provider, providerUserID string) (domain.User, error)
	CreateUser(ctx context.Context, user domain.User) error
	// FindOAuthlessByUsername — аккаунт без oauth-связок с точным именем
	// (кандидат на удочерение при первом Telegram-входе)
	FindOAuthlessByUsername(ctx context.Context, username string) (*domain.User, error)
}

type OAuthStorage interface {
	CreateConnection(ctx context.Context, connection domain.Connection) error
}

type TxManager interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

type EventRecorder interface {
	Record(ctx context.Context, userID uuid.UUID, event string, props map[string]any)
}

type Service struct {
	jwtManager       *jwt.Manager
	storage          Storage
	oauthStorage     OAuthStorage
	txManager        TxManager
	events           EventRecorder
	initDataMaxAge   time.Duration
	telegramBotToken string
}

func New(
	cfg *config.Config,
	jwtManager *jwt.Manager,
	storage Storage,
	oauthStorage OAuthStorage,
	txManager TxManager,
) *Service {
	return &Service{
		jwtManager:       jwtManager,
		storage:          storage,
		oauthStorage:     oauthStorage,
		txManager:        txManager,
		initDataMaxAge:   cfg.InitDataMaxAge,
		telegramBotToken: cfg.TelegramBotToken,
	}
}

// WithEvents подключает рекордер продуктовых событий (nil = выключено).
func (s *Service) WithEvents(rec EventRecorder) *Service {
	s.events = rec

	return s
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
		Email:     &email,
		Password:  string(passwordHash),
		Role:      domain.RoleUser,
		CreatedAt: time.Now(),
	})
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("storage.CreateUser: %w", err))
	}

	return nil
}

type TelegramLoginResult struct {
	Token        string
	User         domain.User
	TelegramUser *telegram.User
}

// LoginByTelegram выполняет вход по initData: подпись → поиск по oauth → создание юзера → JWT.
func (s *Service) LoginByTelegram(ctx context.Context, initData string) (TelegramLoginResult, error) {
	ctx, span := otel.Tracer("auth.Service").Start(ctx, "LoginByTelegram")
	defer span.End()

	tgUser, err := telegram.VerifyInitData(initData, s.telegramBotToken, s.initDataMaxAge)
	if err != nil {
		return TelegramLoginResult{}, tracing.AddErrorToSpan(span, fmt.Errorf("verify initData: %w", err))
	}

	span.SetAttributes(attribute.String("username", tgUser.Username))

	providerUserID := strconv.FormatInt(tgUser.ID, 10)

	user, err := s.storage.GetUserByOAuth(ctx, domain.ProviderTelegram, providerUserID)
	if err == nil {
		// пользователь без @username создался как tg_<id>; если Telegram
		// знает имя — дозаписываем его (конфликт имён не критичен)
		if name := displayName(tgUser); name != "" && isFallbackUsername(user.Username) {
			user.Username = name
			if err := s.storage.UpdateUsername(ctx, user.ID, name); err != nil {
				span.AddEvent("username update failed")
				// оставляем tg_<id>, вход не ломаем
			}
		}

		token, err := s.jwtManager.GenerateToken(user)
		if err != nil {
			return TelegramLoginResult{}, tracing.AddErrorToSpan(span, fmt.Errorf("generate token: %w", err))
		}

		s.record(ctx, user.ID, events.EventAppOpened, map[string]any{events.PropVia: domain.ProviderTelegram})

		return TelegramLoginResult{Token: token, User: user, TelegramUser: tgUser}, nil
	}

	if !errors.Is(err, domain.ErrUserNotFound) {
		return TelegramLoginResult{}, tracing.AddErrorToSpan(span, fmt.Errorf("storage.GetUserByOAuth %w", err))
	}

	username := displayName(tgUser)
	if username == "" {
		// крайний случай: ни @username, ни имени — стабильный идентификатор
		username = fmt.Sprintf("tg_%d", tgUser.ID)
	}

	// Удочерение: аккаунты, созданные до включения Telegram-входа, не имеют
	// oauth-связки — вход вместо создания дубликата привязывает такого
	// пользователя по точному совпадению @username (initData подписан
	// Telegram, нику можно верить).
	if tgUser.Username != "" {
		if adopted, err := s.storage.FindOAuthlessByUsername(ctx, tgUser.Username); err == nil && adopted != nil {
			connection := domain.Connection{
				UserID:         adopted.ID,
				Provider:       domain.ProviderTelegram,
				ProviderUserID: providerUserID,
				CreatedAt:      time.Now(),
			}
			if err := s.oauthStorage.CreateConnection(ctx, connection); err == nil {
				span.AddEvent("adopted oauth-less user by username")
				user = *adopted
				token, terr := s.jwtManager.GenerateToken(user)
				if terr != nil {
					return TelegramLoginResult{}, tracing.AddErrorToSpan(span, fmt.Errorf("generate token: %w", terr))
				}
				s.record(ctx, user.ID, events.EventAppOpened, map[string]any{events.PropVia: domain.ProviderTelegram})
				return TelegramLoginResult{Token: token, User: user, TelegramUser: tgUser}, nil
			}
		}
	}

	user = domain.User{
		ID:        uuid.NewV7(),
		Username:  username,
		Role:      domain.RoleUser,
		CreatedAt: time.Now(),
	}
	span.SetAttributes(attribute.Stringer("userID", user.ID))

	connection := domain.Connection{
		UserID:         user.ID,
		Provider:       domain.ProviderTelegram,
		ProviderUserID: providerUserID,
		CreatedAt:      time.Now(),
	}

	err = s.createUserWithConnection(ctx, user, connection)
	if errors.Is(err, domain.ErrUserAlreadyExists) && tgUser.Username != "" {
		user.Username = fmt.Sprintf("tg_%d", tgUser.ID)
		err = s.createUserWithConnection(ctx, user, connection)
	}

	if err != nil {
		return TelegramLoginResult{}, tracing.AddErrorToSpan(span, fmt.Errorf("create user with oauth connection %w", err))
	}

	token, err := s.jwtManager.GenerateToken(user)
	if err != nil {
		return TelegramLoginResult{}, tracing.AddErrorToSpan(span, fmt.Errorf("generate token: %w", err))
	}

	s.record(ctx, user.ID, events.EventUserRegistered, map[string]any{events.PropVia: domain.ProviderTelegram})
	s.record(ctx, user.ID, events.EventAppOpened, map[string]any{events.PropVia: domain.ProviderTelegram})

	return TelegramLoginResult{Token: token, User: user, TelegramUser: tgUser}, nil
}

// record — best-effort запись продуктового события (nil-safe).
func (s *Service) record(ctx context.Context, userID uuid.UUID, event string, props map[string]any) {
	if s.events != nil {
		s.events.Record(ctx, userID, event, props)
	}
}

func (s *Service) createUserWithConnection(ctx context.Context, user domain.User, connection domain.Connection) error {
	ctx, span := otel.Tracer("auth.Service").Start(
		ctx,
		"createUserWithConnection",
		trace.WithAttributes(attribute.Stringer("userID", user.ID)),
	)
	defer span.End()

	err := s.txManager.Do(ctx, func(ctx context.Context) error {
		if err := s.storage.CreateUser(ctx, user); err != nil {
			return fmt.Errorf("storage.CreateUser: %w", err)
		}

		if err := s.oauthStorage.CreateConnection(ctx, connection); err != nil {
			return fmt.Errorf("oauthStorage.CreateConnection: %w", err)
		}

		return nil
	})
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("txManager.Do: %w", err))
	}

	return nil
}

// displayName — человекочитаемое имя из initData: @username, затем
// «First Last». Пусто, если Telegram ничего не сообщил.
func displayName(tgUser *telegram.User) string {
	if u := strings.TrimSpace(tgUser.Username); u != "" {
		return u
	}
	name := strings.TrimSpace(tgUser.FirstName)
	if ln := strings.TrimSpace(tgUser.LastName); ln != "" {
		if name == "" {
			return ln
		}
		return name + " " + ln
	}
	return name
}

// isFallbackUsername — служебное имя вида tg_<число>.
func isFallbackUsername(username string) bool {
	if !strings.HasPrefix(username, "tg_") {
		return false
	}
	_, err := strconv.Atoi(strings.TrimPrefix(username, "tg_"))
	return err == nil
}
