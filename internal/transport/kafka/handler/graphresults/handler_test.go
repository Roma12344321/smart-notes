package graphresults

import (
	"context"
	"errors"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"uuid"

	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/transport/kafka/handler/graphresults/mocks"
)

func TestIngestedHandler_Handle(t *testing.T) {
	t.Parallel()

	event := domain.NoteGraphIngested{NoteID: uuid.NewV7(), UserID: uuid.NewV7()}

	t.Run("delegates to service", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		service := mocks.NewMockService(ctrl)

		service.EXPECT().HandleIngested(gomock.Any(), event).Return(nil)

		handler := NewIngestedHandler(service, zerolog.Nop())
		require.NoError(t, handler.Handle(context.Background(), event))
	})

	t.Run("returns service error", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		service := mocks.NewMockService(ctrl)

		service.EXPECT().HandleIngested(gomock.Any(), event).Return(errors.New("service error"))

		handler := NewIngestedHandler(service, zerolog.Nop())
		require.Error(t, handler.Handle(context.Background(), event))
	})
}

func TestFailedHandler_Handle(t *testing.T) {
	t.Parallel()

	event := domain.NoteGraphFailed{NoteID: uuid.NewV7(), UserID: uuid.NewV7()}

	t.Run("delegates to service", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		service := mocks.NewMockService(ctrl)

		service.EXPECT().HandleFailed(gomock.Any(), event).Return(nil)

		handler := NewFailedHandler(service, zerolog.Nop())
		require.NoError(t, handler.Handle(context.Background(), event))
	})

	t.Run("returns service error", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		service := mocks.NewMockService(ctrl)

		service.EXPECT().HandleFailed(gomock.Any(), event).Return(errors.New("service error"))

		handler := NewFailedHandler(service, zerolog.Nop())
		require.Error(t, handler.Handle(context.Background(), event))
	})
}
