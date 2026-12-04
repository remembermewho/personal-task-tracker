package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	StatusTodo       = "todo"
	StatusInProgress = "in_progress"
	StatusDone       = "done"

	PriorityLow    = "low"
	PriorityMedium = "medium"
	PriorityHigh   = "high"
)

func ValidStatus(s string) bool {
	return s == StatusTodo || s == StatusInProgress || s == StatusDone
}

func ValidPriority(p string) bool {
	return p == PriorityLow || p == PriorityMedium || p == PriorityHigh
}

type Task struct {
	ID           int64      `json:"id"`
	ProjectID    int64      `json:"project_id"`
	ProjectName  string     `json:"project_name"`
	ProjectColor string     `json:"project_color"`
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	Status       string     `json:"status"`
	Priority     string     `json:"priority"`
	DueDate      *string    `json:"due_date"`
	CompletedAt  *time.Time `json:"completed_at"`
	Position     int        `json:"position"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

const taskSelect = `
	SELECT t.id, t.project_id, p.name, p.color, t.title, t.description,
		t.status, t.priority, to_char(t.due_date, 'YYYY-MM-DD'), t.completed_at, t.position, t.created_at, t.updated_at
	FROM tasks t
	JOIN projects p ON p.id = t.project_id AND p.user_id = $1
`

const taskStatusOrder = `CASE t.status WHEN 'in_progress' THEN 0 WHEN 'todo' THEN 1 ELSE 2 END`

const taskPriorityOrder = `CASE t.priority WHEN 'high' THEN 0 WHEN 'medium' THEN 1 ELSE 2 END`

func scanTask(row pgx.Row) (Task, error) {
	var t Task
	err := row.Scan(&t.ID, &t.ProjectID, &t.ProjectName, &t.ProjectColor,
		&t.Title, &t.Description, &t.Status, &t.Priority, &t.DueDate, &t.CompletedAt, &t.Position, &t.CreatedAt, &t.UpdatedAt)
	return t, notFound(err)
}

func (s *Store) queryTasks(ctx context.Context, where string, args ...any) ([]Task, error) {
	rows, err := s.pool.Query(ctx, taskSelect+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Task, error) {
		return scanTask(row)
	})
}

func (s *Store) GetTask(ctx context.Context, userID, taskID int64) (Task, error) {
	return scanTask(s.pool.QueryRow(ctx, taskSelect+`WHERE t.id = $2`, userID, taskID))
}

func (s *Store) ListProjectTasks(ctx context.Context, userID, projectID int64, status string) ([]Task, error) {
	if _, err := s.GetProject(ctx, userID, projectID); err != nil {
		return nil, err
	}
	return s.queryTasks(ctx, `
		WHERE t.project_id = $2 AND ($3 = '' OR t.status = $3)
		ORDER BY `+taskStatusOrder+`, t.position, t.id DESC`, userID, projectID, status)
}

func (s *Store) ListOpenProjectTasks(ctx context.Context, userID, projectID int64, limit int) ([]Task, error) {
	if _, err := s.GetProject(ctx, userID, projectID); err != nil {
		return nil, err
	}
	return s.queryTasks(ctx, `
		WHERE t.project_id = $2 AND t.status <> 'done'
		ORDER BY `+taskStatusOrder+`, t.due_date NULLS LAST, t.position, t.id DESC
		LIMIT $3`, userID, projectID, limit)
}

func (s *Store) TodayTasks(ctx context.Context, userID int64, today string) (overdue, todays []Task, err error) {
	overdue, err = s.queryTasks(ctx, `
		WHERE t.due_date < $2::text::date AND t.status <> 'done' AND NOT p.archived
		ORDER BY t.due_date, `+taskPriorityOrder+`, t.id`, userID, today)
	if err != nil {
		return nil, nil, err
	}
	todays, err = s.queryTasks(ctx, `
		WHERE t.due_date = $2::text::date AND NOT p.archived
		ORDER BY t.status = 'done', `+taskPriorityOrder+`, t.position, t.id`, userID, today)
	if err != nil {
		return nil, nil, err
	}
	return overdue, todays, nil
}

type TaskInput struct {
	Title       string
	Description string
	Status      string
	Priority    string
	DueDate     *string
}

func (s *Store) CreateTask(ctx context.Context, userID, projectID int64, in TaskInput, now time.Time) (Task, error) {
	if _, err := s.GetProject(ctx, userID, projectID); err != nil {
		return Task{}, err
	}
	if in.Status == "" {
		in.Status = StatusTodo
	}
	if in.Priority == "" {
		in.Priority = PriorityMedium
	}
	var completedAt *time.Time
	if in.Status == StatusDone {
		completedAt = &now
	}

	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO tasks (project_id, title, description, status, priority, due_date, completed_at, position, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6::text::date, $7,
			(SELECT COALESCE(MIN(position), 0) - 1 FROM tasks WHERE project_id = $1 AND status = $4),
			$8, $8)
		RETURNING id`,
		projectID, in.Title, in.Description, in.Status, in.Priority, in.DueDate, completedAt, now,
	).Scan(&id)
	if err != nil {
		return Task{}, err
	}
	return s.GetTask(ctx, userID, id)
}

