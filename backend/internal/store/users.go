package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/remembermewho/personal-task-tracker/backend/internal/db"
	"github.com/remembermewho/personal-task-tracker/backend/internal/plans"
)

const (
	RoleAdmin = "admin"
	RoleUser  = "user"

	InboxProjectName = "Входящие"
	InboxColor       = "#64748b"
)

type User struct {
	ID                 int64      `json:"id"`
	Login              string     `json:"login"`
	PasswordHash       string     `json:"-"`
	Name               string     `json:"name"`
	Role               string     `json:"role"`
	IsBlocked          bool       `json:"is_blocked"`
	MustChangePassword bool       `json:"must_change_password"`
	Timezone           string     `json:"timezone"`
	DigestEnabled      bool       `json:"digest_enabled"`
	DigestTime         string     `json:"digest_time"`
	Theme              string     `json:"theme"`
	Accent             string     `json:"accent"`
	Font               string     `json:"font"`
	TextSize           string     `json:"text_size"`
	NotifyAssigned     bool       `json:"notify_assigned"`
	NotifyDone         bool       `json:"notify_done"`
	Plan               string     `json:"plan"`
	PlanExpiresAt      *time.Time `json:"plan_expires_at"`
	PlanWarnedAt       *time.Time `json:"-"`
	LastDigestDate     *string    `json:"-"`
	FailedLoginCount   int        `json:"-"`
	LockedUntil        *time.Time `json:"-"`
	LastLoginAt        *time.Time `json:"last_login_at"`
	CreatedAt          time.Time  `json:"created_at"`
}

func (u User) IsAdmin() bool {
	return u.Role == RoleAdmin
}

func (u User) EffectivePlan() string {
	return plans.Effective(u.Plan, u.IsAdmin())
}

const userColumns = `u.id, u.login, u.password_hash, u.name, u.role, u.is_blocked, u.must_change_password,
	u.timezone, u.digest_enabled, to_char(u.digest_time, 'HH24:MI'), to_char(u.last_digest_date, 'YYYY-MM-DD'),
	u.theme, u.accent, u.font, u.text_size, u.notify_assigned, u.notify_done,
	u.plan, u.plan_expires_at, u.plan_warned_at, u.failed_login_count, u.locked_until, u.last_login_at, u.created_at`

func (u *User) scanTargets() []any {
	return []any{&u.ID, &u.Login, &u.PasswordHash, &u.Name, &u.Role, &u.IsBlocked, &u.MustChangePassword,
		&u.Timezone, &u.DigestEnabled, &u.DigestTime, &u.LastDigestDate,
		&u.Theme, &u.Accent, &u.Font, &u.TextSize, &u.NotifyAssigned, &u.NotifyDone,
		&u.Plan, &u.PlanExpiresAt, &u.PlanWarnedAt, &u.FailedLoginCount, &u.LockedUntil, &u.LastLoginAt, &u.CreatedAt}
}

func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(u.scanTargets()...)
	return u, notFound(err)
}

type NewUser struct {
	Login              string
	Name               string
	PasswordHash       string
	Role               string
	MustChangePassword bool
	Timezone           string
	Plan               string
	PlanExpiresAt      *time.Time
}

func (s *Store) CreateUser(ctx context.Context, nu NewUser) (User, error) {
	var id int64
	plan := nu.Plan
	if plan == "" {
		plan = plans.Basic
	}
	if nu.Role == RoleAdmin {
		plan = plans.Unlimited
	}
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO users (login, name, password_hash, role, must_change_password, timezone, plan, plan_expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING id`,
			nu.Login, nu.Name, nu.PasswordHash, nu.Role, nu.MustChangePassword, nu.Timezone, plan, nu.PlanExpiresAt,
		).Scan(&id)
		if err != nil {
			if db.IsUniqueViolation(err) {
				return ErrLoginTaken
			}
			return fmt.Errorf("insert user: %w", err)
		}
		_, err = tx.Exec(ctx, `
			WITH inbox AS (
				INSERT INTO projects (user_id, name, color, is_inbox, position)
				VALUES ($1, $2, $3, true, 0)
				RETURNING id
			)
			INSERT INTO project_members (project_id, user_id, role) SELECT id, $1, 'owner' FROM inbox`,
			id, InboxProjectName, InboxColor)
		if err != nil {
			return fmt.Errorf("insert inbox: %w", err)
		}
		return nil
	})
	if err != nil {
		return User{}, err
	}
	return s.UserByID(ctx, id)
}

func (s *Store) UserByID(ctx context.Context, id int64) (User, error) {
	return scanUser(s.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM users u WHERE u.id = $1`, id))
}

