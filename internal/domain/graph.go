package domain

import (
	"time"
	"uuid"
)

type GraphStatus string

const (
	GraphStatusPending   GraphStatus = "pending"
	GraphStatusProcessed GraphStatus = "processed"
	GraphStatusFailed    GraphStatus = "failed"
)

type NoteEntity struct {
	Name    string
	Summary string
}

type NoteFact struct {
	UUID uuid.UUID
	Fact string
}

type GraphEntity struct {
	UUID    uuid.UUID
	Name    string
	Summary string
}

type GraphFact struct {
	UUID      uuid.UUID
	Source    uuid.UUID
	Target    uuid.UUID
	Name      string
	Fact      string
	ExpiredAt *time.Time
	InvalidAt *time.Time
}

type NoteGraphIngested struct {
	NoteID uuid.UUID
	UserID uuid.UUID
	// SuggestedTitle — заголовок от graphiti для заметки без названия
	// (nil = заметка пришла с настоящим именем)
	SuggestedTitle *string
	Note           struct {
		Entities []NoteEntity
		Facts    []NoteFact
	}
	GraphDelta struct {
		Entities []GraphEntity
		Facts    []GraphFact
	}
}

type NoteGraphDeleted struct {
	NoteID          uuid.UUID
	UserID          uuid.UUID
	RemovedEntities []uuid.UUID
	RemovedFacts    []uuid.UUID
}

type NoteGraphFailed struct {
	NoteID    uuid.UUID
	UserID    uuid.UUID
	ErrorType string
	Reason    string
}
