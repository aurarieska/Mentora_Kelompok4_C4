package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"

	"mentora/app/model"
	"mentora/app/repository"
)

type notificationQueue interface {
	EnqueueContext(context.Context, *asynq.Task, ...asynq.Option) (*asynq.TaskInfo, error)
}

type OutboxRelay struct {
	txManager  *repository.TxManager
	outboxRepo *repository.OutboxRepository
	queue      notificationQueue
	logger     *slog.Logger
	batchSize  int
}

func NewOutboxRelay(txManager *repository.TxManager, outboxRepo *repository.OutboxRepository, queue notificationQueue, logger *slog.Logger, batchSize int) *OutboxRelay {
	return &OutboxRelay{txManager: txManager, outboxRepo: outboxRepo, queue: queue, logger: logger, batchSize: batchSize}
}

func (r *OutboxRelay) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if _, err := r.ProcessBatch(ctx); err != nil && ctx.Err() == nil {
			r.logger.Error("outbox batch failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (r *OutboxRelay) ProcessBatch(ctx context.Context) (int, error) {
	processed := 0
	err := r.txManager.WithTxOnce(ctx, func(tx pgx.Tx) error {
		outbox := r.outboxRepo.WithTx(tx)
		events, err := outbox.FetchPendingBatch(ctx, r.batchSize)
		if err != nil {
			return err
		}
		for _, event := range events {
			if err := r.enqueue(ctx, event); err != nil {
				if !errors.Is(err, asynq.SkipRetry) {
					return err
				}
				r.logger.Error("invalid outbox event", "outbox_id", event.ID, "err", err)
				// Finalize malformed events so they cannot block the relay on every poll.
			}
			if err := outbox.MarkPublished(ctx, event.ID); err != nil {
				return err
			}
			processed++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return processed, nil
}

func (r *OutboxRelay) enqueue(ctx context.Context, event model.OutboxEvent) error {
	var payload model.EnrollmentEvent
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("decode outbox %d: %v: %w", event.ID, err, asynq.SkipRetry)
	}
	switch event.EventType {
	case model.EventEnrollmentCreated, model.EventEnrollmentRedirected:
	default:
		return fmt.Errorf("outbox %d: %w: %w", event.ID, errUnknownEvent, asynq.SkipRetry)
	}
	if payload.ParticipantID <= 0 || payload.MentorUserID <= 0 || payload.ParticipantID == payload.MentorUserID {
		return fmt.Errorf("invalid recipients for outbox %d: %w", event.ID, asynq.SkipRetry)
	}
	for _, id := range []int{payload.ParticipantID, payload.MentorUserID} {
		job, err := json.Marshal(model.NotificationJob{OutboxID: event.ID, UserID: id, EventType: event.EventType, Event: payload})
		if err != nil {
			return err
		}
		_, err = r.queue.EnqueueContext(ctx, asynq.NewTask(notificationTaskType, job),
			asynq.TaskID(fmt.Sprintf("notif:%d:%d", event.ID, id)), asynq.MaxRetry(5), asynq.Retention(24*time.Hour))
		if err != nil && !errors.Is(err, asynq.ErrTaskIDConflict) {
			return err
		}
	}
	return nil
}
