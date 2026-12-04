package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type TelegramLink struct {
	UserID   int64
	ChatID   int64
	Username *string
	LinkedAt time.Time
}

func (s *Store) TelegramLinkByUser(ctx context.Context, userID int64) (TelegramLink, error) {
	var l TelegramLink
	err := s.pool.QueryRow(ctx, `
		SELECT user_id, chat_id, username, linked_at FROM telegram_links WHERE user_id = $1`, userID,
	).Scan(&l.UserID, &l.ChatID, &l.Username, &l.LinkedAt)
	return l, notFound(err)
}

func (s *Store) UserByChatID(ctx context.Context, chatID int64) (User, error) {
	return scanUser(s.pool.QueryRow(ctx, `
		SELECT `+userColumns+`
		FROM telegram_links tl
		JOIN users u ON u.id = tl.user_id
		WHERE tl.chat_id = $1`, chatID))
}

func (s *Store) LinkTelegramWithCode(ctx context.Context, codeHash string, chatID int64, username *string, now time.Time) (User, error) {
	var userID int64
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		userID, err = consumeCode(ctx, tx, codeHash, CodeTelegramLink, now)
		if err != nil {
			return err
		}
		var owner int64
		err = tx.QueryRow(ctx, `SELECT user_id FROM telegram_links WHERE chat_id = $1`, chatID).Scan(&owner)
		if err == nil && owner != userID {
			return ErrChatLinkedElsewhere
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO telegram_links (user_id, chat_id, username, linked_at)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (user_id) DO UPDATE SET chat_id = EXCLUDED.chat_id, username = EXCLUDED.username, linked_at = EXCLUDED.linked_at`,
			userID, chatID, username, now)
		return err
	})
	if err != nil {
		return User{}, err
	}
	return s.UserByID(ctx, userID)
}

func (s *Store) UnlinkTelegram(ctx context.Context, userID int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM telegram_links WHERE user_id = $1`, userID)
	return err
}

func (s *Store) UnlinkChat(ctx context.Context, chatID int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM telegram_links WHERE chat_id = $1`, chatID)
	return err
}
