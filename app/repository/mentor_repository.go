package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"mentora/app/model"
)

var (
	ErrVersionConflict   = errors.New("version conflict")
	ErrQuotaBelowCurrent = errors.New("quota below current enrolled count")
)

type MentorRepository struct {
	db DBTX
}

func NewMentorRepository(db DBTX) *MentorRepository {
	return &MentorRepository{db: db}
}

func (r *MentorRepository) WithTx(tx pgx.Tx) *MentorRepository {
	return &MentorRepository{db: tx}
}

func (r *MentorRepository) FindByID(ctx context.Context, id int) (*model.Mentor, error) {
	const q = `
		SELECT m.id, m.user_id, u.name, u.email, m.category_id, m.bio,
		       m.quota, m.enrolled_count, m.version, m.is_active, m.created_at, m.updated_at
		FROM mentors m
		JOIN users u ON u.id = m.user_id
		WHERE m.id = $1`

	var m model.Mentor
	err := r.db.QueryRow(ctx, q, id).Scan(
		&m.ID, &m.UserID, &m.Name, &m.Email, &m.CategoryID, &m.Bio,
		&m.Quota, &m.EnrolledCount, &m.Version, &m.IsActive, &m.CreatedAt, &m.UpdatedAt,
	)
	if err != nil {
		return nil, mapPgError(err)
	}
	return &m, nil
}

func (r *MentorRepository) UpdateQuota(ctx context.Context, mentorID, newQuota, expectedVersion int) (*model.Mentor, error) {
	const q = `
		UPDATE mentors
		SET quota = $1, version = version + 1, updated_at = now()
		WHERE id = $2 AND version = $3 AND enrolled_count <= $1
		RETURNING id, quota, enrolled_count, version`

	var m model.Mentor
	err := r.db.QueryRow(ctx, q, newQuota, mentorID, expectedVersion).Scan(
		&m.ID, &m.Quota, &m.EnrolledCount, &m.Version,
	)
	if err == nil {
		return &m, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, mapPgError(err)
	}

	const diagQ = `SELECT version, enrolled_count FROM mentors WHERE id = $1`
	var curVersion, enrolled int
	if diagErr := r.db.QueryRow(ctx, diagQ, mentorID).Scan(&curVersion, &enrolled); diagErr != nil {
		return nil, mapPgError(diagErr)
	}
	if curVersion != expectedVersion {
		return nil, ErrVersionConflict
	}
	return nil, ErrQuotaBelowCurrent
}
