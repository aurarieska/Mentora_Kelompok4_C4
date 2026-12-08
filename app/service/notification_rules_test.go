package service

import (
	"strings"
	"testing"

	"mentora/app/model"
)

func TestBuildMessage_Confirmed(t *testing.T) {
	payload := model.EnrollmentEventPayload{
		EnrollmentID:        10,
		ParticipantID:       5,
		ParticipantName:     "Aufaa",
		ParticipantEmail:    "aufaa@example.com",
		CategoryID:          1,
		CategoryName:        "UI/UX Design",
		MentorID:            2,
		MentorUserID:        20,
		MentorName:          "Rina",
		MentorEmail:         "rina@example.com",
		RequestedMentorID:   2,
		RequestedMentorName: "Rina",
		Redirected:          false,
	}

	pMsg, mMsg := BuildMessage(payload)

	if pMsg.EventType != model.EventEnrollmentConfirmed {
		t.Fatalf("participant event = %q, want %q", pMsg.EventType, model.EventEnrollmentConfirmed)
	}
	if !strings.Contains(pMsg.Body, "Rina") || !strings.Contains(pMsg.Body, "UI/UX Design") {
		t.Fatalf("unexpected participant body: %q", pMsg.Body)
	}
	if pMsg.IdempotencyKey == "" || mMsg.IdempotencyKey == "" || pMsg.IdempotencyKey == mMsg.IdempotencyKey {
		t.Fatalf("invalid idempotency keys: p=%q m=%q", pMsg.IdempotencyKey, mMsg.IdempotencyKey)
	}
	if mMsg.UserID != 20 || mMsg.EventType != model.EventMenteeAssigned {
		t.Fatalf("unexpected mentor msg: %+v", mMsg)
	}
}

func TestBuildMessage_Redirected(t *testing.T) {
	payload := model.EnrollmentEventPayload{
		EnrollmentID:        11,
		ParticipantID:       6,
		ParticipantName:     "Bima",
		ParticipantEmail:    "bima@example.com",
		CategoryID:          2,
		CategoryName:        "Web Development",
		MentorID:            4,
		MentorUserID:        40,
		MentorName:          "Budi",
		MentorEmail:         "budi@example.com",
		RequestedMentorID:   3,
		RequestedMentorName: "Sari",
		Redirected:          true,
	}

	pMsg, _ := BuildMessage(payload)

	if pMsg.EventType != model.EventEnrollmentRedirected {
		t.Fatalf("participant event = %q, want %q", pMsg.EventType, model.EventEnrollmentRedirected)
	}
	if !strings.Contains(pMsg.Body, "Sari") || !strings.Contains(pMsg.Body, "Budi") {
		t.Fatalf("redirect body should mention requested & assigned mentor: %q", pMsg.Body)
	}
}
