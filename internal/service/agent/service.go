package agent

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/800-lbs/smart-notes/internal/clients/graphiti"
	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/service/events"
	"github.com/800-lbs/smart-notes/internal/tracing"
)

const contextLimit = 10

type Storage interface {
	CreateMessage(ctx context.Context, msg domain.AgentMessage) error
	ListMessages(ctx context.Context, userID uuid.UUID) ([]domain.AgentMessage, error)
}

type GraphAgent interface {
	Agent(ctx context.Context, userID, query string, limit int) (*graphiti.AgentResponse, error)
}

type TxManager interface {
	Do(ctx context.Context, process func(ctx context.Context) error) error
}

type EventRecorder interface {
	Record(ctx context.Context, userID uuid.UUID, event string, props map[string]any)
}

type Service struct {
	logger    zerolog.Logger
	storage   Storage
	agent     GraphAgent
	txManager TxManager
	events    EventRecorder
}

func New(logger zerolog.Logger, storage Storage, agent GraphAgent, txManager TxManager) *Service {
	return &Service{
		logger:    logger.With().Str("module", "agent.Service").Logger(),
		storage:   storage,
		agent:     agent,
		txManager: txManager,
	}
}

// WithEvents подключает рекордер продуктовых событий (nil = выключено).
func (s *Service) WithEvents(rec EventRecorder) *Service {
	s.events = rec

	return s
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

	// RAG-эндпоинт graphiti: поиск по графу → LLM-ответ со ссылками [n]
	started := time.Now()
	resp, err := s.agent.Agent(ctx, userID.String(), text, contextLimit)
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("graph agent: %w", err))
	}

	if s.events != nil {
		s.events.Record(ctx, userID, events.EventLLMCall, map[string]any{
			"latency_ms": time.Since(started).Milliseconds(),
			"sources":    len(resp.Sources),
		})
	}

	botMsg := domain.AgentMessage{
		ID: uuid.NewV7(), UserID: userID, IsBot: true,
		Text: resp.Answer, Sources: parseSources(resp.Sources), CreatedAt: time.Now().UTC(),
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

	if s.events != nil {
		s.events.Record(ctx, userID, events.EventAgentMessage, nil)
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

// parseSources — noteID-строки ответа graphiti → uuid (порядок сохраняем:
// это номера ссылок [n] в тексте ответа).
func parseSources(raw []string) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(raw))
	for _, s := range raw {
		id, err := uuid.Parse(s)
		if err == nil {
			out = append(out, id)
		}
	}

	return out
}
