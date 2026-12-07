package main

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/hibiken/asynq"

	"mentora/config"
)

func startWorker(ctx context.Context, logger *slog.Logger, redisOpt asynq.RedisClientOpt, concurrency, dbMaxConns int) error {
	if concurrency >= dbMaxConns {
		logger.Warn("WORKER_CONCURRENCY should be less than DB_MAX_CONNS",
			"worker_concurrency", concurrency,
			"db_max_conns", dbMaxConns,
		)
	}

	srv := config.NewAsynqServer(redisOpt, concurrency, logger)
	mux := asynq.NewServeMux()
	mux.HandleFunc("notification:send", func(_ context.Context, _ *asynq.Task) error {
		return fmt.Errorf("notification handler requires Push 8 implementation: %w", asynq.SkipRetry)
	})

	if err := srv.Start(mux); err != nil {
		return fmt.Errorf("start asynq server: %w", err)
	}

	logger.Info("worker started", "concurrency", concurrency)
	<-ctx.Done()
	logger.Info("shutting down worker")
	srv.Shutdown()
	return nil
}
