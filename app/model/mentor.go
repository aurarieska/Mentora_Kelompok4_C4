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
// Tag "quota" di-register via helper.RegisterIntRange("quota", 1, service.MaxQuota).
type UpdateQuotaRequest struct {
	Quota   *int `json:"quota"   validate:"required,quota"`
	Version *int `json:"version" validate:"required,min=1"`
}

// CreateMentorRequest — DTO PATEN (MD §10) untuk POST /admin/mentors (Push 5).
// Cegah mass assignment: TIDAK ADA field Role, Quota, EnrolledCount, Version.
type CreateMentorRequest struct {
	Name       string `json:"name"        validate:"required,min=3,max=100"`
	Email      string `json:"email"       validate:"required,email,max=100"`
	Password   string `json:"password"    validate:"required,min=8,strongpassword"`
	CategoryID int    `json:"category_id" validate:"required,min=1"`
	Bio        string `json:"bio"         validate:"max=500"`
}

// UpdateMentorRequest — DTO PATEN (MD §10) untuk PATCH /admin/mentors/:id (Push 5).
type UpdateMentorRequest struct {
	Name       *string `json:"name"        validate:"omitnil,min=3,max=100"`
	Bio        *string `json:"bio"         validate:"omitnil,max=500"`
	CategoryID *int    `json:"category_id" validate:"omitnil,min=1"`
	IsActive   *bool   `json:"is_active"`
}

// MentorListItem adalah item respons untuk GET /categories/:id/mentors (Push 6, MD §3.4).
type MentorListItem struct {
	ID             int    `json:"id"`
	Name           string `json:"name"`
	Bio            string `json:"bio"`
	Quota          int    `json:"quota"`
	EnrolledCount  int    `json:"enrolled_count"`
	RemainingQuota int    `json:"remaining_quota"`
}

// CursorMeta adalah metadata paginasi cursor untuk GET /categories/:id/mentors (Push 6).
type CursorMeta struct {
	Limit      int     `json:"limit"`
	NextCursor *string `json:"next_cursor"`
	HasMore    bool    `json:"has_more"`
}

// MenteeItem adalah item peserta bimbingan untuk GET /mentors/:id/mentees (Push 6, MD §4 row 16).
type MenteeItem struct {
	EnrollmentID  int       `json:"enrollment_id"`
	ParticipantID int       `json:"participant_id"`
	Name          string    `json:"name"`
	Email         string    `json:"email"`
	CategoryID    int       `json:"category_id"`
	Redirected    bool      `json:"redirected"`
	EnrolledAt    time.Time `json:"enrolled_at"`
}