func (s *Store) UserByLogin(ctx context.Context, login string) (User, error) {
	return scanUser(s.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM users u WHERE u.login = $1`, login))
}

func (s *Store) AdminExists(ctx context.Context) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE role = 'admin')`).Scan(&exists)
	return exists, err
}

func (s *Store) SetLoginFailure(ctx context.Context, userID int64, count int, lockedUntil *time.Time) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE users SET failed_login_count = $2, locked_until = $3 WHERE id = $1`,
		userID, count, lockedUntil)
	return err
}

func (s *Store) SetLoginSuccess(ctx context.Context, userID int64, now time.Time) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE users SET failed_login_count = 0, locked_until = NULL, last_login_at = $2 WHERE id = $1`,
		userID, now)
	return err
}

func (s *Store) UpdatePassword(ctx context.Context, userID int64, hash string, mustChange bool) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE users
		SET password_hash = $2, must_change_password = $3, failed_login_count = 0, locked_until = NULL, updated_at = now()
		WHERE id = $1`, userID, hash, mustChange)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type ProfileUpdate struct {
	Name          *string
	Timezone      *string
	DigestEnabled *bool
	DigestTime    *string
	Theme         *string
	Accent        *string
	Font          *string
	TextSize      *string

	NotifyAssigned *bool
	NotifyDone     *bool
}

func (s *Store) UpdateProfile(ctx context.Context, userID int64, p ProfileUpdate) (User, error) {
	_, err := s.pool.Exec(ctx, `
		UPDATE users SET
			name = COALESCE($2, name),
			timezone = COALESCE($3, timezone),
			digest_enabled = COALESCE($4, digest_enabled),
			digest_time = COALESCE($5::text::time, digest_time),
			theme = COALESCE($6, theme),
			accent = COALESCE($7, accent),
			font = COALESCE($8, font),
			text_size = COALESCE($9, text_size),
			notify_assigned = COALESCE($10, notify_assigned),
			notify_done = COALESCE($11, notify_done),
			updated_at = now()
		WHERE id = $1`, userID, p.Name, p.Timezone, p.DigestEnabled, p.DigestTime, p.Theme, p.Accent, p.Font, p.TextSize,
		p.NotifyAssigned, p.NotifyDone)
	if err != nil {
		return User{}, err
	}
	return s.UserByID(ctx, userID)
}

type AdminUser struct {
	ID             int64        `json:"id"`
	Login          string       `json:"login"`
	Name           string       `json:"name"`
	Role           string       `json:"role"`
	IsBlocked      bool         `json:"is_blocked"`
	TelegramLinked bool         `json:"telegram_linked"`
	LastLoginAt    *time.Time   `json:"last_login_at"`
	CreatedAt      time.Time    `json:"created_at"`
	Plan           string       `json:"plan"`
	PlanExpiresAt  *time.Time   `json:"plan_expires_at"`
	PlanUntil      *string      `json:"plan_until"`
	Limits         plans.Limits `json:"limits"`
	Usage          Usage        `json:"usage"`
	Timezone       string       `json:"-"`
}

func (s *Store) ListUsers(ctx context.Context) ([]AdminUser, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.login, u.name, u.role, u.is_blocked, tl.user_id IS NOT NULL, u.last_login_at, u.created_at,
			u.plan, u.plan_expires_at, u.timezone,
			(SELECT count(*) FROM projects WHERE user_id = u.id AND NOT is_inbox AND NOT archived),
			(SELECT count(*) FROM projects WHERE user_id = u.id AND NOT is_inbox AND NOT archived AND is_shared),
			(SELECT count(*) FROM tasks t JOIN projects p ON p.id = t.project_id WHERE p.user_id = u.id AND t.status <> 'done')
		FROM users u
		LEFT JOIN telegram_links tl ON tl.user_id = u.id
		ORDER BY u.created_at, u.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (AdminUser, error) {
		var u AdminUser
		err := row.Scan(&u.ID, &u.Login, &u.Name, &u.Role, &u.IsBlocked, &u.TelegramLinked, &u.LastLoginAt, &u.CreatedAt,
			&u.Plan, &u.PlanExpiresAt, &u.Timezone, &u.Usage.Projects, &u.Usage.SharedProjects, &u.Usage.OpenTasks)
		u.Plan = plans.Effective(u.Plan, u.Role == RoleAdmin)
		if u.Role == RoleAdmin {
			u.PlanExpiresAt = nil
		}
		u.Limits = plans.For(u.Plan)
		return u, err
	})
}

func (s *Store) SetPlan(ctx context.Context, userID int64, plan string, expiresAt *time.Time) (User, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE users SET plan = $2, plan_expires_at = $3, plan_warned_at = NULL, updated_at = now()
		WHERE id = $1`, userID, plan, expiresAt)
	if err != nil {
		return User{}, err
	}
	if tag.RowsAffected() == 0 {
		return User{}, ErrNotFound
	}
	return s.UserByID(ctx, userID)
}

