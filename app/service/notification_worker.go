package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/helper"
)

const notificationTaskType = "notification:send"

type NotificationWorker struct {
	txManager     *repository.TxManager
	notifications *repository.NotificationRepository
	users         *repository.UserRepository
	mailer        helper.Mailer
}

func NewNotificationWorker(txManager *repository.TxManager, notifications *repository.NotificationRepository, users *repository.UserRepository, mailer helper.Mailer) *NotificationWorker {
	return &NotificationWorker{txManager: txManager, notifications: notifications, users: users, mailer: mailer}
}

func (w *NotificationWorker) Register(mux *asynq.ServeMux) {
	mux.HandleFunc(notificationTaskType, w.HandleSend)
}

func (w *NotificationWorker) HandleSend(ctx context.Context, task *asynq.Task) error {
	var job model.NotificationJob
	if err := json.Unmarshal(task.Payload(), &job); err != nil {
		return fmt.Errorf("decode notification: %v: %w", err, asynq.SkipRetry)
	}
	if job.OutboxID <= 0 || job.UserID <= 0 || (job.UserID != job.Event.ParticipantID && job.UserID != job.Event.MentorUserID) {
		return fmt.Errorf("invalid notification recipient: %w", asynq.SkipRetry)
	}
	recipient, err := w.users.FindByID(ctx, job.UserID)
	if errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("notification recipient missing: %w", asynq.SkipRetry)
	}
	if err != nil {
		return err
	}
	role := "peserta"
	if job.UserID == job.Event.MentorUserID {
		role = "mentor"
	}
	subject, body, err := BuildMessage(job.EventType, role, job.Event)
	if err != nil {
		return fmt.Errorf("build notification: %w: %w", err, asynq.SkipRetry)
	}
	return w.txManager.WithTxOnce(ctx, func(tx pgx.Tx) error {
		notifications := w.notifications.WithTx(tx)
		id, err := notifications.Claim(ctx, job.OutboxID, job.UserID, subject, body)
		if err != nil || id == 0 {
			return err
		}
		if err := w.mailer.Send(ctx, recipient.Email, subject, body); err != nil {
			if errors.Is(err, helper.ErrPermanentDelivery) {
				return fmt.Errorf("deliver notification: %w: %w", err, asynq.SkipRetry)
			}
			return err
		}
		return notifications.UpdateSent(ctx, id)
	})
}
