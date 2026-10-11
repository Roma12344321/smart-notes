package graphresults

import (
	"context"
	"fmt"

	"github.com/rs/zerolog"

	"github.com/800-lbs/smart-notes/internal/domain"
)

//go:generate mockgen -source=./handler.go -destination=./mocks/mocks.go -package mocks

type Service interface {
	HandleIngested(ctx context.Context, event domain.NoteGraphIngested) error
	HandleFailed(ctx context.Context, event domain.NoteGraphFailed) error
}

type IngestedHandler struct {
	service Service
	logger  zerolog.Logger
}

func NewIngestedHandler(service Service, logger zerolog.Logger) *IngestedHandler {
	return &IngestedHandler{
		service: service,
		logger:  logger.With().Str("module", "graph-results-ingested-handler").Logger(),
	}
}

func (h *IngestedHandler) Handle(ctx context.Context, event domain.NoteGraphIngested) error {
	if err := h.service.HandleIngested(ctx, event); err != nil {
		return fmt.Errorf("handle ingested event: %w", err)
	}

	h.logger.Debug().
		Str("noteID", event.NoteID.String()).
		Str("userID", event.UserID.String()).
		Msg("graph ingested event handled")

	return nil
}

type FailedHandler struct {
	service Service
	logger  zerolog.Logger
}

func NewFailedHandler(service Service, logger zerolog.Logger) *FailedHandler {
	return &FailedHandler{
		service: service,
		logger:  logger.With().Str("module", "graph-results-failed-handler").Logger(),
	}
}

func (h *FailedHandler) Handle(ctx context.Context, event domain.NoteGraphFailed) error {
	if err := h.service.HandleFailed(ctx, event); err != nil {
		return fmt.Errorf("handle failed event: %w", err)
	}

	h.logger.Debug().
		Str("noteID", event.NoteID.String()).
		Str("userID", event.UserID.String()).
		Str("errorType", event.ErrorType).
		Msg("graph failed event handled")

	return nil
}