type PlanEvent struct {
	UserID    int64
	Plan      string
	ExpiresAt time.Time
	Timezone  string
	Blocked   bool
	ChatID    *int64
}

func (s *Store) ExpirePlans(ctx context.Context, now time.Time) ([]PlanEvent, error) {
	rows, err := s.pool.Query(ctx, `
		WITH expired AS (
			SELECT id, plan, plan_expires_at FROM users
			WHERE plan_expires_at <= $1 AND role <> 'admin'
			FOR UPDATE
		)
		UPDATE users u SET plan = 'basic', plan_expires_at = NULL, plan_warned_at = NULL, updated_at = now()
		FROM expired e
		WHERE u.id = e.id
		RETURNING u.id, e.plan, e.plan_expires_at, u.timezone, u.is_blocked,
			(SELECT chat_id FROM telegram_links WHERE user_id = u.id)`, now)
	if err != nil {
		return nil, err
	}
	return collectPlanEvents(rows)
}

func collectPlanEvents(rows pgx.Rows) ([]PlanEvent, error) {
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (PlanEvent, error) {
		var e PlanEvent
		err := row.Scan(&e.UserID, &e.Plan, &e.ExpiresAt, &e.Timezone, &e.Blocked, &e.ChatID)
		return e, err
	})
}

func (s *Store) PlansToWarn(ctx context.Context, now time.Time) ([]PlanEvent, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.plan, u.plan_expires_at, u.timezone, u.is_blocked,
			(SELECT chat_id FROM telegram_links WHERE user_id = u.id)
		FROM users u
		WHERE u.plan_expires_at > $1 AND u.plan_expires_at <= $2 AND u.plan_warned_at IS NULL AND u.role <> 'admin'
		ORDER BY u.id`, now, now.Add(plans.WarnBefore))
	if err != nil {
		return nil, err
	}
	return collectPlanEvents(rows)
}

func (s *Store) MarkPlanWarned(ctx context.Context, userID int64, now time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET plan_warned_at = $2 WHERE id = $1`, userID, now)
	return err
}

func (s *Store) ChatOf(ctx context.Context, userID int64) (int64, bool, error) {
	var chatID int64
	err := s.pool.QueryRow(ctx, `
		SELECT tl.chat_id FROM telegram_links tl JOIN users u ON u.id = tl.user_id
		WHERE tl.user_id = $1 AND NOT u.is_blocked`, userID).Scan(&chatID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return chatID, err == nil, err
}

func (s *Store) SetBlocked(ctx context.Context, userID int64, blocked bool) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE users SET is_blocked = $2, updated_at = now() WHERE id = $1`, userID, blocked)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if blocked {
			if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) ResetPasswordByAdmin(ctx context.Context, userID int64, hash string) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE users
			SET password_hash = $2, must_change_password = true, failed_login_count = 0, locked_until = NULL, updated_at = now()
			WHERE id = $1`, userID, hash)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		_, err = tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID)
		return err
	})
}
