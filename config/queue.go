package config

import (
	"context"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"
)

func NewAsynqRedisOpt(addr, password string, db int) asynq.RedisClientOpt {
	return asynq.RedisClientOpt{
		Addr:     addr,
		Password: password,
		DB:       db,
	}
}

func NewAsynqServer(opt asynq.RedisClientOpt, concurrency int, logger *slog.Logger) *asynq.Server {
	if concurrency < 1 {
		concurrency = 1
	}

	return asynq.NewServer(opt, asynq.Config{
		Concurrency: concurrency,
		Queues:      map[string]int{"default": 1},
		RetryDelayFunc: func(n int, _ error, _ *asynq.Task) time.Duration {
			d := n + 1
			return time.Duration(d*d) * time.Second
		},
		ErrorHandler: asynq.ErrorHandlerFunc(func(_ context.Context, task *asynq.Task, err error) {
			logger.Error("asynq task failed", "type", task.Type(), "err", err)
		}),
	})
}
