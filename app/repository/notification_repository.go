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

// Claim menyisipkan notifikasi untuk satu penerima per event outbox.
func (r *NotificationRepository) Claim(ctx context.Context, outboxID int64, userID int, subject, body string) (int64, error) {
	const q = `
		INSERT INTO notifications (outbox_id, user_id, channel, subject, body)
		VALUES ($1, $2, 'email', $3, $4)
		ON CONFLICT (outbox_id, user_id) DO NOTHING
		RETURNING id`

	var id int64
	err := r.db.QueryRow(
		ctx,
		q,
		outboxID, userID, subject, body,
	).Scan(&id)
	if err != nil {
		if err == pgx.ErrNoRows {
			return 0, nil
		}
		return 0, mapPgError(err)
	}
	return id, nil
}

func (r *NotificationRepository) UpdateSent(ctx context.Context, id int64) error {
	_, err := r.db.Exec(ctx, `UPDATE notifications SET sent_at = now() WHERE id = $1`, id)
	if err != nil {
		return mapPgError(err)
	}
	return nil
}

func (r *NotificationRepository) ListByUser(
	ctx context.Context,
	userID int,
	cursorTime *time.Time,
	cursorID *int,
	limit int,
) ([]model.Notification, error) {
	const q = `
		SELECT n.id, n.user_id,
         CASE WHEN jsonb_typeof(o.payload->'enrollment_id') = 'number'
                   AND (o.payload->>'enrollment_id') ~ '^[0-9]{1,10}$'
              THEN (o.payload->>'enrollment_id')::bigint ELSE 0 END,
         CASE WHEN u.role = 'mentor' THEN 'mentor.mentee_assigned' ELSE o.event_type END,
         n.subject, n.body, n.created_at
  FROM notifications n
  JOIN outbox o ON o.id = n.outbox_id
  JOIN users u ON u.id = n.user_id
  WHERE n.user_id = $1
    AND ($2::timestamptz IS NULL OR (n.created_at, n.id) < ($2, $3))
  ORDER BY n.created_at DESC, n.id DESC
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
