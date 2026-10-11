package graphs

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

type ingestedNotification struct {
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

type failedNotification struct {
	NoteID    uuid.UUID `json:"noteID"`
	UserID    uuid.UUID `json:"userID"`
	ErrorType string    `json:"errorType"`
	Reason    string    `json:"reason"`
}

func newIngestedNotification(event domain.NoteGraphIngested) ingestedNotification {
	notification := ingestedNotification{
		NoteID: event.NoteID,
		UserID: event.UserID,
	}

	for _, entity := range event.Note.Entities {
		notification.Note.Entities = append(notification.Note.Entities, noteEntity{
			Name:    entity.Name,
			Summary: entity.Summary,
		})
	}

	for _, fact := range event.Note.Facts {
		notification.Note.Facts = append(notification.Note.Facts, noteFact{
			UUID: fact.UUID,
			Fact: fact.Fact,
		})
	}

	for _, entity := range event.GraphDelta.Entities {
		notification.GraphDelta.Entities = append(notification.GraphDelta.Entities, deltaEntity{
			UUID:    entity.UUID,
			Name:    entity.Name,
			Summary: entity.Summary,
		})
	}

	for _, fact := range event.GraphDelta.Facts {
		notification.GraphDelta.Facts = append(notification.GraphDelta.Facts, deltaFact{
			UUID:      fact.UUID,
			Source:    fact.Source,
			Target:    fact.Target,
			Name:      fact.Name,
			Fact:      fact.Fact,
			ExpiredAt: fact.ExpiredAt,
			InvalidAt: fact.InvalidAt,
		})
	}

	return notification
}

func newFailedNotification(event domain.NoteGraphFailed) failedNotification {
	return failedNotification{
		NoteID:    event.NoteID,
		UserID:    event.UserID,
		ErrorType: event.ErrorType,
		Reason:    event.Reason,
	}
}
