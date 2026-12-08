package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/remembermewho/personal-task-tracker/backend/internal/plans"
)

type LimitError struct {
	Limit string
	Max   int
	Used  int
	Plan  string
}

func (e *LimitError) Error() string {
	return fmt.Sprintf("plan limit %s reached: %d of %d on %s", e.Limit, e.Used, e.Max, e.Plan)
}

type Usage struct {
	Projects       int `json:"projects"`
	SharedProjects int `json:"shared_projects"`
	OpenTasks      int `json:"open_tasks"`
}

func (u Usage) Of(kind string) int {
	switch kind {
	case plans.LimitProjects:
		return u.Projects
	case plans.LimitSharedProjects:
		return u.SharedProjects
	case plans.LimitOpenTasks:
		return u.OpenTasks
	}
	return 0
}

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

const usageSelect = `
	SELECT
		(SELECT count(*) FROM projects WHERE user_id = $1 AND NOT is_inbox AND NOT archived),
		(SELECT count(*) FROM projects WHERE user_id = $1 AND NOT is_inbox AND NOT archived AND is_shared),
		(SELECT count(*) FROM tasks t JOIN projects p ON p.id = t.project_id WHERE p.user_id = $1 AND t.status <> 'done')
`

func usageOf(ctx context.Context, q rowQuerier, ownerID int64) (Usage, error) {
	var u Usage
	err := q.QueryRow(ctx, usageSelect, ownerID).Scan(&u.Projects, &u.SharedProjects, &u.OpenTasks)
	return u, err
}

func (s *Store) Usage(ctx context.Context, userID int64) (Usage, error) {
	return usageOf(ctx, s.pool, userID)
}

func lockOwnerPlan(ctx context.Context, tx pgx.Tx, ownerID int64) (string, error) {
	var role, plan string
	err := tx.QueryRow(ctx, `SELECT role, plan FROM users WHERE id = $1 FOR UPDATE`, ownerID).Scan(&role, &plan)
	if err != nil {
		return "", notFound(err)
	}
	return plans.Effective(plan, role == RoleAdmin), nil
}

func checkLimits(ctx context.Context, tx pgx.Tx, ownerID int64, kinds ...string) error {
	if len(kinds) == 0 {
		return nil
	}
	plan, err := lockOwnerPlan(ctx, tx, ownerID)
	if err != nil {
		return err
	}
	usage, err := usageOf(ctx, tx, ownerID)
	if err != nil {
		return err
	}
	limits := plans.For(plan)
	for _, kind := range kinds {
		used := usage.Of(kind)
		if !limits.Allows(kind, used) {
			return &LimitError{Limit: kind, Max: limits.Max(kind), Used: used, Plan: plan}
		}
	}
	return nil
}

func checkMemberLimit(ctx context.Context, tx pgx.Tx, projectID, ownerID int64) error {
	plan, err := lockOwnerPlan(ctx, tx, ownerID)
	if err != nil {
		return err
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM project_members WHERE project_id = $1`, projectID).Scan(&count); err != nil {
		return err
	}
	limits := plans.For(plan)
	if !limits.Allows(plans.LimitMembers, count) {
		return &LimitError{Limit: plans.LimitMembers, Max: limits.Members, Used: count, Plan: plan}
	}
	return nil
}
