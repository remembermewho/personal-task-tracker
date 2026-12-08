package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/remembermewho/personal-task-tracker/backend/internal/plans"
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

	ProjectShared       bool       `json:"project_shared"`
	AssigneeID          *int64     `json:"assignee_id"`
	AssigneeName        *string    `json:"assignee_name"`
	CreatedBy           *int64     `json:"created_by"`
	CreatedByName       *string    `json:"created_by_name"`
	EditedByName        *string    `json:"edited_by_name"`
	EditedAt            *time.Time `json:"edited_at"`
	StatusChangedByName *string    `json:"status_changed_by_name"`
	StatusChangedAt     *time.Time `json:"status_changed_at"`
	CanDelete           bool       `json:"can_delete"`
}

const taskSelect = `
	SELECT t.id, t.project_id, p.name, p.color, t.title, t.description,
		t.status, t.priority, to_char(t.due_date, 'YYYY-MM-DD'), t.completed_at, t.position, t.created_at, t.updated_at,
		p.is_shared, t.assignee_id, au.name, t.created_by, cu.name, eu.name, t.edited_at, su.name, t.status_changed_at,
		(pm.role = 'owner' OR t.created_by = $1)
	FROM tasks t
	JOIN projects p ON p.id = t.project_id
	` + accessJoin + `
	LEFT JOIN users au ON au.id = t.assignee_id
	LEFT JOIN users cu ON cu.id = t.created_by
	LEFT JOIN users eu ON eu.id = t.edited_by
	LEFT JOIN users su ON su.id = t.status_changed_by
`

const myTasksInShared = `(NOT p.is_shared OR t.assignee_id = $1 OR (t.assignee_id IS NULL AND t.created_by = $1))`

const taskStatusOrder = `CASE t.status WHEN 'in_progress' THEN 0 WHEN 'todo' THEN 1 ELSE 2 END`

const taskPriorityOrder = `CASE t.priority WHEN 'high' THEN 0 WHEN 'medium' THEN 1 ELSE 2 END`

func scanTask(row pgx.Row) (Task, error) {
	var t Task
	err := row.Scan(&t.ID, &t.ProjectID, &t.ProjectName, &t.ProjectColor,
		&t.Title, &t.Description, &t.Status, &t.Priority, &t.DueDate, &t.CompletedAt, &t.Position, &t.CreatedAt, &t.UpdatedAt,
		&t.ProjectShared, &t.AssigneeID, &t.AssigneeName, &t.CreatedBy, &t.CreatedByName, &t.EditedByName, &t.EditedAt,
		&t.StatusChangedByName, &t.StatusChangedAt, &t.CanDelete)
	if err == nil && !t.ProjectShared {
		t.AssigneeID, t.AssigneeName, t.CreatedBy, t.CreatedByName = nil, nil, nil, nil
		t.EditedByName, t.EditedAt, t.StatusChangedByName, t.StatusChangedAt = nil, nil, nil, nil
	}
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
	return s.ListProjectTasksFiltered(ctx, userID, projectID, status, "")
}

const (
	AssigneeAll  = ""
	AssigneeMe   = "me"
	AssigneeNone = "none"
)

func (s *Store) ListProjectTasksFiltered(ctx context.Context, userID, projectID int64, status, assignee string) ([]Task, error) {
	p, err := s.GetProject(ctx, userID, projectID)
	if err != nil {
		return nil, err
	}
	var assigneeID *int64
	switch {
	case assignee == AssigneeAll:
	case !p.IsShared:
		return nil, ErrNotShared
	case assignee == AssigneeMe:
		assigneeID = &userID
	case assignee == AssigneeNone:
		zero := int64(0)
		assigneeID = &zero
	default:
		id, err := strconv.ParseInt(assignee, 10, 64)
		if err != nil || id <= 0 {
			return nil, ErrNotFound
		}
		assigneeID = &id
	}
	return s.queryTasks(ctx, `
		WHERE t.project_id = $2 AND ($3 = '' OR t.status = $3)
			AND ($4::bigint IS NULL OR ($4 = 0 AND t.assignee_id IS NULL) OR t.assignee_id = $4)
		ORDER BY `+taskStatusOrder+`, t.position, t.id DESC`, userID, projectID, status, assigneeID)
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
		WHERE t.due_date < $2::text::date AND t.status <> 'done' AND NOT p.archived AND `+myTasksInShared+`
		ORDER BY t.due_date, `+taskPriorityOrder+`, t.id`, userID, today)
	if err != nil {
		return nil, nil, err
	}
	todays, err = s.queryTasks(ctx, `
		WHERE t.due_date = $2::text::date AND NOT p.archived AND `+myTasksInShared+`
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
	AssigneeID  *int64
}

func checkAssignee(ctx context.Context, tx pgx.Tx, project Project, assigneeID int64) error {
	if !project.IsShared {
		return ErrNotShared
	}
	member, err := isMember(ctx, tx, project.ID, assigneeID)
	if err != nil {
		return err
	}
	if !member {
		return ErrAssigneeNotMember
	}
	return nil
}

func (s *Store) CreateTask(ctx context.Context, userID, projectID int64, in TaskInput, now time.Time) (Task, error) {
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
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		p, err := getProjectTx(ctx, tx, userID, projectID)
		if err != nil {
			return err
		}
		if in.AssigneeID != nil {
			if err := checkAssignee(ctx, tx, p, *in.AssigneeID); err != nil {
				return err
			}
		}
		if in.Status != StatusDone {
			if err := checkLimits(ctx, tx, p.OwnerID, plans.LimitOpenTasks); err != nil {
				return err
			}
		}
		return tx.QueryRow(ctx, `
			INSERT INTO tasks (project_id, title, description, status, priority, due_date, completed_at, position,
				created_at, updated_at, assignee_id, created_by)
			VALUES ($1, $2, $3, $4, $5, $6::text::date, $7,
				(SELECT COALESCE(MIN(position), 0) - 1 FROM tasks WHERE project_id = $1 AND status = $4),
				$8, $8, $9, $10)
			RETURNING id`,
			projectID, in.Title, in.Description, in.Status, in.Priority, in.DueDate, completedAt, now, in.AssigneeID, userID,
		).Scan(&id)
	})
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
	AssigneeID  Optional[int64]
}

