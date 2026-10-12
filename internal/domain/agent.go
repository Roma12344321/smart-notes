package domain

import (
	"time"
	"uuid"
)

type AgentMessage struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	ChatUserID uuid.UUID
	Text       string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}
