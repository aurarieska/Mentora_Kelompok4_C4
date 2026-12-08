package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"mentora/app/model"
)

type EnrollmentRepository struct {
	db DBTX
}

func NewEnrollmentRepository(db DBTX) *EnrollmentRepository {
	return &EnrollmentRepository{db: db}
}

func (r *EnrollmentRepository) WithTx(tx pgx.Tx) *EnrollmentRepository {
	return &EnrollmentRepository{db: tx}
}

func (r *EnrollmentRepository) ExistsInCategory(ctx context.Context, participantID, categoryID int) (bool, error) {
	const q = `
		SELECT EXISTS(
			SELECT 1 FROM enrollments
			WHERE participant_id = $1 AND category_id = $2
		)`
	var exists bool
	if err := r.db.QueryRow(ctx, q, participantID, categoryID).Scan(&exists); err != nil {
		return false, mapPgError(err)
	}
	return exists, nil
}

func (r *EnrollmentRepository) Insert(ctx context.Context, e *model.Enrollment) error {
	const q = `
		INSERT INTO enrollments (participant_id, category_id, mentor_id, requested_mentor_id)
		VALUES ($1, $2, $3, $4)
		RETURNING id, redirected, created_at`

	err := r.db.QueryRow(
		ctx,
		q,
		e.ParticipantID,
		e.CategoryID,
		e.MentorID,
		e.RequestedMentorID,
	).Scan(&e.ID, &e.Redirected, &e.CreatedAt)
	if err != nil {
		return mapPgError(err)
	}
	return nil
}

func (r *EnrollmentRepository) FindByParticipant(ctx context.Context, participantID int) ([]model.MyEnrollmentItem, error) {
	const q = `
		SELECT e.id, e.category_id, c.name, e.mentor_id, mu.name, e.requested_mentor_id, e.redirected, e.created_at
		FROM enrollments e
		JOIN categories c ON c.id = e.category_id
		JOIN mentors m ON m.id = e.mentor_id
		JOIN users mu ON mu.id = m.user_id
		WHERE e.participant_id = $1
		ORDER BY e.created_at DESC, e.id DESC`

	rows, err := r.db.Query(ctx, q, participantID)
	if err != nil {
		return nil, mapPgError(err)
	}
	defer rows.Close()

	out := make([]model.MyEnrollmentItem, 0)
	for rows.Next() {
		var item model.MyEnrollmentItem
		if err := rows.Scan(
			&item.ID,
			&item.CategoryID,
			&item.CategoryName,
			&item.MentorID,
			&item.MentorName,
			&item.RequestedMentorID,
			&item.Redirected,
			&item.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *EnrollmentRepository) FindAll(
	ctx context.Context,
	categoryID *int,
	mentorID *int,
	cursorTime *time.Time,
	cursorID *int,
	limit int,
) ([]model.AdminEnrollmentItem, error) {
	const q = `
		SELECT e.id, e.participant_id, pu.name, pu.email,
		       e.category_id, c.name, e.mentor_id, mu.name,
		       e.requested_mentor_id, e.redirected, e.created_at
		FROM enrollments e
		JOIN users pu ON pu.id = e.participant_id
		JOIN categories c ON c.id = e.category_id
		JOIN mentors m ON m.id = e.mentor_id
		JOIN users mu ON mu.id = m.user_id
		WHERE ($1::int IS NULL OR e.category_id = $1)
		  AND ($2::int IS NULL OR e.mentor_id = $2)
		  AND ($3::timestamptz IS NULL OR (e.created_at, e.id) < ($3, $4))
		ORDER BY e.created_at DESC, e.id DESC
		LIMIT $5`

	rows, err := r.db.Query(ctx, q, categoryID, mentorID, cursorTime, cursorID, limit)
	if err != nil {
		return nil, mapPgError(err)
	}
	defer rows.Close()

	out := make([]model.AdminEnrollmentItem, 0)
	for rows.Next() {
		var item model.AdminEnrollmentItem
		if err := rows.Scan(
			&item.ID,
			&item.ParticipantID,
			&item.ParticipantName,
			&item.ParticipantEmail,
			&item.CategoryID,
			&item.CategoryName,
			&item.MentorID,
			&item.MentorName,
			&item.RequestedMentorID,
			&item.Redirected,
			&item.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
