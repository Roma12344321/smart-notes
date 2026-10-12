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
	// Sources — id заметок, из которых взяты факты ответа (бот)
	Sources   []uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
}
