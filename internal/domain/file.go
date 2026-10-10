package domain

import (
	"time"
	"uuid"
)

type FileStatus string

const (
	FileStatusPending  FileStatus = "pending"
	FileStatusAttached FileStatus = "attached"
	FileStatusDeleted  FileStatus = "deleted"
)

type File struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	NoteID    *uuid.UUID
	FileName  string
	SizeBytes int64
	MimeType  string
	Status    FileStatus
	CreatedAt time.Time
}
