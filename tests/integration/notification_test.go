//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hibiken/asynq"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/app/service"
)

type recordedMail struct{ to, subject, body string }
type recordingMailer struct {
	mu   sync.Mutex
	sent []recordedMail
}

func (m *recordingMailer) Send(_ context.Context, to, subject, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, recordedMail{to, subject, body})
	return nil
}
func (m *recordingMailer) delivered() []recordedMail {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]recordedMail(nil), m.sent...)
}
func (f *fixture) notificationWorker(mailer *recordingMailer) *service.NotificationWorker {
	return service.NewNotificationWorker(repository.NewTxManager(f.db), repository.NewNotificationRepository(f.db), repository.NewUserRepository(f.db), mailer)
}
func (f *fixture) relayNotifications(t *testing.T) (*service.OutboxRelay, *recordingMailer) {
	t.Helper()
	marker, err := f.redis.Get(t.Context(), "mentora:integration:marker").Result()
	if err != nil || marker != "mentora disposable integration" {
		t.Fatal("dedicated Redis marker is missing")
	}
	index, err := f.redis.Incr(t.Context(), "mentora:integration:next-db").Result()
	if err != nil || index < 1 || index >= 64 {
		t.Fatal("no unused Redis test database; recreate dedicated Redis with 64 databases")
	}
	redisOpts := asynq.RedisClientOpt{Addr: f.redis.Options().Addr, DB: int(index)}
	queue := asynq.NewClient(redisOpts)
	t.Cleanup(func() {
		if err := queue.Close(); err != nil {
			t.Error(err)
		}
	})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := asynq.NewServer(redisOpts, asynq.Config{Concurrency: 2, TaskCheckInterval: 50 * time.Millisecond})
	mailer := &recordingMailer{}
	mux := asynq.NewServeMux()
	f.notificationWorker(mailer).Register(mux)
	if err := server.Start(mux); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Shutdown)
	return service.NewOutboxRelay(repository.NewTxManager(f.db), repository.NewOutboxRepository(f.db), queue, logger, 10), mailer
}
func (f *fixture) waitForDeliveries(t *testing.T, want int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()
	for {
		var sent int
		err := f.db.QueryRow(ctx, "SELECT count(*) FROM notifications WHERE sent_at IS NOT NULL").Scan(&sent)
		if err != nil {
			t.Fatalf("read delivered notification count: %v", err)
		}
		if sent == want {
			return
		}
		if sent > want {
			t.Fatalf("sent notifications = %d, want %d", sent, want)
		}
		select {
		case <-ctx.Done():
			t.Fatalf("sent notifications = %d, want %d: %v", sent, want, ctx.Err())
		case <-ticker.C:
		}
	}
}
func (f *fixture) myNotifications(t *testing.T, token string) []model.Notification {
	t.Helper()
	response := f.send("GET", "/notifications/mine", token, nil, "")
	response.expect(t, 200, "")
	return dataOf[[]model.Notification](t, response)
}
func TestNotification_ClaimedOnceEach(t *testing.T) {
	f := newFixture(t)
	cat := f.category(t, "Notification Claim Fixture")
	mentor, _ := f.mentor(t, "Claim Mentor", cat, 10)
	_, token := f.participant(t, "Claim Participant")
	f.enroll(cat, mentor, token).expect(t, 201, "")
	var id int64
	var eventType string
	var payload []byte
	if err := f.db.QueryRow(t.Context(), "SELECT id,event_type,payload FROM outbox").Scan(&id, &eventType, &payload); err != nil {
		t.Fatal(err)
	}
	var event model.EnrollmentEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		t.Fatal(err)
	}
	mailer := &recordingMailer{}
	worker := f.notificationWorker(mailer)
	for _, userID := range []int{event.ParticipantID, event.MentorUserID} {
		job, err := json.Marshal(model.NotificationJob{OutboxID: id, UserID: userID, EventType: eventType, Event: event})
		if err != nil {
			t.Fatal(err)
		}
		for attempt := 1; attempt <= 2; attempt++ {
			if err := worker.HandleSend(t.Context(), asynq.NewTask("notification:send", job)); err != nil {
				t.Fatalf("HandleSend replay %d: %v", attempt, err)
			}
		}
		if n := scalar[int](t, f, "SELECT count(*) FROM notifications WHERE outbox_id=$1 AND user_id=$2 AND sent_at IS NOT NULL", id, userID); n != 1 {
			t.Fatalf("sent rows for %d = %d", userID, n)
		}
	}
	deliveries := mailer.delivered()
	if len(deliveries) != 2 || deliveries[0].to != event.ParticipantEmail || deliveries[1].to != event.MentorEmail {
		t.Fatalf("expected one delivery to each recipient, got %d", len(deliveries))
	}
}
func TestNotification_PesertaAndMentorEach(t *testing.T) {
	f := newFixture(t)
	relay, mailer := f.relayNotifications(t)
	cat := f.category(t, "Notification Delivery Fixture")
	mentor, mentorToken := f.mentor(t, "Delivery Mentor", cat, 10)
	_, participantToken := f.participant(t, "Delivery Participant")
	f.enroll(cat, mentor, participantToken).expect(t, 201, "")
	if n, err := relay.ProcessBatch(t.Context()); err != nil || n != 1 {
		t.Fatalf("relay published %d events: %v", n, err)
	}
	f.waitForDeliveries(t, 2)
	participantNotes := f.myNotifications(t, participantToken)
	mentorNotes := f.myNotifications(t, mentorToken)
	if len(participantNotes) != 1 || len(mentorNotes) != 1 || len(mailer.delivered()) != 2 ||
		participantNotes[0].Title != "Pendaftaran mentor berhasil" || mentorNotes[0].Title != "Peserta bimbingan baru" ||
		!strings.Contains(participantNotes[0].Body, "Delivery Mentor") || !strings.Contains(mentorNotes[0].Body, "Delivery Participant") {
		t.Fatalf("unexpected participant or mentor notifications: %v / %v", participantNotes, mentorNotes)
	}
}
func TestNotification_RedirectedMentionsBoth(t *testing.T) {
	f := newFixture(t)
	relay, mailer := f.relayNotifications(t)
	cat, chosen, _, alternate := setupRedirect(t, f, 2, 4)
	_, participantToken := f.participant(t, "Redirect Delivery Participant")
	assignedUser := scalar[int](t, f, "SELECT user_id FROM mentors WHERE id=$1", alternate)
	mentorToken := f.token(t, assignedUser, "mentor")
	r := f.enroll(cat, chosen, participantToken)
	r.expect(t, 201, "")
	if data := dataOf[model.EnrollmentResult](t, r); !data.Redirected || data.Mentor.ID != alternate {
		t.Fatalf("unexpected redirect: %+v", data)
	}
	if n, err := relay.ProcessBatch(t.Context()); err != nil || n != 1 {
		t.Fatalf("relay published %d events: %v", n, err)
	}
	f.waitForDeliveries(t, 2)
	p, m := f.myNotifications(t, participantToken), f.myNotifications(t, mentorToken)
	if len(p) != 1 || len(m) != 1 || len(mailer.delivered()) != 2 ||
		!strings.Contains(p[0].Body, "Requested Mentor") || !strings.Contains(p[0].Body, "Second Alternative") ||
		m[0].Title != "Peserta bimbingan baru (pengalihan)" || !strings.Contains(m[0].Body, "Redirect Delivery Participant") {
		t.Fatalf("unexpected redirected notifications: %v / %v", p, m)
	}
}
func TestNotification_RejectedNoOutbox(t *testing.T) {
	f := newFixture(t)
	relay, mailer := f.relayNotifications(t)
	cat := f.category(t, "Notification Rejection Fixture")
	mentor, _ := f.mentor(t, "Full Notification Mentor", cat, 1)
	existing, _ := f.participant(t, "Existing Notification Participant")
	f.seedEnrollment(t, existing, cat, mentor)
	_, token := f.participant(t, "Rejected Notification Participant")
	f.enroll(cat, mentor, token).expect(t, 409, "CATEGORY_FULL")
	if n, err := relay.ProcessBatch(t.Context()); err != nil || n != 0 {
		t.Fatalf("relay processed rejected request: %d, %v", n, err)
	}
	if scalar[int](t, f, "SELECT count(*) FROM outbox") != 0 || scalar[int](t, f, "SELECT count(*) FROM notifications") != 0 || len(mailer.delivered()) != 0 {
		t.Fatal("rejected request produced notification work")
	}
}
