package config

import (
	"fmt"
	"time"

	"github.com/hibiken/asynq"
)

type QueueConfig struct {
	Redis        asynq.RedisClientOpt
	Concurrency  int
	PollInterval time.Duration
	BatchSize    int
}

func LoadQueueConfig() QueueConfig {
	return QueueConfig{
		Redis: asynq.RedisClientOpt{
			Addr:     GetEnv("REDIS_ADDR", "localhost:6379"),
			Password: GetEnv("REDIS_PASSWORD", ""),
			DB:       GetEnvInt("REDIS_DB", 0),
		},
		Concurrency:  GetEnvInt("WORKER_CONCURRENCY", 5),
		PollInterval: time.Duration(max(1, GetEnvInt("RELAY_INTERVAL_MS", 1000))) * time.Millisecond,
		BatchSize:    max(1, GetEnvInt("RELAY_BATCH", 100)),
	}
}

func (c QueueConfig) Validate(maxConns int) error {
	if c.Concurrency < 1 || c.Concurrency >= maxConns {
		return fmt.Errorf("WORKER_CONCURRENCY must be positive and less than DB_MAX_CONNS")
	}
	return nil
}
