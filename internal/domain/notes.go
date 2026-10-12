package domain

import (
	"errors"
	"time"
	"uuid"
)

var ErrNoteNotFound = errors.New("note not found")

type Note struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	Name        string
	Text        string
	FileIDs     []uuid.UUID
	Labels      []NoteEntity
	GraphStatus GraphStatus
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
