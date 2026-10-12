package domain

import (
	"errors"
	"time"
	"uuid"
)

var ErrNoteNotFound = errors.New("note not found")

type NoteFile struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Mime string    `json:"mime"`
	Size int64     `json:"size"`
}

type Note struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	Name        string
	Text        string
	FileIDs     []uuid.UUID
	Files       []NoteFile
	Labels      []NoteEntity
	GraphStatus GraphStatus
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
