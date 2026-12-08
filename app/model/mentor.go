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
