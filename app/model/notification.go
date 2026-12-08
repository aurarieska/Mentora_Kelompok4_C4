package model

import (
	"encoding/json"
	"time"
)

const (
	EventEnrollmentConfirmed  = "enrollment.confirmed"
	EventEnrollmentRedirected = "enrollment.redirected"
	EventMenteeAssigned       = "mentor.mentee_assigned"
)

type OutboxEvent struct {
	ID            int64           `json:"id"`
	EventType     string          `json:"event_type"`
	AggregateType string          `json:"aggregate_type"`
	AggregateID   int             `json:"aggregate_id"`
	Payload       json.RawMessage `json:"payload"`
	Status        string          `json:"status"`
	Attempts      int             `json:"attempts"`
	LastError     *string         `json:"last_error,omitempty"`
	AvailableAt   time.Time       `json:"available_at"`
	PublishedAt   *time.Time      `json:"published_at,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
}

type EnrollmentEventPayload struct {
	EnrollmentID        int    `json:"enrollment_id"`
	ParticipantID       int    `json:"participant_id"`
	ParticipantName     string `json:"participant_name"`
	ParticipantEmail    string `json:"participant_email"`
	CategoryID          int    `json:"category_id"`
	CategoryName        string `json:"category_name"`
	MentorID            int    `json:"mentor_id"`
	MentorUserID        int    `json:"mentor_user_id"`
	MentorName          string `json:"mentor_name"`
	MentorEmail         string `json:"mentor_email"`
	RequestedMentorID   int    `json:"requested_mentor_id"`
	RequestedMentorName string `json:"requested_mentor_name"`
	Redirected          bool   `json:"redirected"`
}

type Notification struct {
	ID             int64      `json:"id"`
	UserID         int        `json:"user_id"`
	EnrollmentID   int        `json:"enrollment_id"`
	EventType      string     `json:"event_type"`
	Title          string     `json:"title"`
	Body           string     `json:"body"`
	IdempotencyKey string     `json:"-"`
	ReadAt         *time.Time `json:"read_at"`
	CreatedAt      time.Time  `json:"created_at"`
}