type TaskUpdate struct {
	Title       *string
	Description *string
	Status      *string
	Priority    *string
	DueDate     Optional[string]
	ProjectID   *int64
	Position    *int
}

func (s *Store) UpdateTask(ctx context.Context, userID, taskID int64, u TaskUpdate, now time.Time) (Task, error) {
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		cur, err := scanTask(tx.QueryRow(ctx, taskSelect+`WHERE t.id = $2 FOR UPDATE OF t`, userID, taskID))
		if err != nil {
			return err
		}
		next := cur

		if u.ProjectID != nil && *u.ProjectID != cur.ProjectID {
			p, err := scanProject(tx.QueryRow(ctx, projectSelect+`AND p.id = $2`, userID, *u.ProjectID))
			if err != nil {
				return err
			}
			next.ProjectID = p.ID
		}
		if u.Title != nil {
			next.Title = *u.Title
		}
		if u.Description != nil {
			next.Description = *u.Description
		}
		if u.Status != nil {
			next.Status = *u.Status
		}
		if u.Priority != nil {
			next.Priority = *u.Priority
		}
		if u.DueDate.Set {
			next.DueDate = u.DueDate.Value
		}

		switch {
		case next.Status == StatusDone && cur.Status != StatusDone:
			next.CompletedAt = &now
		case next.Status != StatusDone:
			next.CompletedAt = nil
		}

		_, err = tx.Exec(ctx, `
			UPDATE tasks SET project_id = $2, title = $3, description = $4, status = $5, priority = $6,
				due_date = $7::text::date, completed_at = $8, updated_at = $9
			WHERE id = $1`,
			taskID, next.ProjectID, next.Title, next.Description, next.Status, next.Priority,
			next.DueDate, next.CompletedAt, now)
		if err != nil {
			return fmt.Errorf("update task: %w", err)
		}

		columnChanged := next.ProjectID != cur.ProjectID || next.Status != cur.Status
		if u.Position != nil || columnChanged {
			index := 0
			if u.Position != nil {
				index = *u.Position
			}
			return placeTask(ctx, tx, taskID, next.ProjectID, next.Status, index)
		}
		return nil
	})
	if err != nil {
		return Task{}, err
	}
	return s.GetTask(ctx, userID, taskID)
}

func placeTask(ctx context.Context, tx pgx.Tx, taskID, projectID int64, status string, index int) error {
	rows, err := tx.Query(ctx, `
		SELECT id FROM tasks
		WHERE project_id = $1 AND status = $2 AND id <> $3
		ORDER BY position, id DESC`, projectID, status, taskID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	ordered := InsertAt(ids, taskID, index)
	positions := make([]int32, len(ordered))
	for i := range ordered {
		positions[i] = int32(i)
	}
	_, err = tx.Exec(ctx, `
		UPDATE tasks t SET position = v.position
		FROM unnest($1::bigint[], $2::int[]) AS v(id, position)
		WHERE t.id = v.id AND t.position <> v.position`, ordered, positions)
	return err
}

func InsertAt(ids []int64, id int64, index int) []int64 {
	if index < 0 {
		index = 0
	}
	if index > len(ids) {
		index = len(ids)
	}
	out := make([]int64, 0, len(ids)+1)
	out = append(out, ids[:index]...)
	out = append(out, id)
	return append(out, ids[index:]...)
}

func (s *Store) DeleteTask(ctx context.Context, userID, taskID int64) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM tasks t USING projects p
		WHERE t.id = $2 AND p.id = t.project_id AND p.user_id = $1`, userID, taskID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
