package service

import (
	"fmt"

	"mentora/app/model"
)

type NotificationMessage struct {
	UserID         int
	RecipientEmail string
	EventType      string
	Title          string
	Body           string
	IdempotencyKey string
}

// BuildMessage menyusun notifikasi peserta dan mentor berdasarkan payload pendaftaran.
func BuildMessage(p model.EnrollmentEventPayload) (participantMsg NotificationMessage, mentorMsg NotificationMessage) {
	if p.Redirected {
		participantMsg = NotificationMessage{
			UserID:         p.ParticipantID,
			RecipientEmail: p.ParticipantEmail,
			EventType:      model.EventEnrollmentRedirected,
			Title:          "Pendaftaran Dialihkan ke Mentor Lain",
			Body: fmt.Sprintf(
				"Halo %s, kuota mentor pilihan (%s) pada kategori %s sudah penuh. Anda dialihkan ke mentor %s.",
				p.ParticipantName,
				p.RequestedMentorName,
				p.CategoryName,
				p.MentorName,
			),
			IdempotencyKey: fmt.Sprintf("enrollment:%d:participant:%s", p.EnrollmentID, model.EventEnrollmentRedirected),
		}
	} else {
		participantMsg = NotificationMessage{
			UserID:         p.ParticipantID,
			RecipientEmail: p.ParticipantEmail,
			EventType:      model.EventEnrollmentConfirmed,
			Title:          "Pendaftaran Mentor Terkonfirmasi",
			Body: fmt.Sprintf(
				"Halo %s, pendaftaran Anda pada kategori %s bersama mentor %s telah terkonfirmasi.",
				p.ParticipantName,
				p.CategoryName,
				p.MentorName,
			),
			IdempotencyKey: fmt.Sprintf("enrollment:%d:participant:%s", p.EnrollmentID, model.EventEnrollmentConfirmed),
		}
	}

	mentorMsg = NotificationMessage{
		UserID:         p.MentorUserID,
		RecipientEmail: p.MentorEmail,
		EventType:      model.EventMenteeAssigned,
		Title:          "Peserta Bimbingan Baru",
		Body: fmt.Sprintf(
			"Halo %s, peserta %s (%s) telah terdaftar pada bimbingan Anda di kategori %s.",
			p.MentorName,
			p.ParticipantName,
			p.ParticipantEmail,
			p.CategoryName,
		),
		IdempotencyKey: fmt.Sprintf("enrollment:%d:mentor:%s", p.EnrollmentID, model.EventMenteeAssigned),
	}

	return participantMsg, mentorMsg
}
