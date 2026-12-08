package repository

import (
	"context"
	"errors"

	"mentora/app/model"
)

var (
	ErrVersionConflict   = errors.New("mentor version conflict")
	ErrQuotaBelowCurrent = errors.New("quota below current enrolled count")
)

type MentorRepository struct {
	db DBTX
}

func NewMentorRepository(db DBTX) *MentorRepository {
	return &MentorRepository{db: db}
}

func (r *MentorRepository) WithTx(tx DBTX) *MentorRepository {
	return &MentorRepository{db: tx}
}

func (r *MentorRepository) Create(ctx context.Context, m *model.Mentor) error {
	query := `
		INSERT INTO mentors (user_id, category_id, bio, quota, enrolled_count, version, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at, updated_at
	`
	err := r.db.QueryRow(
		ctx,
		query,
		m.UserID,
		m.CategoryID,
		m.Bio,
		m.Quota,
		m.EnrolledCount,
		m.Version,
		m.IsActive,
	).Scan(&m.ID, &m.CreatedAt, &m.UpdatedAt)
	if err != nil {
		return mapPgError(err)
	}
	return nil
}

func (r *MentorRepository) FindByID(ctx context.Context, id int) (model.Mentor, error) {
	query := `
		SELECT m.id, m.user_id, u.name, u.email, m.category_id, m.bio,
		       m.quota, m.enrolled_count, m.version, m.is_active,
		       m.created_at, m.updated_at
		FROM mentors m
		JOIN users u ON u.id = m.user_id
		WHERE m.id = $1
	`
	var m model.Mentor
	err := r.db.QueryRow(ctx, query, id).Scan(
		&m.ID,
		&m.UserID,
		&m.Name,
		&m.Email,
		&m.CategoryID,
		&m.Bio,
		&m.Quota,
		&m.EnrolledCount,
		&m.Version,
		&m.IsActive,
		&m.CreatedAt,
		&m.UpdatedAt,
	)
	if err != nil {
		return model.Mentor{}, mapPgError(err)
	}
	return m, nil
}

func (r *MentorRepository) FindByUserID(ctx context.Context, userID int) (model.Mentor, error) {
	query := `
		SELECT m.id, m.user_id, u.name, u.email, m.category_id, m.bio,
		       m.quota, m.enrolled_count, m.version, m.is_active,
		       m.created_at, m.updated_at
		FROM mentors m
		JOIN users u ON u.id = m.user_id
		WHERE m.user_id = $1
	`
	var m model.Mentor
	err := r.db.QueryRow(ctx, query, userID).Scan(
		&m.ID,
		&m.UserID,
		&m.Name,
		&m.Email,
		&m.CategoryID,
		&m.Bio,
		&m.Quota,
		&m.EnrolledCount,
		&m.Version,
		&m.IsActive,
		&m.CreatedAt,
		&m.UpdatedAt,
	)
	if err != nil {
		return model.Mentor{}, mapPgError(err)
	}
	return m, nil
}

func (r *MentorRepository) TryIncrement(ctx context.Context, id int) (bool, error) {
	query := `
		UPDATE mentors
		SET enrolled_count = enrolled_count + 1, updated_at = now()
		WHERE id = $1 AND is_active AND enrolled_count < quota
	`
	tag, err := r.db.Exec(ctx, query, id)
	if err != nil {
		return false, mapPgError(err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *MentorRepository) UpdateQuota(ctx context.Context, id, quota, version int) (model.Mentor, error) {
	query := `
		UPDATE mentors
		SET quota = $1, version = version + 1, updated_at = now()
		WHERE id = $2 AND version = $3 AND enrolled_count <= $1
		RETURNING id, user_id, category_id, bio, quota, enrolled_count, version, is_active, created_at, updated_at
	`
	var m model.Mentor
	err := r.db.QueryRow(ctx, query, quota, id, version).Scan(
		&m.ID,
		&m.UserID,
		&m.CategoryID,
		&m.Bio,
		&m.Quota,
		&m.EnrolledCount,
		&m.Version,
		&m.IsActive,
		&m.CreatedAt,
		&m.UpdatedAt,
	)
	if err == nil {
		return m, nil
	}
	if !errors.Is(err, mapPgError(err)) && err != nil {
		// Jika bukan NoRows, cek apakah error PG lain.
		if mapped := mapPgError(err); mapped != err {
			return model.Mentor{}, mapped
		}
	}

	var currentVersion, enrolledCount int
	diagErr := r.db.QueryRow(
		ctx,
		`SELECT version, enrolled_count FROM mentors WHERE id = $1`,
		id,
	).Scan(&currentVersion, &enrolledCount)
	if diagErr != nil {
		return model.Mentor{}, mapPgError(diagErr)
	}
	if currentVersion != version {
		return model.Mentor{}, ErrVersionConflict
	}
	return model.Mentor{}, ErrQuotaBelowCurrent
}
