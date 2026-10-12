package domain

import (
	"time"
	"uuid"
)

type AgentMessage struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	IsBot     bool
	Text      string
	CreatedAt time.Time
	UpdatedAt time.Time
}
