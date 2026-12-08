package service

import (
	"context"
	"log/slog"
	"time"
)

type NotificationWorker struct {
	relay    *OutboxRelay
	logger   *slog.Logger
	interval time.Duration
}

func NewNotificationWorker(relay *OutboxRelay, logger *slog.Logger, interval time.Duration) *NotificationWorker {
	if logger == nil {
		logger = slog.Default()
	}
	if interval <= 0 {
		interval = 500 * time.Millisecond
	}
	return &NotificationWorker{
		relay:    relay,
		logger:   logger,
		interval: interval,
	}
}

func (w *NotificationWorker) Run(ctx context.Context) error {
	w.logger.Info("notification worker started", "poll_interval", w.interval.String())
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	// Proses batch awal saat mulai.
	if _, err := w.relay.ProcessBatch(ctx); err != nil && ctx.Err() == nil {
		w.logger.Error("initial outbox batch failed", "err", err)
	}

	for {
		select {
		case <-ctx.Done():
			w.logger.Info("notification worker stopping")
			return nil
		case <-ticker.C:
			if _, err := w.relay.ProcessBatch(ctx); err != nil && ctx.Err() == nil {
				w.logger.Error("outbox batch failed", "err", err)
			}
		}
	}
}
