package repository

import (
	"context"
	"encoding/json"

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
	payload any,
) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	const q = `
		INSERT INTO outbox (event_type, payload)
		VALUES ($1, $2)`

	if _, err := r.db.Exec(ctx, q, eventType, raw); err != nil {
		return mapPgError(err)
	}
	return nil
}

// FetchPendingBatch mengambil maksimal limit baris pending siap kirim secara aman antar-worker (SKIP LOCKED).
func (r *OutboxRepository) FetchPendingBatch(ctx context.Context, limit int) ([]model.OutboxEvent, error) {
	const q = `
		SELECT id, event_type, payload, created_at
		FROM outbox
		WHERE published_at IS NULL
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
			&ev.Payload,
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
		UPDATE outbox
		SET published_at = now()
		WHERE id = $1`
	if _, err := r.db.Exec(ctx, q, id); err != nil {
		return mapPgError(err)
	}
	return nil
}
