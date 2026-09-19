package conversations

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Roma12344321/smart-notes/internal/domain"
)

type Service struct {
	storage Storage
}

func New(storage Storage) *Service {
	return &Service{storage: storage}
}

type Storage interface {
	CreateConversation(ctx context.Context, conversation domain.Conversation) error
}

func (s *Service) CreateConversation(ctx context.Context, conversation domain.Conversation) error {
	conversation.ID = uuid.NewV7()
	if err := s.storage.CreateConversation(ctx, conversation); err != nil {
		return fmt.Errorf("create conversation: %w", err)
	}

	return nil
}
