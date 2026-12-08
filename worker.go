package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/hibiken/asynq"

	"mentora/app/repository"
	"mentora/app/service"
	"mentora/config"
	"mentora/helper"
)

func runWorker(ctx context.Context, logger *slog.Logger, qCfg config.QueueConfig, txManager *repository.TxManager, outboxRepo *repository.OutboxRepository, notifRepo *repository.NotificationRepository, userRepo *repository.UserRepository) error {
	queue := asynq.NewClient(qCfg.Redis)
	defer queue.Close()
	readyFile := config.GetEnv("WORKER_READY_FILE", "")
	if readyFile != "" {
		if err := os.Remove(readyFile); err != nil && !os.IsNotExist(err) {
			return err
		}
		defer os.Remove(readyFile)
	}
	if err := queue.Ping(); err != nil {
		return err
	}
	server := asynq.NewServer(qCfg.Redis, asynq.Config{
		Concurrency: qCfg.Concurrency,
		RetryDelayFunc: func(n int, _ error, _ *asynq.Task) time.Duration {
			return time.Duration((n+1)*(n+1)) * time.Second
		},
	})
	mux := asynq.NewServeMux()
	mailer := helper.NewLogMailer(
		time.Duration(config.GetEnvInt("MAILER_DELAY_MS", 500))*time.Millisecond,
		config.GetEnvInt("MAILER_FAIL_EVERY", 0),
	)
	service.NewNotificationWorker(txManager, notifRepo, userRepo, mailer).Register(mux)
	if err := server.Start(mux); err != nil {
		return err
	}
	defer server.Shutdown()
	if readyFile != "" {
		if err := os.WriteFile(readyFile, nil, 0o600); err != nil {
			return err
		}
	}

	relay := service.NewOutboxRelay(txManager, outboxRepo, queue, logger, qCfg.BatchSize)
	relay.Run(ctx, qCfg.PollInterval)
	return nil
}
