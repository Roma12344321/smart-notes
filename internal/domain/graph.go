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
	Name    string `json:"name"`
	Summary string `json:"summary"`
}

type NoteFact struct {
	UUID string `json:"uuid"`
	Fact string `json:"fact"`
}

type GraphEntity struct {
	UUID    uuid.UUID `json:"uuid"`
	Name    string    `json:"name"`
	Summary string    `json:"summary"`
}

type GraphFact struct {
	UUID      uuid.UUID  `json:"uuid"`
	Source    uuid.UUID  `json:"source"`
	Target    uuid.UUID  `json:"target"`
	Name      string     `json:"name"`
	Fact      string     `json:"fact"`
	ExpiredAt *time.Time `json:"expiredAt"`
	InvalidAt *time.Time `json:"invalidAt"`
}

type NoteGraphIngested struct {
	NoteID uuid.UUID `json:"noteID"`
	UserID uuid.UUID `json:"userID"`
	Note   struct {
		Entities []NoteEntity `json:"entities"`
		Facts    []NoteFact   `json:"facts"`
	} `json:"note"`
	GraphDelta struct {
		Entities []GraphEntity `json:"entities"`
		Facts    []GraphFact   `json:"facts"`
	} `json:"graphDelta"`
}

type NoteGraphFailed struct {
	NoteID    uuid.UUID `json:"noteID"`
	UserID    uuid.UUID `json:"userID"`
	ErrorType string    `json:"errorType"`
	Reason    string    `json:"reason"`
}
