package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/remembermewho/personal-task-tracker/backend/internal/plans"
)

const (
	MemberOwner  = "owner"
	MemberMember = "member"
)

type Project struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Color       string    `json:"color"`
	IsInbox     bool      `json:"is_inbox"`
	Archived    bool      `json:"archived"`
	Position    int       `json:"position"`
	OpenTasks   int       `json:"open_tasks"`
	CreatedAt   time.Time `json:"created_at"`
	IsShared    bool      `json:"is_shared"`
	Role        string    `json:"role"`
	OwnerName   string    `json:"owner_name"`
	MemberCount int       `json:"member_count"`
	DoneTasks   int       `json:"done_tasks"`
	TotalTasks  int       `json:"total_tasks"`
	MemberLimit int       `json:"member_limit"`
	OwnerID     int64     `json:"-"`
}

func (p Project) IsOwner() bool {
	return p.Role == MemberOwner
}

const accessJoin = `
	JOIN project_members pm ON pm.project_id = p.id AND pm.user_id = $1 AND (p.is_shared OR pm.role = 'owner')
`

const projectSelect = `
	SELECT p.id, p.name, p.color, p.is_inbox, p.archived, p.position, p.created_at,
		(SELECT count(*) FROM tasks t WHERE t.project_id = p.id AND t.status <> 'done'),
		p.is_shared, pm.role, ou.name,
		(SELECT count(*) FROM project_members m WHERE m.project_id = p.id),
		(SELECT count(*) FROM tasks t WHERE t.project_id = p.id AND t.status = 'done'),
		(SELECT count(*) FROM tasks t WHERE t.project_id = p.id),
		p.user_id, ou.role, ou.plan
	FROM projects p
	` + accessJoin + `
	JOIN users ou ON ou.id = p.user_id
	WHERE TRUE
`

func scanProject(row pgx.Row) (Project, error) {
	var p Project
	var ownerRole, ownerPlan string
	err := row.Scan(&p.ID, &p.Name, &p.Color, &p.IsInbox, &p.Archived, &p.Position, &p.CreatedAt, &p.OpenTasks,
		&p.IsShared, &p.Role, &p.OwnerName, &p.MemberCount, &p.DoneTasks, &p.TotalTasks, &p.OwnerID, &ownerRole, &ownerPlan)
	p.MemberLimit = plans.For(plans.Effective(ownerPlan, ownerRole == RoleAdmin)).Members
	return p, notFound(err)
}

func (s *Store) queryProjects(ctx context.Context, filter string, userID int64) ([]Project, error) {
	rows, err := s.pool.Query(ctx, projectSelect+filter+` ORDER BY p.is_inbox DESC, p.is_shared, p.position, p.id`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Project, error) {
		return scanProject(row)
	})
}

func (s *Store) ListProjects(ctx context.Context, userID int64) ([]Project, error) {
	return s.queryProjects(ctx, ``, userID)
}

func (s *Store) ListActiveProjects(ctx context.Context, userID int64) ([]Project, error) {
	return s.queryProjects(ctx, `AND NOT p.archived`, userID)
}

func (s *Store) GetProject(ctx context.Context, userID, projectID int64) (Project, error) {
	return scanProject(s.pool.QueryRow(ctx, projectSelect+`AND p.id = $2`, userID, projectID))
}

func getProjectTx(ctx context.Context, tx pgx.Tx, userID, projectID int64) (Project, error) {
	return scanProject(tx.QueryRow(ctx, projectSelect+`AND p.id = $2`, userID, projectID))
}

func (s *Store) InboxProject(ctx context.Context, userID int64) (Project, error) {
	return scanProject(s.pool.QueryRow(ctx, projectSelect+`AND p.is_inbox AND p.user_id = $1`, userID))
}

func (s *Store) CreateProject(ctx context.Context, userID int64, name, color string) (Project, error) {
	return s.CreateProjectShared(ctx, userID, name, color, false)
}

