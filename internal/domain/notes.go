package domain

import (
	"time"
	"uuid"
)

type Note struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Name      string
	Text      string
	FileIDs   []uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
}
