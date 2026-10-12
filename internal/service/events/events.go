// Package events — запись продуктовых событий (DAU/MAU и т.п.) в
// product_events. Ошибки только логируются: телеметрия не должна ломать
// основной запрос.
package events

import (
	"context"
	"encoding/json"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"
)

const (
	EventAppOpened      = "app_opened"
	EventUserRegistered = "user_registered"
	EventNoteCreated    = "note_created"
	EventAgentMessage   = "agent_message"
	EventLLMCall        = "llm_call"
	EventFileUploaded   = "file_uploaded"
)

// PropVia — ключ props с источником события (канал входа).
const PropVia = "via"

type ConnManager interface {
	GetConn() *pgxpool.Pool
}

type Recorder struct {
	logger zerolog.Logger
	conn   ConnManager
}

func New(logger zerolog.Logger, conn ConnManager) *Recorder {
	return &Recorder{
		logger: logger.With().Str("component", "events.Recorder").Logger(),
		conn:   conn,
	}
}

// Record пишет одно событие. Не возвращает ошибку — телеметрия best-effort.
func (r *Recorder) Record(ctx context.Context, userID uuid.UUID, event string, props map[string]any) {
	if props == nil {
		props = map[string]any{}
	}

	raw, err := json.Marshal(props)
	if err != nil {
		raw = []byte("{}")
	}

	_, err = r.conn.GetConn().Exec(ctx,
		`INSERT INTO product_events(event, user_id, props) VALUES ($1, $2, $3)`,
		event, userID.String(), raw)
	if err != nil {
		r.logger.Error().Err(err).Str("event", event).Stringer("userID", userID).
			Msg("record product event")
	}
}
