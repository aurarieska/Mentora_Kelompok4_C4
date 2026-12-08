package helper

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sync/atomic"
	"time"
)

var ErrPermanentDelivery = errors.New("permanent delivery failure")
var errSimulatedDelivery = errors.New("simulated temporary delivery failure")

type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

type LogMailer struct {
	delay     time.Duration
	failEvery uint64
	calls     atomic.Uint64
}

func NewLogMailer(delay time.Duration, failEvery int) *LogMailer {
	return &LogMailer{
		delay:     max(0, delay),
		failEvery: uint64(max(0, failEvery)),
	}
}

func (m *LogMailer) Send(ctx context.Context, to, subject, body string) error {
	if to == "" {
		return ErrPermanentDelivery
	}
	timer := time.NewTimer(m.delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
	}
	if m.failEvery != 0 && m.calls.Add(1)%m.failEvery == 0 {
		return errSimulatedDelivery
	}
	if err := os.MkdirAll("logs", 0o750); err != nil {
		return err
	}
	file, err := os.OpenFile("logs/mail.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	writeErr := json.NewEncoder(file).Encode(map[string]string{"to": to, "subject": subject, "body": body})
	return errors.Join(writeErr, file.Close())
}
