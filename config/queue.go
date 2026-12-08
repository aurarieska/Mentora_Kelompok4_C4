package config

import "time"

type QueueConfig struct {
	PollInterval time.Duration
	BatchSize    int
	MaxAttempts  int
	BaseBackoff  time.Duration
}

func LoadQueueConfig() QueueConfig {
	pollMs := GetEnvInt("OUTBOX_POLL_INTERVAL_MS", 500)
	if pollMs < 50 {
		pollMs = 50
	}
	batch := GetEnvInt("OUTBOX_BATCH_SIZE", 20)
	if batch <= 0 {
		batch = 20
	}
	maxAttempts := GetEnvInt("OUTBOX_MAX_ATTEMPTS", 5)
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	backoffMs := GetEnvInt("OUTBOX_BASE_BACKOFF_MS", 1000)
	if backoffMs < 100 {
		backoffMs = 100
	}

	return QueueConfig{
		PollInterval: time.Duration(pollMs) * time.Millisecond,
		BatchSize:    batch,
		MaxAttempts:  maxAttempts,
		BaseBackoff:  time.Duration(backoffMs) * time.Millisecond,
	}
}