func (s *Store) CreateProjectShared(ctx context.Context, userID int64, name, color string, shared bool) (Project, error) {
	var id int64
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		kinds := []string{plans.LimitProjects}
		if shared {
			kinds = append(kinds, plans.LimitSharedProjects)
		}
		if err := checkLimits(ctx, tx, userID, kinds...); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `
			INSERT INTO projects (user_id, name, color, is_shared, position)
			VALUES ($1, $2, $3, $4, (SELECT COALESCE(MAX(position), 0) + 1 FROM projects WHERE user_id = $1))
			RETURNING id`, userID, name, color, shared).Scan(&id)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO project_members (project_id, user_id, role) VALUES ($1, $2, 'owner')`, id, userID)
		return err
	})
	if err != nil {
		return Project{}, err
	}
	return s.GetProject(ctx, userID, id)
}

type ProjectUpdate struct {
	Name     *string
	Color    *string
	Archived *bool
	Position *int
	IsShared *bool
}

func (s *Store) UpdateProject(ctx context.Context, userID, projectID int64, u ProjectUpdate) (Project, error) {
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		p, err := scanProject(tx.QueryRow(ctx, projectSelect+`AND p.id = $2 FOR UPDATE OF p`, userID, projectID))
		if err != nil {
			return err
		}
		if !p.IsOwner() {
			return ErrForbidden
		}
		if p.IsInbox && u.Archived != nil && *u.Archived {
			return ErrInboxProtected
		}
		if p.IsInbox && u.IsShared != nil && *u.IsShared {
			return ErrInboxPersonal
		}
		if u.IsShared != nil && !*u.IsShared && p.IsShared {
			if err := makePersonal(ctx, tx, p, time.Now()); err != nil {
				return err
			}
		}
		if err := checkLimits(ctx, tx, p.OwnerID, growth(p, u)...); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE projects SET
				name = COALESCE($3, name),
				color = COALESCE($4, color),
				archived = COALESCE($5, archived),
				position = COALESCE($6, position),
				is_shared = COALESCE($7, is_shared)
			WHERE id = $2 AND user_id = $1`, userID, projectID, u.Name, u.Color, u.Archived, u.Position, u.IsShared)
		return err
	})
	if err != nil {
		return Project{}, err
	}
	return s.GetProject(ctx, userID, projectID)
}

func makePersonal(ctx context.Context, tx pgx.Tx, p Project, now time.Time) error {
	var others int
	err := tx.QueryRow(ctx, `
		SELECT count(*) FROM project_members WHERE project_id = $1 AND role <> 'owner'`, p.ID).Scan(&others)
	if err != nil {
		return err
	}
	if others > 0 {
		return ErrHasMembers
	}
	if _, err := tx.Exec(ctx, `
		UPDATE project_invites SET revoked_at = $2 WHERE project_id = $1 AND revoked_at IS NULL`, p.ID, now); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE tasks SET assignee_id = NULL WHERE project_id = $1 AND assignee_id IS NOT NULL`, p.ID)
	return err
}

func (s *Store) DeleteProject(ctx context.Context, userID, projectID int64) error {
	p, err := s.GetProject(ctx, userID, projectID)
	if err != nil {
		return err
	}
	if !p.IsOwner() {
		return ErrForbidden
	}
	if p.IsInbox {
		return ErrInboxProtected
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM projects WHERE id = $2 AND user_id = $1`, userID, projectID)
	return err
}

func growth(p Project, u ProjectUpdate) []string {
	archived, shared := p.Archived, p.IsShared
	if u.Archived != nil {
		archived = *u.Archived
	}
	if u.IsShared != nil {
		shared = *u.IsShared
	}
	var kinds []string
	if p.Archived && !archived {
		kinds = append(kinds, plans.LimitProjects)
	}
	if !archived && shared && (p.Archived || !p.IsShared) {
		kinds = append(kinds, plans.LimitSharedProjects)
	}
	return kinds
}
