package graphs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"uuid"

	"github.com/800-lbs/smart-notes/internal/domain"
	"github.com/800-lbs/smart-notes/internal/service/graphs/mocks"
)

func runThroughTx(txManager *mocks.MockTxManager) {
	txManager.EXPECT().
		Do(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, process func(ctx context.Context) error) error {
			return process(ctx)
		})
}

func TestIngested(t *testing.T) {
	t.Parallel()

	userID := uuid.NewV7()
	noteID := uuid.NewV7()
	event := domain.NoteGraphIngested{NoteID: noteID, UserID: userID}

	t.Run("saves and publishes", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		storage := mocks.NewMockStorage(ctrl)
		client := mocks.NewMockClient(ctrl)
		txManager := mocks.NewMockTxManager(ctrl)

		runThroughTx(txManager)
		storage.EXPECT().ReplaceNoteLabels(gomock.Any(), userID, noteID, event.Note.Entities).Return(nil)
		storage.EXPECT().UpsertEntities(gomock.Any(), userID, event.GraphDelta.Entities).Return(nil)
		storage.EXPECT().UpsertFacts(gomock.Any(), userID, event.GraphDelta.Facts).Return(nil)
		storage.EXPECT().SetGraphStatus(gomock.Any(), userID, noteID, domain.GraphStatusProcessed).Return(nil)
		published := make(chan struct{})
		client.EXPECT().Publish(gomock.Any(), "graph:"+userID.String(), gomock.Any()).
			DoAndReturn(func(context.Context, string, any) error {
				close(published)
				return nil
			})

		svc := New(zerolog.Nop(), storage, client, txManager)
		require.NoError(t, svc.Ingested(context.Background(), event))
		select {
		case <-published:
		case <-time.After(time.Second):
			t.Fatal("publish was not called")
		}
	})

	t.Run("storage error aborts", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		storage := mocks.NewMockStorage(ctrl)
		client := mocks.NewMockClient(ctrl)
		txManager := mocks.NewMockTxManager(ctrl)

		runThroughTx(txManager)
		storage.EXPECT().ReplaceNoteLabels(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
			Return(errors.New("db down"))

		svc := New(zerolog.Nop(), storage, client, txManager)
		require.Error(t, svc.Ingested(context.Background(), event))
	})

	t.Run("publish error does not fail", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		storage := mocks.NewMockStorage(ctrl)
		client := mocks.NewMockClient(ctrl)
		txManager := mocks.NewMockTxManager(ctrl)

		runThroughTx(txManager)
		storage.EXPECT().ReplaceNoteLabels(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
		storage.EXPECT().UpsertEntities(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
		storage.EXPECT().UpsertFacts(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
		storage.EXPECT().SetGraphStatus(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
		published := make(chan struct{})
		client.EXPECT().Publish(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(context.Context, string, any) error {
				close(published)
				return errors.New("centrifugo down")
			})

		svc := New(zerolog.Nop(), storage, client, txManager)
		require.NoError(t, svc.Ingested(context.Background(), event))
		select {
		case <-published:
		case <-time.After(time.Second):
			t.Fatal("publish was not called")
		}
	})
}

func TestFailed(t *testing.T) {
	t.Parallel()

	userID := uuid.NewV7()
	noteID := uuid.NewV7()
	event := domain.NoteGraphFailed{NoteID: noteID, UserID: userID, ErrorType: "APIConnectionError", Reason: "timeout"}

	t.Run("marks failed and publishes", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		storage := mocks.NewMockStorage(ctrl)
		client := mocks.NewMockClient(ctrl)
		txManager := mocks.NewMockTxManager(ctrl)

		runThroughTx(txManager)
		storage.EXPECT().SetGraphStatus(gomock.Any(), userID, noteID, domain.GraphStatusFailed).Return(nil)
		published := make(chan struct{})
		client.EXPECT().Publish(gomock.Any(), "notifications:"+userID.String(), gomock.Any()).
			DoAndReturn(func(context.Context, string, any) error {
				close(published)
				return nil
			})

		svc := New(zerolog.Nop(), storage, client, txManager)
		require.NoError(t, svc.Failed(context.Background(), event))
		select {
		case <-published:
		case <-time.After(time.Second):
			t.Fatal("publish was not called")
		}
	})

	t.Run("publish error does not fail", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		storage := mocks.NewMockStorage(ctrl)
		client := mocks.NewMockClient(ctrl)
		txManager := mocks.NewMockTxManager(ctrl)

		runThroughTx(txManager)
		storage.EXPECT().SetGraphStatus(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
		published := make(chan struct{})
		client.EXPECT().Publish(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(context.Context, string, any) error {
				close(published)
				return errors.New("centrifugo down")
			})

		svc := New(zerolog.Nop(), storage, client, txManager)
		require.NoError(t, svc.Failed(context.Background(), event))
		select {
		case <-published:
		case <-time.After(time.Second):
			t.Fatal("publish was not called")
		}
	})
}
