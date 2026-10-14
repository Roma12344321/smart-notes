package graphs

import (
	"context"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/800-lbs/smart-notes/internal/domain"
	txmanager "github.com/800-lbs/smart-notes/internal/storage/postgres/tx-manager"
	"github.com/800-lbs/smart-notes/internal/tracing"
)

type ConnManager interface {
	GetConn() *pgxpool.Pool
}

type Storage struct {
	connManager ConnManager
}

func New(connManager ConnManager) *Storage {
	return &Storage{connManager: connManager}
}

func (s *Storage) ReplaceNoteLabels(
	ctx context.Context,
	userID, noteID uuid.UUID,
	labels []domain.NoteEntity,
) error {
	ctx, span := otel.Tracer("graphs.Storage").Start(
		ctx,
		"ReplaceNoteLabels",
		trace.WithAttributes(
			attribute.Stringer("noteID", noteID),
			attribute.Stringer("userID", userID),
			attribute.Int("labelsCount", len(labels)),
		),
	)
	defer span.End()

	querier := txmanager.GetQuerier(ctx, s.connManager.GetConn())

	const deleteQuery = `DELETE FROM note_labels WHERE note_id = $1`
	if _, err := querier.Exec(ctx, deleteQuery, noteID); err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("storage.ReplaceNoteLabels delete: %w", err))
	}

	// два защитных кейса для консьюмера: дубли имён в одном событии
	// (PK note_id+name) и событие по уже удалённой заметке (FK на notes)
	const insertQuery = `
		INSERT INTO note_labels(note_id, user_id, name, summary)
		SELECT $1, $2, $3, $4
		WHERE EXISTS (SELECT 1 FROM notes WHERE id = $1)
		ON CONFLICT (note_id, name) DO NOTHING`

	batch := &pgx.Batch{}
	for _, label := range labels {
		batch.Queue(insertQuery, noteID, userID, label.Name, label.Summary)
	}

	if err := querier.SendBatch(ctx, batch).Close(); err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("storage.ReplaceNoteLabels insert: %w", err))
	}

	return nil
}

func (s *Storage) UpsertEntities(ctx context.Context, userID uuid.UUID, entities []domain.GraphEntity) error {
	ctx, span := otel.Tracer("graphs.Storage").Start(
		ctx,
		"UpsertEntities",
		trace.WithAttributes(
			attribute.Stringer("userID", userID),
			attribute.Int("entitiesCount", len(entities)),
		),
	)
	defer span.End()

	const query = `
		INSERT INTO graph_entities(user_id, uuid, name, summary)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id, uuid)
		DO UPDATE SET name = EXCLUDED.name, summary = EXCLUDED.summary, updated_at = now()`

	batch := &pgx.Batch{}
	for _, entity := range entities {
		batch.Queue(query, userID, entity.UUID, entity.Name, entity.Summary)
	}

	err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).SendBatch(ctx, batch).Close()
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("storage.UpsertEntities: %w", err))
	}

	return nil
}

func (s *Storage) UpsertFacts(ctx context.Context, userID uuid.UUID, facts []domain.GraphFact) error {
	ctx, span := otel.Tracer("graphs.Storage").Start(
		ctx,
		"UpsertFacts",
		trace.WithAttributes(
			attribute.Stringer("userID", userID),
			attribute.Int("factsCount", len(facts)),
		),
	)
	defer span.End()

	const query = `
		INSERT INTO graph_facts(user_id, uuid, source_uuid, target_uuid, name, fact, expired_at, invalid_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (user_id, uuid)
		DO UPDATE SET source_uuid = EXCLUDED.source_uuid, target_uuid = EXCLUDED.target_uuid,
			name = EXCLUDED.name, fact = EXCLUDED.fact,
			expired_at = EXCLUDED.expired_at, invalid_at = EXCLUDED.invalid_at, updated_at = now()`

	batch := &pgx.Batch{}
	for _, fact := range facts {
		batch.Queue(query, userID, fact.UUID, fact.Source, fact.Target, fact.Name, fact.Fact,
			fact.ExpiredAt, fact.InvalidAt)
	}

	err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).SendBatch(ctx, batch).Close()
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("storage.UpsertFacts: %w", err))
	}

	return nil
}

func (s *Storage) ListEntities(ctx context.Context, userID uuid.UUID) ([]domain.GraphEntity, error) {
	ctx, span := otel.Tracer("graphs.Storage").Start(
		ctx,
		"ListEntities",
		trace.WithAttributes(attribute.Stringer("userID", userID)),
	)
	defer span.End()

	const query = `
		SELECT uuid, name, summary
		FROM graph_entities
		WHERE user_id = $1
		ORDER BY name`

	rows, err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).Query(ctx, query, userID)
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("storage.ListEntities: %w", err))
	}

	entities, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.GraphEntity, error) {
		var entity domain.GraphEntity
		err := row.Scan(&entity.UUID, &entity.Name, &entity.Summary)
		if err != nil {
			return entity, fmt.Errorf("scan entity: %w", err)
		}

		return entity, nil
	})
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("storage.ListEntities collect: %w", err))
	}

	return entities, nil
}

