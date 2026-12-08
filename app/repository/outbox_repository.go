package repository

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"mentora/app/model"
)

type OutboxRepository struct {
	db DBTX
}

func NewOutboxRepository(db DBTX) *OutboxRepository {
	return &OutboxRepository{db: db}
}

func (r *OutboxRepository) WithTx(tx pgx.Tx) *OutboxRepository {
	return &OutboxRepository{db: tx}
}

func (r *OutboxRepository) Insert(
	ctx context.Context,
	eventType string,
	aggregateType string,
	aggregateID int,
	payload any,
) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	const q = `
		INSERT INTO outbox_events (event_type, aggregate_type, aggregate_id, payload)
		VALUES ($1, $2, $3, $4)`

	if _, err := r.db.Exec(ctx, q, eventType, aggregateType, aggregateID, raw); err != nil {
		return mapPgError(err)
	}
	return nil
}

// FetchPendingBatch mengambil maksimal limit baris pending siap kirim secara aman antar-worker (SKIP LOCKED).
func (r *OutboxRepository) FetchPendingBatch(ctx context.Context, limit int) ([]model.OutboxEvent, error) {
	const q = `
		SELECT id, event_type, aggregate_type, aggregate_id, payload, status, attempts, available_at, created_at
		FROM outbox_events
		WHERE status = 'pending' AND available_at <= now()
		ORDER BY id ASC
		LIMIT $1
		FOR UPDATE SKIP LOCKED`

	rows, err := r.db.Query(ctx, q, limit)
	if err != nil {
		return nil, mapPgError(err)
	}
	defer rows.Close()

	out := make([]model.OutboxEvent, 0)
	for rows.Next() {
		var ev model.OutboxEvent
		if err := rows.Scan(
			&ev.ID,
			&ev.EventType,
			&ev.AggregateType,
			&ev.AggregateID,
			&ev.Payload,
			&ev.Status,
			&ev.Attempts,
			&ev.AvailableAt,
			&ev.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *OutboxRepository) MarkPublished(ctx context.Context, id int64) error {
	const q = `
		UPDATE outbox_events
		SET status = 'published', published_at = now(), last_error = NULL
		WHERE id = $1`
	if _, err := r.db.Exec(ctx, q, id); err != nil {
		return mapPgError(err)
	}
	return nil
}

func (r *OutboxRepository) MarkRetry(ctx context.Context, id int64, errMsg string, nextAvailable time.Time, maxAttempts int) error {
	const q = `
		UPDATE outbox_events
		SET attempts = attempts + 1,
		    last_error = $2,
		    status = CASE WHEN attempts + 1 >= $4 THEN 'failed' ELSE 'pending' END,
		    available_at = $3
		WHERE id = $1`
	if _, err := r.db.Exec(ctx, q, id, errMsg, nextAvailable, maxAttempts); err != nil {
		return mapPgError(err)
	}
	return nil
}
