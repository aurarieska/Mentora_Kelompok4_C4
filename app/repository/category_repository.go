package repository

import (
	"context"

	"github.com/jackc/pgx/v5"

	"mentora/app/model"
)

type CategoryRepository struct {
	db DBTX
}

func NewCategoryRepository(db DBTX) *CategoryRepository {
	return &CategoryRepository{db: db}
}

func (r *CategoryRepository) WithTx(tx pgx.Tx) *CategoryRepository {
	return &CategoryRepository{db: tx}
}

// Create menyisipkan kategori baru. Duplikasi nama (case insensitive)
// akan memantul sebagai ErrDuplicate karena unique index pada
// LOWER(name) di migrasi 004.
func (r *CategoryRepository) Create(ctx context.Context, name, description string) (*model.Category, error) {
	const q = `
		INSERT INTO categories (name, description)
		VALUES ($1, $2)
		RETURNING id, name, description, created_at, updated_at`

	var c model.Category
	err := r.db.QueryRow(ctx, q, name, description).Scan(
		&c.ID, &c.Name, &c.Description, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return nil, mapPgError(err)
	}
	return &c, nil
}

// FindByID memulangkan ErrNotFound bila baris tidak ada.
func (r *CategoryRepository) FindByID(ctx context.Context, id int) (*model.Category, error) {
	const q = `
		SELECT id, name, description, created_at, updated_at
		FROM categories
		WHERE id = $1`

	var c model.Category
	err := r.db.QueryRow(ctx, q, id).Scan(
		&c.ID, &c.Name, &c.Description, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return nil, mapPgError(err)
	}
	return &c, nil
}

// List memulangkan seluruh kategori, diurutkan terbaru lebih dulu.
// Push 3 belum membutuhkan paginasi cursor; Push 6 yang akan
// menambahkannya untuk /categories/:id/mentors.
func (r *CategoryRepository) List(ctx context.Context) ([]model.Category, error) {
	const q = `
		SELECT id, name, description, created_at, updated_at
		FROM categories
		ORDER BY created_at DESC, id DESC`

	rows, err := r.db.Query(ctx, q)
	if err != nil {
		return nil, mapPgError(err)
	}
	defer rows.Close()

	out := make([]model.Category, 0)
	for rows.Next() {
		var c model.Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Description, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// Update mengganti nama dan description. Duplikasi nama -> ErrDuplicate;
// id tidak ada -> ErrNotFound.
func (r *CategoryRepository) Update(ctx context.Context, id int, name, description string) (*model.Category, error) {
	const q = `
		UPDATE categories
		SET name = $1, description = $2, updated_at = now()
		WHERE id = $3
		RETURNING id, name, description, created_at, updated_at`

	var c model.Category
	err := r.db.QueryRow(ctx, q, name, description, id).Scan(
		&c.ID, &c.Name, &c.Description, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return nil, mapPgError(err)
	}
	return &c, nil
}

// Delete menghapus kategori. FK mentors.category_id dan
// enrollments.category_id adalah ON DELETE RESTRICT, sehingga kategori
// yang masih dipakai akan memulangkan ErrInUse (SQLSTATE 23503).
// Tidak menemukan baris -> ErrNotFound.
func (r *CategoryRepository) Delete(ctx context.Context, id int) error {
	const q = `DELETE FROM categories WHERE id = $1`
	ct, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return mapPgError(err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
