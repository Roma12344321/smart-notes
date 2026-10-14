package graphresults

import (
	"time"
	"uuid"

	"github.com/800-lbs/smart-notes/internal/domain"
)

type noteEntity struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
}

type noteFact struct {
	UUID uuid.UUID `json:"uuid"`
	Fact string    `json:"fact"`
}

type deltaEntity struct {
	UUID    uuid.UUID `json:"uuid"`
	Name    string    `json:"name"`
	Summary string    `json:"summary"`
}

type deltaFact struct {
	UUID      uuid.UUID  `json:"uuid"`
	Source    uuid.UUID  `json:"source"`
	Target    uuid.UUID  `json:"target"`
	Name      string     `json:"name"`
	Fact      string     `json:"fact"`
	ExpiredAt *time.Time `json:"expiredAt"`
	InvalidAt *time.Time `json:"invalidAt"`
}

type noteGraphIngested struct {
	NoteID         uuid.UUID `json:"noteID"`
	UserID         uuid.UUID `json:"userID"`
	SuggestedTitle *string   `json:"suggestedTitle"`
	Note           struct {
		Entities []noteEntity `json:"entities"`
		Facts    []noteFact   `json:"facts"`
	} `json:"note"`
	GraphDelta struct {
		Entities []deltaEntity `json:"entities"`
		Facts    []deltaFact   `json:"facts"`
	} `json:"graphDelta"`
}

type noteGraphDeleted struct {
	NoteID          uuid.UUID   `json:"noteID"`
	UserID          uuid.UUID   `json:"userID"`
	RemovedEntities []uuid.UUID `json:"removedEntities"`
	RemovedFacts    []uuid.UUID `json:"removedFacts"`
}

func (e noteGraphDeleted) toDomain() domain.NoteGraphDeleted {
	return domain.NoteGraphDeleted{
		NoteID:          e.NoteID,
		UserID:          e.UserID,
		RemovedEntities: e.RemovedEntities,
		RemovedFacts:    e.RemovedFacts,
	}
}

type noteGraphFailed struct {
	NoteID    uuid.UUID `json:"noteID"`
	UserID    uuid.UUID `json:"userID"`
	ErrorType string    `json:"errorType"`
	Reason    string    `json:"reason"`
}

func (e noteGraphIngested) toDomain() domain.NoteGraphIngested {
	event := domain.NoteGraphIngested{
		NoteID:         e.NoteID,
		UserID:         e.UserID,
		SuggestedTitle: e.SuggestedTitle,
	}

	for _, entity := range e.Note.Entities {
		event.Note.Entities = append(event.Note.Entities, domain.NoteEntity{
			Name:    entity.Name,
			Summary: entity.Summary,
		})
	}

	for _, fact := range e.Note.Facts {
		event.Note.Facts = append(event.Note.Facts, domain.NoteFact{
			UUID: fact.UUID,
			Fact: fact.Fact,
		})
	}

	for _, entity := range e.GraphDelta.Entities {
		event.GraphDelta.Entities = append(event.GraphDelta.Entities, domain.GraphEntity{
			UUID:    entity.UUID,
			Name:    entity.Name,
			Summary: entity.Summary,
		})
	}

	for _, fact := range e.GraphDelta.Facts {
		event.GraphDelta.Facts = append(event.GraphDelta.Facts, domain.GraphFact{
			UUID:      fact.UUID,
			Source:    fact.Source,
			Target:    fact.Target,
			Name:      fact.Name,
			Fact:      fact.Fact,
			ExpiredAt: fact.ExpiredAt,
			InvalidAt: fact.InvalidAt,
		})
	}

	return event
}

func (e noteGraphFailed) toDomain() domain.NoteGraphFailed {
	return domain.NoteGraphFailed{
		NoteID:    e.NoteID,
		UserID:    e.UserID,
		ErrorType: e.ErrorType,
		Reason:    e.Reason,
	}
}
