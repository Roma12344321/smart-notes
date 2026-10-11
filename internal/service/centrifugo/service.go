package centrifugo

import (
	"context"
	"time"
	"uuid"

	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	cfClient "github.com/800-lbs/smart-notes/internal/clients/centrifugo"
	"github.com/800-lbs/smart-notes/internal/tracing"
)

type Service struct {
	logger      zerolog.Logger
	tokenSecret string
	tokenTTL    time.Duration
}

func New(logger zerolog.Logger, tokenSecret string, tokenTTL time.Duration) *Service {
	return &Service{
		logger:      logger.With().Str("module", "centrifugo.Service").Logger(),
		tokenSecret: tokenSecret,
		tokenTTL:    tokenTTL,
	}
}

func (s *Service) Token(ctx context.Context, userID uuid.UUID) (string, error) {
	_, span := otel.Tracer("centrifugo.Service").Start(
		ctx,
		"Token",
		trace.WithAttributes(attribute.Stringer("userID", userID)),
	)
	defer span.End()

	token, err := cfClient.GenerateToken(s.tokenSecret, userID, s.tokenTTL)
	if err != nil {
		return "", tracing.AddErrorToSpan(span, err)
	}

	return token, nil
}
