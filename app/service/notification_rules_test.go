package service

import (
	"errors"
	"testing"

	"mentora/app/model"
)

func TestBuildMessage(t *testing.T) {
	event := model.EnrollmentEvent{ParticipantName: "Aufaa", MentorName: "Rina", RequestedMentorName: "Sari", CategoryName: "UI/UX Design"}
	for _, tc := range []struct {
		name, eventType, role, subject, body string
		err                                  error
	}{
		{"confirmed participant", model.EventEnrollmentCreated, "peserta", "Pendaftaran mentor berhasil", "Anda terdaftar pada mentor Rina untuk kategori UI/UX Design.", nil},
		{"confirmed mentor", model.EventEnrollmentCreated, "mentor", "Peserta bimbingan baru", "Aufaa kini menjadi peserta bimbingan Anda pada kategori UI/UX Design.", nil},
		{"redirected participant", model.EventEnrollmentRedirected, "peserta", "Anda dialihkan ke mentor lain", "Mentor pilihan Anda, Sari, sudah penuh. Anda dialihkan ke Rina pada kategori UI/UX Design.", nil},
		{"redirected mentor", model.EventEnrollmentRedirected, "mentor", "Peserta bimbingan baru (pengalihan)", "Aufaa dialihkan kepada Anda dari mentor lain pada kategori UI/UX Design.", nil},
		{"unknown event", "invalid", "peserta", "", "", errUnknownEvent},
		{"unknown role", model.EventEnrollmentCreated, "admin", "", "", errUnknownRecipientRole},
	} {
		t.Run(tc.name, func(t *testing.T) {
			subject, body, err := BuildMessage(tc.eventType, tc.role, event)
			if subject != tc.subject || body != tc.body || !errors.Is(err, tc.err) {
				t.Fatalf("BuildMessage = (%q, %q, %v), want (%q, %q, %v)", subject, body, err, tc.subject, tc.body, tc.err)
			}
		})
	}
}
