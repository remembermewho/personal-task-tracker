package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	CodeTelegramLink  = "tg_link"
	CodePasswordReset = "password_reset"
)

func (s *Store) CreateCode(ctx context.Context, userID int64, codeHash, kind string, now, expiresAt time.Time) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM one_time_codes WHERE user_id = $1 AND kind = $2 AND used_at IS NULL`, userID, kind)
		if err != nil {
			return fmt.Errorf("drop old codes: %w", err)
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO one_time_codes (user_id, code_hash, kind, expires_at, created_at)
			VALUES ($1, $2, $3, $4, $5)`, userID, codeHash, kind, expiresAt, now)
		if err != nil {
			return fmt.Errorf("insert code: %w", err)
		}
		return nil
	})
}

func consumeCode(ctx context.Context, tx pgx.Tx, codeHash, kind string, now time.Time) (int64, error) {
	var userID int64
	err := tx.QueryRow(ctx, `
		UPDATE one_time_codes SET used_at = $3
		WHERE code_hash = $1 AND kind = $2 AND used_at IS NULL AND expires_at > $3
		RETURNING user_id`, codeHash, kind, now).Scan(&userID)
	return userID, notFound(err)
}

func (s *Store) ConsumeCode(ctx context.Context, codeHash, kind string, now time.Time) (int64, error) {
	var userID int64
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		userID, err = consumeCode(ctx, tx, codeHash, kind, now)
		return err
	})
	return userID, err
}

func (s *Store) ResetPasswordWithCode(ctx context.Context, codeHash, passwordHash string, now time.Time) (int64, error) {
	var userID int64
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		userID, err = consumeCode(ctx, tx, codeHash, CodePasswordReset, now)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE users
			SET password_hash = $2, must_change_password = false, failed_login_count = 0, locked_until = NULL, updated_at = now()
			WHERE id = $1`, userID, passwordHash)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID)
		return err
	})
	return userID, err
}