func (s *Storage) ListFacts(ctx context.Context, userID uuid.UUID) ([]domain.GraphFact, error) {
	ctx, span := otel.Tracer("graphs.Storage").Start(
		ctx,
		"ListFacts",
		trace.WithAttributes(attribute.Stringer("userID", userID)),
	)
	defer span.End()

	const query = `
		SELECT uuid, source_uuid, target_uuid, name, fact, expired_at, invalid_at
		FROM graph_facts
		WHERE user_id = $1
		ORDER BY updated_at DESC`

	rows, err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).Query(ctx, query, userID)
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("storage.ListFacts: %w", err))
	}

	facts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.GraphFact, error) {
		var fact domain.GraphFact
		err := row.Scan(&fact.UUID, &fact.Source, &fact.Target, &fact.Name, &fact.Fact,
			&fact.ExpiredAt, &fact.InvalidAt)
		if err != nil {
			return fact, fmt.Errorf("scan fact: %w", err)
		}

		return fact, nil
	})
	if err != nil {
		return nil, tracing.AddErrorToSpan(span, fmt.Errorf("storage.ListFacts collect: %w", err))
	}

	return facts, nil
}

func (s *Storage) SetGraphStatus(
	ctx context.Context,
	userID, noteID uuid.UUID,
	status domain.GraphStatus,
) error {
	ctx, span := otel.Tracer("graphs.Storage").Start(
		ctx,
		"SetGraphStatus",
		trace.WithAttributes(
			attribute.Stringer("noteID", noteID),
			attribute.Stringer("userID", userID),
			attribute.String("status", string(status)),
		),
	)
	defer span.End()

	const query = `UPDATE notes SET graph_status = $1, updated_at = now() WHERE id = $2 AND user_id = $3`

	_, err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).
		Exec(ctx, query, status, noteID, userID)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("storage.SetGraphStatus: %w", err))
	}

	return nil
}

// ApplySuggestedTitle обновляет имя заметки заголовком от graphiti.
// WHERE по дефолтному имени: настоящие названия пользователя не трогаем,
// 0 затронутых строк — норма (заметка названа вручную).
func (s *Storage) ApplySuggestedTitle(
	ctx context.Context,
	userID, noteID uuid.UUID,
	title string,
) error {
	ctx, span := otel.Tracer("graphs.Storage").Start(
		ctx,
		"ApplySuggestedTitle",
		trace.WithAttributes(
			attribute.Stringer("noteID", noteID),
			attribute.Stringer("userID", userID),
		),
	)
	defer span.End()

	const query = `
		UPDATE notes SET name = $1, updated_at = now()
		WHERE id = $2 AND user_id = $3 AND name = 'Без названия'`

	_, err := txmanager.GetQuerier(ctx, s.connManager.GetConn()).
		Exec(ctx, query, title, noteID, userID)
	if err != nil {
		return tracing.AddErrorToSpan(span, fmt.Errorf("storage.ApplySuggestedTitle: %w", err))
	}

	return nil
}

// DeleteNoteGraph чистит материализованный граф заметки: лейблы заметки,
// факты и сущности по спискам uuid от graphiti (NoteGraphDeleted).
func (s *Storage) DeleteNoteGraph(
	ctx context.Context,
	userID, noteID uuid.UUID,
	entities, facts []uuid.UUID,
) error {
	ctx, span := otel.Tracer("graphs.Storage").Start(
		ctx,
		"DeleteNoteGraph",
		trace.WithAttributes(
			attribute.Stringer("noteID", noteID),
			attribute.Stringer("userID", userID),
			attribute.Int("entities", len(entities)),
			attribute.Int("facts", len(facts)),
		),
	)
	defer span.End()

	q := txmanager.GetQuerier(ctx, s.connManager.GetConn())

	if _, err := q.Exec(ctx,
		`DELETE FROM note_labels WHERE user_id = $1 AND note_id = $2`,
		userID, noteID); err != nil {
		return fmt.Errorf("delete note labels: %w", err)
	}
	if len(facts) > 0 {
		if _, err := q.Exec(ctx,
			`DELETE FROM graph_facts WHERE user_id = $1 AND uuid = ANY($2)`,
			userID, facts); err != nil {
			return fmt.Errorf("delete graph facts: %w", err)
		}
	}
	if len(entities) > 0 {
		if _, err := q.Exec(ctx,
			`DELETE FROM graph_entities WHERE user_id = $1 AND uuid = ANY($2)`,
			userID, entities); err != nil {
			return fmt.Errorf("delete graph entities: %w", err)
		}
	}

	return nil
}
