package model

import "time"

type Enrollment struct {
	ID                int       `json:"id"`
	ParticipantID     int       `json:"participant_id"`
	CategoryID        int       `json:"category_id"`
	MentorID          int       `json:"mentor_id"`
	RequestedMentorID int       `json:"requested_mentor_id"`
	Redirected        bool      `json:"redirected"`
	CreatedAt         time.Time `json:"created_at"`
}

type CreateEnrollmentRequest struct {
	CategoryID int `json:"category_id" validate:"required,min=1"`
	MentorID   int `json:"mentor_id"   validate:"required,min=1"`
}

type EnrolledMentorSummary struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	RemainingQuota int   `json:"remaining_quota"`
}

type EnrollmentResult struct {
	EnrollmentID      int                   `json:"enrollment_id"`
	CategoryID        int                   `json:"category_id"`
	RequestedMentorID int                   `json:"requested_mentor_id"`
	Mentor            EnrolledMentorSummary `json:"mentor"`
	Redirected        bool                  `json:"redirected"`
	CreatedAt         time.Time             `json:"created_at"`
}

type MyEnrollmentItem struct {
	ID                int       `json:"id"`
	CategoryID        int       `json:"category_id"`
	CategoryName      string    `json:"category_name"`
	MentorID          int       `json:"mentor_id"`
	MentorName        string    `json:"mentor_name"`
	RequestedMentorID int       `json:"requested_mentor_id"`
	Redirected        bool      `json:"redirected"`
	CreatedAt         time.Time `json:"created_at"`
}

type AdminEnrollmentItem struct {
	ID                int       `json:"id"`
	ParticipantID     int       `json:"participant_id"`
	ParticipantName   string    `json:"participant_name"`
	ParticipantEmail  string    `json:"participant_email"`
	CategoryID        int       `json:"category_id"`
	CategoryName      string    `json:"category_name"`
	MentorID          int       `json:"mentor_id"`
	MentorName        string    `json:"mentor_name"`
	RequestedMentorID int       `json:"requested_mentor_id"`
	Redirected        bool      `json:"redirected"`
	CreatedAt         time.Time `json:"created_at"`
}
