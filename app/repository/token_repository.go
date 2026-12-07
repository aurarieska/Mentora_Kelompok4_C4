package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"mentora/app/model"
)

type TokenRepository struct {
	db DBTX
}

func NewTokenRepository(db DBTX) *TokenRepository {
	return &TokenRepository{db: db}
}

func (r *TokenRepository) WithTx(tx pgx.Tx) *TokenRepository {
	return &TokenRepository{db: tx}
}

func (r *TokenRepository) Create(ctx context.Context, userID int, tokenHash string, expiresAt time.Time) error {
	const q = `INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`
	_, err := r.db.Exec(ctx, q, userID, tokenHash, expiresAt)
	return mapPgError(err)
}

func (r *TokenRepository) RevokeIfActive(ctx context.Context, tokenHash string) (*model.RefreshToken, error) {
	const q = `
		UPDATE refresh_tokens
		SET revoked = true
		WHERE token_hash = $1 AND NOT revoked AND expires_at > now()
		RETURNING id, user_id, token_hash, expires_at, revoked, created_at`

	var rt model.RefreshToken
	err := r.db.QueryRow(ctx, q, tokenHash).Scan(
		&rt.ID, &rt.UserID, &rt.TokenHash, &rt.ExpiresAt, &rt.Revoked, &rt.CreatedAt,
	)
	if err != nil {
		return nil, mapPgError(err)
	}
	return &rt, nil
}

func (r *TokenRepository) RevokeByHashAndUser(ctx context.Context, tokenHash string, userID int) error {
	const q = `
		UPDATE refresh_tokens
		SET revoked = true
		WHERE token_hash = $1 AND user_id = $2 AND NOT revoked
		RETURNING id`

	var id int
	err := r.db.QueryRow(ctx, q, tokenHash, userID).Scan(&id)
	return mapPgError(err)
}
