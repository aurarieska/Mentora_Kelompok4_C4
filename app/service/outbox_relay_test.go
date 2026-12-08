package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/hibiken/asynq"

	"mentora/app/model"
)

type testNotificationQueue struct {
	ids  []string
	jobs []model.NotificationJob
}

func (q *testNotificationQueue) EnqueueContext(_ context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error) {
	var job model.NotificationJob
	if err := json.Unmarshal(task.Payload(), &job); err != nil {
		return nil, err
	}
	q.jobs = append(q.jobs, job)
	q.ids = append(q.ids, opts[0].Value().(string))
	if opts[1].Value() != 5 {
		return nil, errors.New("expected five retries")
	}
	if len(q.jobs) == 1 {
		return nil, asynq.ErrTaskIDConflict
	}
	return nil, nil
}

func TestRelayEnqueuesBothRecipientsAfterTaskIDConflict(t *testing.T) {
	queue := &testNotificationQueue{}
	relay := &OutboxRelay{queue: queue}
	event := model.OutboxEvent{ID: 8, EventType: model.EventEnrollmentCreated, Payload: json.RawMessage(`{"participant_id":2,"mentor_user_id":4}`)}
	if err := relay.enqueue(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if len(queue.ids) != 2 || queue.ids[0] != "notif:8:2" || queue.ids[1] != "notif:8:4" {
		t.Fatalf("unexpected task IDs: %v", queue.ids)
	}
	if queue.jobs[0].UserID != 2 || queue.jobs[1].UserID != 4 {
		t.Fatalf("unexpected jobs: %+v", queue.jobs)
	}
}

func TestNotificationInvalidPayloadSkipsRetry(t *testing.T) {
	worker := &NotificationWorker{}
	err := worker.HandleSend(context.Background(), asynq.NewTask(notificationTaskType, []byte("{")))
	if !errors.Is(err, asynq.SkipRetry) {
		t.Fatalf("expected SkipRetry, got %v", err)
	}
}

func TestNotificationRedirectedMentorAndUnknownEvent(t *testing.T) {
	job := model.NotificationJob{UserID: 4, EventType: model.EventEnrollmentRedirected, Event: model.EnrollmentEvent{MentorUserID: 4, ParticipantID: 2}}
	subject, _, err := BuildMessage(job.EventType, "mentor", job.Event)
	if err != nil || subject != "Peserta bimbingan baru (pengalihan)" {
		t.Fatalf("message=%+v err=%v", subject, err)
	}
	job.EventType = "invalid"
	if _, _, err := BuildMessage(job.EventType, "mentor", job.Event); !errors.Is(err, errUnknownEvent) {
		t.Fatalf("expected unknown event, got %v", err)
	}
}
