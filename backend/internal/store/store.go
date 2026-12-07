package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound            = errors.New("not found")
	ErrLoginTaken          = errors.New("login already taken")
	ErrChatLinkedElsewhere = errors.New("telegram chat is linked to another user")
	ErrInboxProtected      = errors.New("inbox project is protected")
	ErrInboxPersonal       = errors.New("inbox project cannot be shared")
	ErrForbidden           = errors.New("only the project owner can do this")
	ErrNotShared           = errors.New("project is not shared")
	ErrHasMembers          = errors.New("project still has members")
	ErrUserNotFound        = errors.New("user not found")
	ErrSelf                = errors.New("cannot add yourself")
	ErrAlreadyMember       = errors.New("user is already a member")
	ErrMembersLimit        = errors.New("too many members")
	ErrOwnerCannotLeave    = errors.New("owner cannot leave the project")
	ErrInviteInvalid       = errors.New("invite is invalid")
	ErrAssigneeNotMember   = errors.New("assignee is not a project member")
)

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *Store) inTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

type Optional[T any] struct {
	Set   bool
	Value *T
}

func (o *Optional[T]) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

func Some[T any](v T) Optional[T] {
	return Optional[T]{Set: true, Value: &v}
}
