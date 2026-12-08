package main

import (
	"context"
	"log/slog"

	"mentora/app/repository"
	"mentora/app/service"
	"mentora/config"
	"mentora/helper"
)

func runWorker(ctx context.Context, logger *slog.Logger, txManager *repository.TxManager, outboxRepo *repository.OutboxRepository, notifRepo *repository.NotificationRepository) error {
	qCfg := config.LoadQueueConfig()
	mailer := helper.NewLogMailer(logger)
	relay := service.NewOutboxRelay(
		txManager,
		outboxRepo,
		notifRepo,
		mailer,
		logger,
		qCfg.BatchSize,
		qCfg.MaxAttempts,
		qCfg.BaseBackoff,
	)
	worker := service.NewNotificationWorker(relay, logger, qCfg.PollInterval)
	return worker.Run(ctx)
}
