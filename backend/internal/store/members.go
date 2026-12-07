package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type Member struct {
	UserID   int64     `json:"user_id"`
	Name     string    `json:"name"`
	Role     string    `json:"role"`
	JoinedAt time.Time `json:"joined_at"`
}

func (s *Store) ListMembers(ctx context.Context, userID, projectID int64) ([]Member, error) {
	if _, err := s.GetProject(ctx, userID, projectID); err != nil {
		return nil, err
	}
	return listMembers(ctx, s.pool, projectID)
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func listMembers(ctx context.Context, q querier, projectID int64) ([]Member, error) {
	rows, err := q.Query(ctx, `
		SELECT m.user_id, u.name, m.role, m.joined_at
		FROM project_members m
		JOIN users u ON u.id = m.user_id
		WHERE m.project_id = $1
		ORDER BY m.role = 'owner' DESC, m.joined_at, m.user_id`, projectID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Member, error) {
		var m Member
		err := row.Scan(&m.UserID, &m.Name, &m.Role, &m.JoinedAt)
		return m, err
	})
}

func lockOwnedSharedProject(ctx context.Context, tx pgx.Tx, userID, projectID int64) (Project, error) {
	p, err := scanProject(tx.QueryRow(ctx, projectSelect+`AND p.id = $2 FOR UPDATE OF p`, userID, projectID))
	if err != nil {
		return Project{}, err
	}
	if !p.IsOwner() {
		return Project{}, ErrForbidden
	}
	if !p.IsShared {
		return Project{}, ErrNotShared
	}
	return p, nil
}

func addMember(ctx context.Context, tx pgx.Tx, projectID, userID int64, now time.Time) error {
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM project_members WHERE project_id = $1`, projectID).Scan(&count); err != nil {
		return err
	}
	if count >= MaxProjectMembers {
		return ErrMembersLimit
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO project_members (project_id, user_id, role, joined_at) VALUES ($1, $2, 'member', $3)`,
		projectID, userID, now)
	return err
}

func isMember(ctx context.Context, tx pgx.Tx, projectID, userID int64) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM project_members WHERE project_id = $1 AND user_id = $2)`, projectID, userID).Scan(&exists)
	return exists, err
}

func (s *Store) AddMemberByLogin(ctx context.Context, userID, projectID int64, login string, now time.Time) (Member, error) {
	var added Member
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		p, err := lockOwnedSharedProject(ctx, tx, userID, projectID)
		if err != nil {
			return err
		}
		var target int64
		var blocked bool
		err = tx.QueryRow(ctx, `SELECT id, is_blocked FROM users WHERE login = $1`,
			strings.ToLower(strings.TrimSpace(login))).Scan(&target, &blocked)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && blocked) {
			return ErrUserNotFound
		}
		if err != nil {
			return err
		}
		if target == userID {
			return ErrSelf
		}
		member, err := isMember(ctx, tx, p.ID, target)
		if err != nil {
			return err
		}
		if member {
			return ErrAlreadyMember
		}
		if err := addMember(ctx, tx, p.ID, target, now); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			SELECT m.user_id, u.name, m.role, m.joined_at
			FROM project_members m JOIN users u ON u.id = m.user_id
			WHERE m.project_id = $1 AND m.user_id = $2`, p.ID, target).
			Scan(&added.UserID, &added.Name, &added.Role, &added.JoinedAt)
	})
	return added, err
}

func removeMember(ctx context.Context, tx pgx.Tx, projectID, memberID int64) error {
	tag, err := tx.Exec(ctx, `
		DELETE FROM project_members WHERE project_id = $1 AND user_id = $2 AND role = 'member'`, projectID, memberID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `
		UPDATE tasks SET assignee_id = NULL WHERE project_id = $1 AND assignee_id = $2`, projectID, memberID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		DELETE FROM reminders r USING tasks t
		WHERE t.id = r.task_id AND t.project_id = $1 AND r.user_id = $2`, projectID, memberID)
	return err
}

func (s *Store) RemoveMember(ctx context.Context, userID, projectID, memberID int64) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		p, err := scanProject(tx.QueryRow(ctx, projectSelect+`AND p.id = $2 FOR UPDATE OF p`, userID, projectID))
		if err != nil {
			return err
		}
		if !p.IsOwner() {
			return ErrForbidden
		}
		if memberID == userID {
			return ErrOwnerCannotLeave
		}
		return removeMember(ctx, tx, p.ID, memberID)
	})
}

func (s *Store) LeaveProject(ctx context.Context, userID, projectID int64) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		p, err := scanProject(tx.QueryRow(ctx, projectSelect+`AND p.id = $2 FOR UPDATE OF p`, userID, projectID))
		if err != nil {
			return err
		}
		if p.IsOwner() {
			return ErrOwnerCannotLeave
		}
		return removeMember(ctx, tx, p.ID, userID)
	})
}

type Invite struct {
	ExpiresAt time.Time `json:"expires_at"`
}

func (s *Store) ActiveInvite(ctx context.Context, userID, projectID int64, now time.Time) (*Invite, error) {
	p, err := s.GetProject(ctx, userID, projectID)
	if err != nil {
		return nil, err
	}
	if !p.IsOwner() {
		return nil, ErrForbidden
	}
	var inv Invite
	err = s.pool.QueryRow(ctx, `
		SELECT expires_at FROM project_invites
		WHERE project_id = $1 AND revoked_at IS NULL AND expires_at > $2`, projectID, now).Scan(&inv.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) || !p.IsShared {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &inv, nil
}

func (s *Store) CreateInvite(ctx context.Context, userID, projectID int64, tokenHash string, now, expiresAt time.Time) (Invite, error) {
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := lockOwnedSharedProject(ctx, tx, userID, projectID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE project_invites SET revoked_at = $2 WHERE project_id = $1 AND revoked_at IS NULL`, projectID, now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO project_invites (project_id, token_hash, created_by, created_at, expires_at)
			VALUES ($1, $2, $3, $4, $5)`, projectID, tokenHash, userID, now, expiresAt)
		return err
	})
	return Invite{ExpiresAt: expiresAt}, err
}

func (s *Store) RevokeInvite(ctx context.Context, userID, projectID int64, now time.Time) error {
	p, err := s.GetProject(ctx, userID, projectID)
	if err != nil {
		return err
	}
	if !p.IsOwner() {
		return ErrForbidden
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE project_invites SET revoked_at = $2 WHERE project_id = $1 AND revoked_at IS NULL`, projectID, now)
	return err
}

