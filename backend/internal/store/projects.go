package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type Project struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Color     string    `json:"color"`
	IsInbox   bool      `json:"is_inbox"`
	Archived  bool      `json:"archived"`
	Position  int       `json:"position"`
	OpenTasks int       `json:"open_tasks"`
	CreatedAt time.Time `json:"created_at"`
}

const projectSelect = `
	SELECT p.id, p.name, p.color, p.is_inbox, p.archived, p.position, p.created_at,
		(SELECT count(*) FROM tasks t WHERE t.project_id = p.id AND t.status <> 'done')
	FROM projects p
	WHERE p.user_id = $1
`

func scanProject(row pgx.Row) (Project, error) {
	var p Project
	err := row.Scan(&p.ID, &p.Name, &p.Color, &p.IsInbox, &p.Archived, &p.Position, &p.CreatedAt, &p.OpenTasks)
	return p, notFound(err)
}

func (s *Store) queryProjects(ctx context.Context, filter string, userID int64) ([]Project, error) {
	rows, err := s.pool.Query(ctx, projectSelect+filter+` ORDER BY p.is_inbox DESC, p.position, p.id`, userID)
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

func (s *Store) InboxProject(ctx context.Context, userID int64) (Project, error) {
	return scanProject(s.pool.QueryRow(ctx, projectSelect+`AND p.is_inbox`, userID))
}

func (s *Store) CreateProject(ctx context.Context, userID int64, name, color string) (Project, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO projects (user_id, name, color, position)
		VALUES ($1, $2, $3, (SELECT COALESCE(MAX(position), 0) + 1 FROM projects WHERE user_id = $1))
		RETURNING id`, userID, name, color).Scan(&id)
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
}

func (s *Store) UpdateProject(ctx context.Context, userID, projectID int64, u ProjectUpdate) (Project, error) {
	p, err := s.GetProject(ctx, userID, projectID)
	if err != nil {
		return Project{}, err
	}
	if p.IsInbox && u.Archived != nil && *u.Archived {
		return Project{}, ErrInboxProtected
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE projects SET
			name = COALESCE($3, name),
			color = COALESCE($4, color),
			archived = COALESCE($5, archived),
			position = COALESCE($6, position)
		WHERE id = $2 AND user_id = $1`, userID, projectID, u.Name, u.Color, u.Archived, u.Position)
	if err != nil {
		return Project{}, err
	}
	return s.GetProject(ctx, userID, projectID)
}

func (s *Store) DeleteProject(ctx context.Context, userID, projectID int64) error {
	p, err := s.GetProject(ctx, userID, projectID)
	if err != nil {
		return err
	}
	if p.IsInbox {
		return ErrInboxProtected
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM projects WHERE id = $2 AND user_id = $1`, userID, projectID)
	return err
}
