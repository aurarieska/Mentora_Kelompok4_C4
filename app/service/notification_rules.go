package service

import (
	"errors"
	"fmt"

	"mentora/app/model"
)

var errUnknownEvent = errors.New("unknown enrollment event")
var errUnknownRecipientRole = errors.New("unknown notification recipient role")

// BuildMessage menyusun subjek dan isi notifikasi dari event dan peran penerima.
func BuildMessage(eventType, recipientRole string, event model.EnrollmentEvent) (subject, body string, err error) {
	switch eventType {
	case model.EventEnrollmentCreated:
		switch recipientRole {
		case "peserta":
			return "Pendaftaran mentor berhasil", fmt.Sprintf("Anda terdaftar pada mentor %s untuk kategori %s.", event.MentorName, event.CategoryName), nil
		case "mentor":
			return "Peserta bimbingan baru", fmt.Sprintf("%s kini menjadi peserta bimbingan Anda pada kategori %s.", event.ParticipantName, event.CategoryName), nil
		}
	case model.EventEnrollmentRedirected:
		switch recipientRole {
		case "peserta":
			return "Anda dialihkan ke mentor lain", fmt.Sprintf("Mentor pilihan Anda, %s, sudah penuh. Anda dialihkan ke %s pada kategori %s.", event.RequestedMentorName, event.MentorName, event.CategoryName), nil
		case "mentor":
			return "Peserta bimbingan baru (pengalihan)", fmt.Sprintf("%s dialihkan kepada Anda dari mentor lain pada kategori %s.", event.ParticipantName, event.CategoryName), nil
		}
	default:
		return "", "", errUnknownEvent
	}
	return "", "", errUnknownRecipientRole
}
