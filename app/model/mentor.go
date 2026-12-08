package model

import "time"

type Mentor struct {
	ID            int       `json:"id"`
	UserID        int       `json:"user_id"`
	Name          string    `json:"name,omitempty"`
	Email         string    `json:"email,omitempty"`
	CategoryID    int       `json:"category_id"`
	Bio           string    `json:"bio"`
	Quota         int       `json:"quota"`
	EnrolledCount int       `json:"enrolled_count"`
	Version       int       `json:"version"`
	IsActive      bool      `json:"is_active"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// UpdateQuotaRequest — DTO PATEN (MD §10).
// *int memastikan body non-numeric atau pecahan ("lima" / 5.5) ditolak saat
// BodyParser → 400 INVALID_JSON, sebelum masuk validator.
// Tag "quota" di-register di helper/validator.go (range 1..10 → 422 jika gagal).
type UpdateQuotaRequest struct {
	Quota   *int `json:"quota"   validate:"required,quota"`
	Version *int `json:"version" validate:"required,min=1"`
}

// CreateMentorRequest — DTO PATEN (MD §10) untuk POST /admin/mentors (Push 5).
// Cegah mass assignment: TIDAK ADA field Role, Quota, EnrolledCount, Version.
// Field asing di body JSON akan diabaikan oleh BodyParser Fiber.
// Service wajib menetapkan role="mentor", quota=10, enrolled_count=0, version=1,
// is_active=true di sisi server (MD §3.2).
type CreateMentorRequest struct {
	Name       string `json:"name"        validate:"required,min=3,max=100"`
	Email      string `json:"email"       validate:"required,email,max=100"`
	Password   string `json:"password"    validate:"required,min=8,strongpassword"`
	CategoryID int    `json:"category_id" validate:"required,min=1"`
	Bio        string `json:"bio"         validate:"max=500"`
}

// UpdateMentorRequest — DTO PATEN (MD §10) untuk PATCH /admin/mentors/:id (Push 5).
// Pointer + omitnil: field yang tidak dikirim bernilai nil → tidak diubah.
// Cegah mass assignment: TIDAK ADA field Role, Quota, EnrolledCount, Version.
//
// MD §3.2 point 4 & check Push 5: perubahan category_id ditolak dengan
// 409 MENTOR_HAS_MENTEES bila mentor sudah memiliki peserta.
type UpdateMentorRequest struct {
	Name       *string `json:"name"        validate:"omitnil,min=3,max=100"`
	Bio        *string `json:"bio"         validate:"omitnil,max=500"`
	CategoryID *int    `json:"category_id" validate:"omitnil,min=1"`
	IsActive   *bool   `json:"is_active"`
}
