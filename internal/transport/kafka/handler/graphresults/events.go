package graphresults

import "uuid"

const (
	eventTypeIngested = "NoteGraphIngested"
	eventTypeFailed   = "NoteGraphFailed"

	namespaceGraph         = "graph"
	namespaceNotifications = "notifications"
)

type noteEntity struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
}

type noteFact struct {
	UUID string `json:"uuid"`
	Fact string `json:"fact"`
}

type deltaEntity struct {
	UUID    string `json:"uuid"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
}

type deltaFact struct {
	UUID      string  `json:"uuid"`
	Source    string  `json:"source"`
	Target    string  `json:"target"`
	Name      string  `json:"name"`
	Fact      string  `json:"fact"`
	ExpiredAt *string `json:"expiredAt"`
	InvalidAt *string `json:"invalidAt"`
}

type noteGraphIngested struct {
	NoteID uuid.UUID `json:"noteID"`
	UserID uuid.UUID `json:"userID"`
	Note   struct {
		Entities []noteEntity `json:"entities"`
		Facts    []noteFact   `json:"facts"`
	} `json:"note"`
	GraphDelta struct {
		Entities []deltaEntity `json:"entities"`
		Facts    []deltaFact   `json:"facts"`
	} `json:"graphDelta"`
}

type noteGraphFailed struct {
	NoteID    uuid.UUID `json:"noteID"`
	UserID    uuid.UUID `json:"userID"`
	ErrorType string    `json:"errorType"`
	Reason    string    `json:"reason"`
}

type envelope[T any] struct {
	Type string `json:"type"`
	Data T      `json:"data"`
}
