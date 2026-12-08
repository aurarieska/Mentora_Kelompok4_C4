package model

import "time"

type Category struct {
	ID          int       `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// CreateCategoryRequest adalah DTO untuk POST /categories.
// Paten: hanya field name dan description; tidak ada field lain
// (cegah mass assignment). Nama minimal 3, maksimal 100 karakter.
type CreateCategoryRequest struct {
	Name        string `json:"name"        validate:"required,min=3,max=100"`
	Description string `json:"description" validate:"max=1000"`
}

// UpdateCategoryRequest adalah DTO untuk PUT /categories/:id.
// Mengikuti bentuk sederhana: PUT menggantikan representasi
// kategori dengan nama dan deskripsi baru (deskripsi opsional,
// default string kosong jika tidak diisi).
type UpdateCategoryRequest struct {
	Name        string `json:"name"        validate:"required,min=3,max=100"`
	Description string `json:"description" validate:"max=1000"`
}
