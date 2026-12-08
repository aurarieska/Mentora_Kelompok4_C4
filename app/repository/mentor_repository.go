package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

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

// -----------------------------------------------------------------------------
// Push 5 — Admin Mentor CRUD.
// -----------------------------------------------------------------------------

// HasEnrollments mengembalikan true bila mentor id sudah memiliki setidaknya
// satu baris di tabel enrollments. Dipakai oleh admin service sebelum mengubah
// kategori (409 MENTOR_HAS_MENTEES) atau menghapus mentor (409
// MENTOR_HAS_ENROLLMENTS) sesuai MD §3.2 poin 4 dan §3.8.
func (r *MentorRepository) HasEnrollments(ctx context.Context, mentorID int) (bool, error) {
	const q = `SELECT EXISTS(SELECT 1 FROM enrollments WHERE mentor_id = $1)`
	var exists bool
	if err := r.db.QueryRow(ctx, q, mentorID).Scan(&exists); err != nil {
		return false, mapPgError(err)
	}
	return exists, nil
}

// UpdateProfile menerapkan perubahan parsial pada kolom mentor non-kuota
// (bio, category_id, is_active). Field nil dilewati.
//
// Field name mentor TIDAK diubah di sini karena berasal dari tabel users;
// admin service akan memanggil UserRepository.UpdateName pada transaksi sama.
//
// Mengembalikan ErrNotFound jika id tidak ada. SQLSTATE 23503 (FK violation
// pada category_id yang tidak ada) dipetakan ke ErrInUse oleh mapPgError —
// admin service bisa menerjemahkannya bila diperlukan (Push 5 sudah
// melakukan pre-check kategori sebelum UpdateProfile, jadi kondisi ini
// hanya terjadi pada race).
func (r *MentorRepository) UpdateProfile(
	ctx context.Context,
	id int,
	bio *string,
	categoryID *int,
	isActive *bool,
) error {
	sets := []string{"updated_at = now()"}
	args := make([]any, 0, 4)
	idx := 1

	if bio != nil {
		sets = append(sets, fmt.Sprintf("bio = $%d", idx))
		args = append(args, *bio)
		idx++
	}
	if categoryID != nil {
		sets = append(sets, fmt.Sprintf("category_id = $%d", idx))
		args = append(args, *categoryID)
		idx++
	}
	if isActive != nil {
		sets = append(sets, fmt.Sprintf("is_active = $%d", idx))
		args = append(args, *isActive)
		idx++
	}

	// Tidak ada kolom mentor yang berubah → tidak perlu UPDATE mentors.
	// Jalankan touch updated_at saja supaya baris tetap "tersentuh" bila
	// admin hanya mengubah nama (yang disimpan di users). Namun kalau id
	// tidak ada, kita harus tetap mengembalikan ErrNotFound. Untuk jaga
	// kontrak, lakukan touch minimal.
	if len(sets) == 1 {
		const q = `UPDATE mentors SET updated_at = now() WHERE id = $1`
		ct, err := r.db.Exec(ctx, q, id)
		if err != nil {
			return mapPgError(err)
		}
		if ct.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	}

	args = append(args, id)
	q := fmt.Sprintf("UPDATE mentors SET %s WHERE id = $%d",
		strings.Join(sets, ", "), idx)

	ct, err := r.db.Exec(ctx, q, args...)
	if err != nil {
		return mapPgError(err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete menghapus satu baris mentor. FK mentors.user_id REFERENCES
// users(id) ON DELETE RESTRICT, sehingga admin service WAJIB menghapus
// baris users terpisah SESUDAH mentor dihapus (dalam transaksi yang sama).
//
// Mengembalikan ErrNotFound jika id tidak ada; ErrInUse (SQLSTATE 23503)
// jika masih ada enrollments yang mereferensikan mentor (seharusnya sudah
// dicegah oleh HasEnrollments di admin service, ini guard tambahan).
func (r *MentorRepository) Delete(ctx context.Context, id int) error {
	const q = `DELETE FROM mentors WHERE id = $1`
	ct, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return mapPgError(err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListAll mengembalikan seluruh mentor untuk admin, termasuk yang
// is_active=false (MD §4 row 18). Filter opsional berdasarkan category_id.
// Belum paginasi cursor; Push 7/6 yang akan menambahkan helper cursor.
func (r *MentorRepository) ListAll(ctx context.Context, categoryID *int) ([]model.Mentor, error) {
	const base = `
		SELECT m.id, m.user_id, u.name, u.email, m.category_id, m.bio,
		       m.quota, m.enrolled_count, m.version, m.is_active,
		       m.created_at, m.updated_at
		FROM mentors m
		JOIN users u ON u.id = m.user_id`

	var (
		rows pgx.Rows
		err  error
	)
	if categoryID != nil {
		q := base + ` WHERE m.category_id = $1 ORDER BY m.created_at DESC, m.id DESC`
		rows, err = r.db.Query(ctx, q, *categoryID)
	} else {
		q := base + ` ORDER BY m.created_at DESC, m.id DESC`
		rows, err = r.db.Query(ctx, q)
	}
	if err != nil {
		return nil, mapPgError(err)
	}
	defer rows.Close()

	out := make([]model.Mentor, 0)
	for rows.Next() {
		var m model.Mentor
		if err := rows.Scan(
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
		); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