type TaskChange struct {
	Before Task
	After  Task
}

func (s *Store) UpdateTask(ctx context.Context, userID, taskID int64, u TaskUpdate, now time.Time) (Task, error) {
	change, err := s.UpdateTaskChange(ctx, userID, taskID, u, now)
	return change.After, err
}

func sameID(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func sameString(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (s *Store) UpdateTaskChange(ctx context.Context, userID, taskID int64, u TaskUpdate, now time.Time) (TaskChange, error) {
	var before Task
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		cur, err := scanTask(tx.QueryRow(ctx, taskSelect+`WHERE t.id = $2 FOR UPDATE OF t`, userID, taskID))
		if err != nil {
			return err
		}
		before = cur
		next := cur
		var assignee *int64
		if err := tx.QueryRow(ctx, `SELECT assignee_id FROM tasks WHERE id = $1`, taskID).Scan(&assignee); err != nil {
			return err
		}
		cur.AssigneeID = assignee

		target, err := getProjectTx(ctx, tx, userID, cur.ProjectID)
		if err != nil {
			return err
		}
		currentOwner := target.OwnerID
		if u.ProjectID != nil && *u.ProjectID != cur.ProjectID {
			target, err = getProjectTx(ctx, tx, userID, *u.ProjectID)
			if err != nil {
				return err
			}
			next.ProjectID = target.ID
		}

		next.AssigneeID = cur.AssigneeID
		if u.AssigneeID.Set {
			next.AssigneeID = u.AssigneeID.Value
			if next.AssigneeID != nil {
				if err := checkAssignee(ctx, tx, target, *next.AssigneeID); err != nil {
					return err
				}
			}
		} else if next.AssigneeID != nil && next.ProjectID != cur.ProjectID {
			err := checkAssignee(ctx, tx, target, *next.AssigneeID)
			switch {
			case errors.Is(err, ErrNotShared), errors.Is(err, ErrAssigneeNotMember):
				next.AssigneeID = nil
			case err != nil:
				return err
			}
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

		if next.Status != StatusDone && (cur.Status == StatusDone || target.OwnerID != currentOwner) {
			if err := checkLimits(ctx, tx, target.OwnerID, plans.LimitOpenTasks); err != nil {
				return err
			}
		}

		edited := next.ProjectID != cur.ProjectID || next.Title != cur.Title || next.Description != cur.Description ||
			next.Priority != cur.Priority || !sameString(next.DueDate, cur.DueDate) || !sameID(next.AssigneeID, cur.AssigneeID)
		statusChanged := next.Status != cur.Status

		_, err = tx.Exec(ctx, `
			UPDATE tasks SET project_id = $2, title = $3, description = $4, status = $5, priority = $6,
				due_date = $7::text::date, completed_at = $8, updated_at = $9, assignee_id = $10,
				edited_by = CASE WHEN $11 THEN $13::bigint ELSE edited_by END,
				edited_at = CASE WHEN $11 THEN $9 ELSE edited_at END,
				status_changed_by = CASE WHEN $12 THEN $13::bigint ELSE status_changed_by END,
				status_changed_at = CASE WHEN $12 THEN $9 ELSE status_changed_at END
			WHERE id = $1`,
			taskID, next.ProjectID, next.Title, next.Description, next.Status, next.Priority,
			next.DueDate, next.CompletedAt, now, next.AssigneeID, edited, statusChanged, userID)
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
		return TaskChange{}, err
	}
	after, err := s.GetTask(ctx, userID, taskID)
	if err != nil {
		return TaskChange{}, err
	}
	return TaskChange{Before: before, After: after}, nil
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
	t, err := s.GetTask(ctx, userID, taskID)
	if err != nil {
		return err
	}
	if !t.CanDelete {
		return ErrForbidden
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM tasks WHERE id = $1`, t.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type ProjectTasks struct {
	Project Project
	Tasks   []Task
}

func (s *Store) ExportProjects(ctx context.Context, userID, projectID int64, includeDone, includeArchived bool) ([]ProjectTasks, error) {
	var projects []Project
	if projectID != 0 {
		p, err := s.GetProject(ctx, userID, projectID)
		if err != nil {
			return nil, err
		}
		projects = []Project{p}
	} else {
		all, err := s.ListProjects(ctx, userID)
		if err != nil {
			return nil, err
		}
		for _, p := range all {
			if includeArchived || !p.Archived {
				projects = append(projects, p)
			}
		}
	}
	ids := make([]int64, len(projects))
	for i, p := range projects {
		ids[i] = p.ID
	}
	tasks, err := s.queryTasks(ctx, `
		WHERE t.project_id = ANY($2) AND ($3 OR t.status <> 'done')
		ORDER BY `+taskStatusOrder+`, t.due_date NULLS LAST, t.position, t.id`, userID, ids, includeDone)
	if err != nil {
		return nil, err
	}
	byProject := make(map[int64][]Task, len(projects))
	for _, t := range tasks {
		byProject[t.ProjectID] = append(byProject[t.ProjectID], t)
	}
	out := make([]ProjectTasks, len(projects))
	for i, p := range projects {
		out[i] = ProjectTasks{Project: p, Tasks: byProject[p.ID]}
	}
	return out, nil
}
