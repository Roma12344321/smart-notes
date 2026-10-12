package agent

import (
	"context"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/800-lbs/smart-notes/internal/clients/graphiti"
	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/tracing"
)

const factsLimit = 10

type Storage interface {
	CreateMessage(ctx context.Context, msg domain.AgentMessage) error
	ListMessages(ctx context.Context, userID uuid.UUID) ([]domain.AgentMessage, error)
}

type GraphSearch interface {
	Search(ctx context.Context, userID, query string, limit int) ([]graphiti.Fact, error)
}

type TxManager interface {
	Do(ctx context.Context, process func(ctx context.Context) error) error
}

type Service struct {
	logger    zerolog.Logger
	storage   Storage
	search    GraphSearch
	txManager TxManager
}

func New(logger zerolog.Logger, storage Storage, search GraphSearch, txManager TxManager) *Service {
	return &Service{
		logger:    logger.With().Str("module", "agent.Service").Logger(),
		storage:   storage,
		search:    search,
		txManager: txManager,
	}
}

func (s *Service) Chat(ctx context.Context, userID uuid.UUID, text string) ([]domain.AgentMessage, error) {
	ctx, span := otel.Tracer("agent.Service").Start(
		ctx,
		"Chat",
		trace.WithAttributes(attribute.Stringer("userID", userID)),
	)
	defer span.End()

	now := time.Now().UTC()
	userMsg := domain.AgentMessage{
		ID: uuid.NewV7(), UserID: userID,
		Text: text, CreatedAt: now, UpdatedAt: now,
	}

	facts, err := s.search.Search(ctx, userID.String(), text, factsLimit)
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("graph search: %w", err))
	}

	botMsg := domain.AgentMessage{
		ID: uuid.NewV7(), UserID: userID, IsBot: true,
		Text: answer(text, facts), Sources: factSources(facts), CreatedAt: time.Now().UTC(),
	}
	botMsg.UpdatedAt = botMsg.CreatedAt

	err = s.txManager.Do(ctx, func(ctx context.Context) error {
		if err := s.storage.CreateMessage(ctx, userMsg); err != nil {
			return fmt.Errorf("save user message: %w", err)
		}
		if err := s.storage.CreateMessage(ctx, botMsg); err != nil {
			return fmt.Errorf("save bot message: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, err)
	}

	return []domain.AgentMessage{userMsg, botMsg}, nil
}

func (s *Service) Messages(ctx context.Context, userID uuid.UUID) ([]domain.AgentMessage, error) {
	ctx, span := otel.Tracer("agent.Service").Start(
		ctx,
		"Messages",
		trace.WithAttributes(attribute.Stringer("userID", userID)),
	)
	defer span.End()

	messages, err := s.storage.ListMessages(ctx, userID)
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("list messages: %w", err))
	}

	return messages, nil
}

// factSources — дедуплицированный список заметок-источников фактов ответа.
func factSources(facts []graphiti.Fact) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{})
	out := make([]uuid.UUID, 0, len(facts))
	for _, f := range facts {
		for _, raw := range f.NoteIDs {
			id, err := uuid.Parse(raw)
			if err != nil {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}

	return out
}

func answer(_ string, facts []graphiti.Fact) string {
	if len(facts) == 0 {
		return "Пока ничего не знаю об этом. Расскажи мне больше — я запомню."
	}

	lines := make([]string, 0, len(facts)+1)
	lines = append(lines, "Вот что я знаю:")
	for _, f := range facts {
		lines = append(lines, "— "+f.Fact)
	}

	return strings.Join(lines, "\n")
}
