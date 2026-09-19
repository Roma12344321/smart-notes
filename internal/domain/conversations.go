package domain

import (
	"time"
	"uuid"
)

type Conversation struct {
	ID                  uuid.UUID
	UserID              uuid.UUID
	Name                string
	LastMessage         *string
	LastMessageUserID   *uuid.UUID
	LastMessageUsername *string
	UnreadCount         int
	CreatorID           uuid.UUID
	CreatorUsername     string
	CreatedAt           time.Time
}
