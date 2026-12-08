package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"mentora/app/model"
	"mentora/app/repository"
	"mentora/helper"
)

type OutboxRelay struct {
	txManager  *repository.TxManager
	outboxRepo *repository.OutboxRepository
	notifRepo  *repository.NotificationRepository
	mailer     helper.Mailer
	logger     *slog.Logger
	batchSize  int
	maxAttempt int
	backoff    time.Duration
}

func NewOutboxRelay(
	txManager *repository.TxManager,
	outboxRepo *repository.OutboxRepository,
	notifRepo *repository.NotificationRepository,
	mailer helper.Mailer,
	logger *slog.Logger,
	batchSize int,
	maxAttempts int,
	baseBackoff time.Duration,
) *OutboxRelay {
	if logger == nil {
		logger = slog.Default()
	}
	if mailer == nil {
		mailer = helper.NewLogMailer(logger)
	}
	if batchSize <= 0 {
		batchSize = 20
	}
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	if baseBackoff <= 0 {
		baseBackoff = time.Second
	}
	return &OutboxRelay{
		txManager:  txManager,
		outboxRepo: outboxRepo,
		notifRepo:  notifRepo,
		mailer:     mailer,
		logger:     logger,
		batchSize:  batchSize,
		maxAttempt: maxAttempts,
		backoff:    baseBackoff,
	}
}

func (r *OutboxRelay) ProcessBatch(ctx context.Context) (int, error) {
	var processed int

	err := r.txManager.WithTx(ctx, func(tx pgx.Tx) error {
		txOutbox := r.outboxRepo.WithTx(tx)
		txNotif := r.notifRepo.WithTx(tx)

		events, err := txOutbox.FetchPendingBatch(ctx, r.batchSize)
		if err != nil {
			return err
		}

		for _, ev := range events {
			if err := r.handleEvent(ctx, txOutbox, txNotif, ev); err != nil {
				delay := r.backoff * time.Duration(1<<min(ev.Attempts, 5))
				nextAt := time.Now().UTC().Add(delay)
				_ = txOutbox.MarkRetry(ctx, ev.ID, err.Error(), nextAt, r.maxAttempt)
				r.logger.Warn("outbox event retry scheduled",
					"outbox_id", ev.ID,
					"event_type", ev.EventType,
					"attempts", ev.Attempts+1,
					"err", err,
				)
				continue
			}

			if err := txOutbox.MarkPublished(ctx, ev.ID); err != nil {
				return err
			}
			processed++
		}
		return nil
	})
	if err != nil {
		return processed, err
	}
	return processed, nil
}

func (r *OutboxRelay) handleEvent(
	ctx context.Context,
	txOutbox *repository.OutboxRepository,
	txNotif *repository.NotificationRepository,
	ev model.OutboxEvent,
) error {
	_ = txOutbox

	switch ev.EventType {
	case model.EventEnrollmentConfirmed, model.EventEnrollmentRedirected:
		var payload model.EnrollmentEventPayload
		if err := json.Unmarshal(ev.Payload, &payload); err != nil {
			return fmt.Errorf("decode enrollment payload: %w", err)
		}

		pMsg, mMsg := BuildMessage(payload)

		for _, msg := range []NotificationMessage{pMsg, mMsg} {
			notif := &model.Notification{
				UserID:         msg.UserID,
				EnrollmentID:   payload.EnrollmentID,
				EventType:      msg.EventType,
				Title:          msg.Title,
				Body:           msg.Body,
				IdempotencyKey: msg.IdempotencyKey,
			}
			inserted, err := txNotif.CreateIdempotent(ctx, notif)
			if err != nil {
				return fmt.Errorf("insert notification %s: %w", msg.IdempotencyKey, err)
			}
			if inserted && msg.RecipientEmail != "" {
				if err := r.mailer.Send(ctx, msg.RecipientEmail, msg.Title, msg.Body); err != nil {
					return fmt.Errorf("send mail to %s: %w", msg.RecipientEmail, err)
				}
			}
		}
		return nil

	default:
		return fmt.Errorf("unsupported event type: %s", ev.EventType)
	}
}
