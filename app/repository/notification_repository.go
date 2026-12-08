package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"mentora/app/model"
)

type NotificationRepository struct {
	db DBTX
}

func NewNotificationRepository(db DBTX) *NotificationRepository {
	return &NotificationRepository{db: db}
}

func (r *NotificationRepository) WithTx(tx pgx.Tx) *NotificationRepository {
	return &NotificationRepository{db: tx}
}

// CreateIdempotent menyisipkan notifikasi bila idempotency_key belum ada.
// Mengembalikan true bila baris baru disisipkan, false bila sudah pernah diproses.
func (r *NotificationRepository) CreateIdempotent(ctx context.Context, n *model.Notification) (bool, error) {
	const q = `
		INSERT INTO notifications (user_id, enrollment_id, event_type, title, body, idempotency_key)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING id, created_at`

	err := r.db.QueryRow(
		ctx,
		q,
		n.UserID,
		n.EnrollmentID,
		n.EventType,
		n.Title,
		n.Body,
		n.IdempotencyKey,
	).Scan(&n.ID, &n.CreatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return false, nil
		}
		return false, mapPgError(err)
	}
	return true, nil
}

func (r *NotificationRepository) ListByUser(
	ctx context.Context,
	userID int,
	cursorTime *time.Time,
	cursorID *int,
	limit int,
) ([]model.Notification, error) {
	const q = `
		SELECT id, user_id, enrollment_id, event_type, title, body, read_at, created_at
		FROM notifications
		WHERE user_id = $1
		  AND ($2::timestamptz IS NULL OR (created_at, id) < ($2, $3))
		ORDER BY created_at DESC, id DESC
		LIMIT $4`

	rows, err := r.db.Query(ctx, q, userID, cursorTime, cursorID, limit)
	if err != nil {
		return nil, mapPgError(err)
	}
	defer rows.Close()

	out := make([]model.Notification, 0)
	for rows.Next() {
		var n model.Notification
		if err := rows.Scan(
			&n.ID,
			&n.UserID,
			&n.EnrollmentID,
			&n.EventType,
			&n.Title,
			&n.Body,
			&n.ReadAt,
			&n.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
