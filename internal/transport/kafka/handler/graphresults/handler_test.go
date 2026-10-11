package graphresults

import (
	"context"
	"errors"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"uuid"

	"github.com/800-lbs/smart-notes/internal/transport/kafka/handler/graphresults/mocks"
)

func TestIngestedHandler_Handle(t *testing.T) {
	t.Parallel()

	userID := uuid.NewV7()
	noteID := uuid.NewV7()
	event := noteGraphIngested{NoteID: noteID, UserID: userID}

	t.Run("publishes to user graph channel", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		publisher := mocks.NewMockPublisher(ctrl)

		publisher.EXPECT().
			Publish(gomock.Any(), "graph:"+userID.String(), gomock.Any()).
			DoAndReturn(func(_ context.Context, _ string, data any) error {
				env, ok := data.(envelope[noteGraphIngested])
				require.True(t, ok)
				require.Equal(t, eventTypeIngested, env.Type)
				require.Equal(t, noteID, env.Data.NoteID)

				return nil
			})

		handler := NewIngestedHandler(publisher, zerolog.Nop())
		require.NoError(t, handler.Handle(context.Background(), event))
	})

	t.Run("returns publish error", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		publisher := mocks.NewMockPublisher(ctrl)

		publisher.EXPECT().
			Publish(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(errors.New("centrifugo down"))

		handler := NewIngestedHandler(publisher, zerolog.Nop())
		err := handler.Handle(context.Background(), event)
		require.Error(t, err)
	})
}

func TestFailedHandler_Handle(t *testing.T) {
	t.Parallel()

	userID := uuid.NewV7()
	noteID := uuid.NewV7()
	event := noteGraphFailed{NoteID: noteID, UserID: userID, ErrorType: "APIConnectionError", Reason: "timeout"}

	t.Run("publishes to user notifications channel", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		publisher := mocks.NewMockPublisher(ctrl)

		publisher.EXPECT().
			Publish(gomock.Any(), "notifications:"+userID.String(), gomock.Any()).
			DoAndReturn(func(_ context.Context, _ string, data any) error {
				env, ok := data.(envelope[noteGraphFailed])
				require.True(t, ok)
				require.Equal(t, eventTypeFailed, env.Type)
				require.Equal(t, noteID, env.Data.NoteID)

				return nil
			})

		handler := NewFailedHandler(publisher, zerolog.Nop())
		require.NoError(t, handler.Handle(context.Background(), event))
	})

	t.Run("returns publish error", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		publisher := mocks.NewMockPublisher(ctrl)

		publisher.EXPECT().
			Publish(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(errors.New("centrifugo down"))

		handler := NewFailedHandler(publisher, zerolog.Nop())
		err := handler.Handle(context.Background(), event)
		require.Error(t, err)
	})
}
