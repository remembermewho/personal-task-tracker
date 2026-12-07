package store

import (
	"context"
	"fmt"
	"time"
)

type Session struct {
	ID         int64
	UserID     int64
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

func (s *Store) CreateSession(ctx context.Context, userID int64, tokenHash, userAgent, ip string, now, expiresAt time.Time) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO sessions (user_id, token_hash, user_agent, ip, created_at, last_seen_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $5, $6)
		RETURNING id`, userID, tokenHash, userAgent, ip, now, expiresAt).Scan(&id)
	return id, err
}

func (s *Store) SessionWithUser(ctx context.Context, tokenHash string, now time.Time) (Session, User, error) {
	var sess Session
	var u User
	err := s.pool.QueryRow(ctx, `
		SELECT s.id, s.user_id, s.last_seen_at, s.expires_at, `+userColumns+`
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > $2`, tokenHash, now,
	).Scan(append([]any{&sess.ID, &sess.UserID, &sess.LastSeenAt, &sess.ExpiresAt}, u.scanTargets()...)...)
	if err != nil {
		return Session{}, User{}, notFound(err)
	}
	return sess, u, nil
}

func (s *Store) TouchSession(ctx context.Context, sessionID int64, now, expiresAt time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE sessions SET last_seen_at = $2, expires_at = $3 WHERE id = $1`,
		sessionID, now, expiresAt)
	return err
}

func (s *Store) DeleteSession(ctx context.Context, sessionID int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE id = $1`, sessionID)
	return err
}

func (s *Store) DeleteUserSessions(ctx context.Context, userID int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID)
	return err
}

func (s *Store) DeleteOtherSessions(ctx context.Context, userID, keepSessionID int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND id <> $2`, userID, keepSessionID)
	return err
}

const expiredCodesGrace = 24 * time.Hour

func (s *Store) DeleteExpired(ctx context.Context, now time.Time) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= $1`, now); err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM one_time_codes WHERE expires_at <= $1`, now.Add(-expiredCodesGrace)); err != nil {
		return fmt.Errorf("delete expired one-time codes: %w", err)
	}
	return nil
}
