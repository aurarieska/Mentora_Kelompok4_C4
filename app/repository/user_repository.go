package repository

import (
	"context"

	"github.com/jackc/pgx/v5"

	"mentora/app/model"
)

type UserRepository struct {
	db DBTX
}

func NewUserRepository(db DBTX) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) WithTx(tx pgx.Tx) *UserRepository {
	return &UserRepository{db: tx}
}

func (r *UserRepository) Create(ctx context.Context, name, email, role, passwordHash string) (*model.User, error) {
	const q = `
		INSERT INTO users (name, email, role, password_hash)
		VALUES ($1, $2, $3, $4)
		RETURNING id, name, email, role, password_hash, is_active, created_at, updated_at`

	var u model.User
	err := r.db.QueryRow(ctx, q, name, email, role, passwordHash).Scan(
		&u.ID, &u.Name, &u.Email, &u.Role, &u.PasswordHash, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		return nil, mapPgError(err)
	}
	return &u, nil
}

func (r *UserRepository) FindByEmail(ctx context.Context, email string) (*model.User, error) {
	const q = `
		SELECT id, name, email, role, password_hash, is_active, created_at, updated_at
		FROM users
		WHERE LOWER(email) = LOWER($1)`

	var u model.User
	err := r.db.QueryRow(ctx, q, email).Scan(
		&u.ID, &u.Name, &u.Email, &u.Role, &u.PasswordHash, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		return nil, mapPgError(err)
	}
	return &u, nil
}

func (r *UserRepository) FindByID(ctx context.Context, id int) (*model.User, error) {
	const q = `
		SELECT id, name, email, role, password_hash, is_active, created_at, updated_at
		FROM users
		WHERE id = $1`

	var u model.User
	err := r.db.QueryRow(ctx, q, id).Scan(
		&u.ID, &u.Name, &u.Email, &u.Role, &u.PasswordHash, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		return nil, mapPgError(err)
	}
	return &u, nil
}

// -----------------------------------------------------------------------------
// Push 5 — dukungan untuk admin mentor service.
// Admin dapat mengubah nama mentor (yang disimpan di tabel users) dan
// menghapus akun user mentor saat mentor dihapus. Keduanya dipanggil
// dari AdminMentorService di dalam transaksi TxManager.
// -----------------------------------------------------------------------------

// UpdateName memperbarui kolom name (dan updated_at) pada tabel users.
// Mengembalikan ErrNotFound bila id tidak ada. Dipakai PATCH /admin/mentors/:id
// ketika admin hanya mengubah name mentor (yang memang berasal dari users).
func (r *UserRepository) UpdateName(ctx context.Context, id int, name string) error {
	const q = `UPDATE users SET name = $1, updated_at = now() WHERE id = $2`
	ct, err := r.db.Exec(ctx, q, name, id)
	if err != nil {
		return mapPgError(err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete menghapus satu baris user. Dipakai DELETE /admin/mentors/:id
// setelah baris mentor terkait sudah dihapus pada transaksi yang sama
// (FK mentors.user_id ON DELETE RESTRICT). Mengembalikan ErrNotFound bila
// id tidak ada; ErrInUse bila masih ada baris lain yang mereferensikan
// user ini.
func (r *UserRepository) Delete(ctx context.Context, id int) error {
	const q = `DELETE FROM users WHERE id = $1`
	ct, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return mapPgError(err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
