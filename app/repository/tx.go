package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// maxTxRetries sesuai MD §3.6: retry SQLSTATE 40001 (serialization failure)
// atau 40P01 (deadlock detected) maksimum 3 kali.
const maxTxRetries = 3

// TxManager membungkus pool untuk menjalankan operasi dalam transaksi.
// WithTx retry otomatis pada serialization failure / deadlock.
// WithTxOnce tanpa retry (untuk operasi dengan side-effect eksternal, misal notification worker).
type TxManager struct {
	pool *pgxpool.Pool
}

func NewTxManager(pool *pgxpool.Pool) *TxManager {
	return &TxManager{pool: pool}
}

// WithTx menjalankan fn di dalam transaksi dengan retry SQLSTATE 40001/40P01 max 3x.
func (t *TxManager) WithTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	var lastErr error
	for attempt := 1; attempt <= maxTxRetries; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err := t.runOnce(ctx, fn)
		if err == nil {
			return nil
		}
		if !isRetryable(err) {
			return err
		}
		lastErr = err
	}
	return fmt.Errorf("tx retries exhausted after %d attempts: %w", maxTxRetries, lastErr)
}

// WithTxOnce menjalankan fn di dalam transaksi tanpa retry.
// Dipakai operasi yang memiliki side-effect eksternal (mis. kirim email via mailer).
func (t *TxManager) WithTxOnce(ctx context.Context, fn func(tx pgx.Tx) error) error {
	return t.runOnce(ctx, fn)
}

func (t *TxManager) runOnce(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := t.pool.Begin(ctx)
	if err != nil {
		return err
	}
	// defer tx.Rollback aman dipanggil setelah Commit (MD §12).
	defer func() { _ = tx.Rollback(ctx) }()

	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// isRetryable mengembalikan true untuk SQLSTATE 40001 / 40P01.
func isRetryable(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "40001", "40P01":
			return true
		}
	}
	return false
}
