package graphresults

import (
	"context"
	"fmt"
	"uuid"

	"github.com/rs/zerolog"
)

//go:generate mockgen -source=./handler.go -destination=./mocks/mocks.go -package mocks

type Publisher interface {
	Publish(ctx context.Context, channel string, data any) error
}

type IngestedHandler struct {
	publisher Publisher
	logger    zerolog.Logger
}

func NewIngestedHandler(publisher Publisher, logger zerolog.Logger) *IngestedHandler {
	return &IngestedHandler{
		publisher: publisher,
		logger:    logger.With().Str("module", "graph-results-ingested-handler").Logger(),
	}
}

func (h *IngestedHandler) Handle(ctx context.Context, event noteGraphIngested) error {
	channel := userChannel(namespaceGraph, event.UserID)

	err := h.publisher.Publish(ctx, channel, envelope[noteGraphIngested]{
		Type: eventTypeIngested,
		Data: event,
	})
	if err != nil {
		return fmt.Errorf("publish ingested event to centrifugo: %w", err)
	}

	h.logger.Debug().
		Str("noteID", event.NoteID.String()).
		Str("userID", event.UserID.String()).
		Str("channel", channel).
		Msg("graph ingested event published")

	return nil
}

type FailedHandler struct {
	publisher Publisher
	logger    zerolog.Logger
}

func NewFailedHandler(publisher Publisher, logger zerolog.Logger) *FailedHandler {
	return &FailedHandler{
		publisher: publisher,
		logger:    logger.With().Str("module", "graph-results-failed-handler").Logger(),
	}
}

func (h *FailedHandler) Handle(ctx context.Context, event noteGraphFailed) error {
	channel := userChannel(namespaceNotifications, event.UserID)

	err := h.publisher.Publish(ctx, channel, envelope[noteGraphFailed]{
		Type: eventTypeFailed,
		Data: event,
	})
	if err != nil {
		return fmt.Errorf("publish failed event to centrifugo: %w", err)
	}

	h.logger.Debug().
		Str("noteID", event.NoteID.String()).
		Str("userID", event.UserID.String()).
		Str("channel", channel).
		Str("errorType", event.ErrorType).
		Msg("graph failed event published")

	return nil
}

func userChannel(namespace string, userID uuid.UUID) string {
	return namespace + ":" + userID.String()
}