type InviteInfo struct {
	ProjectID    int64  `json:"project_id"`
	ProjectName  string `json:"project_name"`
	ProjectColor string `json:"project_color"`
	OwnerName    string `json:"owner_name"`
	IsMember     bool   `json:"is_member"`
	OwnerID      int64  `json:"-"`
}

func inviteInfo(ctx context.Context, q pgx.Tx, userID int64, tokenHash string, now time.Time, lock bool) (InviteInfo, error) {
	var info InviteInfo
	sql := `
		SELECT p.id, p.name, p.color, ou.name, p.user_id,
			EXISTS (SELECT 1 FROM project_members m WHERE m.project_id = p.id AND m.user_id = $3)
		FROM project_invites i
		JOIN projects p ON p.id = i.project_id
		JOIN users ou ON ou.id = p.user_id
		WHERE i.token_hash = $1 AND i.revoked_at IS NULL AND i.expires_at > $2 AND p.is_shared`
	if lock {
		sql += ` FOR UPDATE OF p`
	}
	err := q.QueryRow(ctx, sql, tokenHash, now, userID).
		Scan(&info.ProjectID, &info.ProjectName, &info.ProjectColor, &info.OwnerName, &info.OwnerID, &info.IsMember)
	if errors.Is(err, pgx.ErrNoRows) {
		return InviteInfo{}, ErrInviteInvalid
	}
	return info, err
}

func (s *Store) InviteInfo(ctx context.Context, userID int64, tokenHash string, now time.Time) (InviteInfo, error) {
	var info InviteInfo
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		info, err = inviteInfo(ctx, tx, userID, tokenHash, now, false)
		return err
	})
	return info, err
}

func (s *Store) AcceptInvite(ctx context.Context, userID int64, tokenHash string, now time.Time) (InviteInfo, bool, error) {
	var info InviteInfo
	joined := false
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		info, err = inviteInfo(ctx, tx, userID, tokenHash, now, true)
		if err != nil || info.IsMember {
			return err
		}
		if err := addMember(ctx, tx, info.ProjectID, userID, now); err != nil {
			return err
		}
		joined = true
		info.IsMember = true
		return nil
	})
	return info, joined, err
}

type CollabRecipient struct {
	UserID int64
	Name   string
	ChatID int64
}

const (
	NotifyAssigned = "assigned"
	NotifyDone     = "done"
	NotifyProject  = "project"
)

func (s *Store) CollabRecipient(ctx context.Context, userID, projectID int64, kind string) (CollabRecipient, bool, error) {
	var r CollabRecipient
	err := s.pool.QueryRow(ctx, `
		SELECT u.id, u.name, tl.chat_id
		FROM users u
		JOIN telegram_links tl ON tl.user_id = u.id
		JOIN project_members m ON m.user_id = u.id AND m.project_id = $2
		JOIN projects p ON p.id = m.project_id AND p.is_shared
		WHERE u.id = $1 AND NOT u.is_blocked
			AND CASE $3::text WHEN 'assigned' THEN u.notify_assigned WHEN 'done' THEN u.notify_done ELSE TRUE END`,
		userID, projectID, kind).Scan(&r.UserID, &r.Name, &r.ChatID)
	if errors.Is(err, pgx.ErrNoRows) {
		return CollabRecipient{}, false, nil
	}
	if err != nil {
		return CollabRecipient{}, false, err
	}
	return r, true, nil
}
