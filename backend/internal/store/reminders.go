package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type Reminder struct {
	ID        int64      `json:"id"`
	TaskID    int64      `json:"task_id"`
	RemindAt  time.Time  `json:"remind_at"`
	SentAt    *time.Time `json:"sent_at"`
	CreatedAt time.Time  `json:"created_at"`
}

type UpcomingReminder struct {
	Reminder
	TaskTitle   string `json:"task_title"`
	ProjectName string `json:"project_name"`
}

func (s *Store) ListReminders(ctx context.Context, userID, taskID int64) ([]Reminder, error) {
	if _, err := s.GetTask(ctx, userID, taskID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, task_id, remind_at, sent_at, created_at FROM reminders
		WHERE task_id = $1 AND user_id = $2 ORDER BY remind_at, id`, taskID, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Reminder, error) {
		var r Reminder
		err := row.Scan(&r.ID, &r.TaskID, &r.RemindAt, &r.SentAt, &r.CreatedAt)
		return r, err
	})
}

func (s *Store) CreateReminder(ctx context.Context, userID, taskID int64, remindAt, now time.Time) (Reminder, error) {
	if _, err := s.GetTask(ctx, userID, taskID); err != nil {
		return Reminder{}, err
	}
	var r Reminder
	err := s.pool.QueryRow(ctx, `
		INSERT INTO reminders (task_id, remind_at, created_at, user_id) VALUES ($1, $2, $3, $4)
		RETURNING id, task_id, remind_at, sent_at, created_at`, taskID, remindAt, now, userID,
	).Scan(&r.ID, &r.TaskID, &r.RemindAt, &r.SentAt, &r.CreatedAt)
	return r, err
}

func (s *Store) DeleteReminder(ctx context.Context, userID, reminderID int64) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM reminders r USING tasks t, projects p
		WHERE r.id = $2 AND r.user_id = $1 AND t.id = r.task_id AND p.id = t.project_id
			AND EXISTS (
				SELECT 1 FROM project_members pm
				WHERE pm.project_id = p.id AND pm.user_id = $1 AND (p.is_shared OR pm.role = 'owner')
			)`, userID, reminderID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) PendingTaskReminders(ctx context.Context, userID, taskID int64) ([]Reminder, error) {
	all, err := s.ListReminders(ctx, userID, taskID)
	if err != nil {
		return nil, err
	}
	pending := make([]Reminder, 0, len(all))
	for _, r := range all {
		if r.SentAt == nil {
			pending = append(pending, r)
		}
	}
	return pending, nil
}

func (s *Store) UpcomingReminders(ctx context.Context, userID int64, limit int) ([]UpcomingReminder, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.id, r.task_id, r.remind_at, r.sent_at, r.created_at, t.title, p.name
		FROM reminders r
		JOIN tasks t ON t.id = r.task_id
		JOIN projects p ON p.id = t.project_id
		`+accessJoin+`
		WHERE r.sent_at IS NULL AND t.status <> 'done' AND r.user_id = $1
		ORDER BY r.remind_at, r.id
		LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (UpcomingReminder, error) {
		var r UpcomingReminder
		err := row.Scan(&r.ID, &r.TaskID, &r.RemindAt, &r.SentAt, &r.CreatedAt, &r.TaskTitle, &r.ProjectName)
		return r, err
	})
}

type DueReminder struct {
	ReminderID  int64
	RemindAt    time.Time
	TaskID      int64
	TaskTitle   string
	TaskStatus  string
	DueDate     *string
	ProjectName string
	UserID      int64
	Timezone    string
	UserBlocked bool
	ChatID      *int64
	Allowed     bool
}

func (s *Store) ProcessDueReminders(ctx context.Context, now time.Time, limit int, handle func(DueReminder) bool) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT r.id, r.remind_at, t.id, t.title, t.status, to_char(t.due_date, 'YYYY-MM-DD'), p.name,
				u.id, u.timezone, u.is_blocked, tl.chat_id,
				EXISTS (
					SELECT 1 FROM project_members pm
					WHERE pm.project_id = p.id AND pm.user_id = r.user_id AND (p.is_shared OR pm.role = 'owner')
				)
			FROM reminders r
			JOIN tasks t ON t.id = r.task_id
			JOIN projects p ON p.id = t.project_id
			JOIN users u ON u.id = r.user_id
			LEFT JOIN telegram_links tl ON tl.user_id = u.id
			WHERE r.sent_at IS NULL AND r.remind_at <= $1
			ORDER BY r.remind_at, r.id
			LIMIT $2
			FOR UPDATE OF r SKIP LOCKED`, now, limit)
		if err != nil {
			return fmt.Errorf("select due reminders: %w", err)
		}
		due, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (DueReminder, error) {
			var d DueReminder
			err := row.Scan(&d.ReminderID, &d.RemindAt, &d.TaskID, &d.TaskTitle, &d.TaskStatus, &d.DueDate, &d.ProjectName,
				&d.UserID, &d.Timezone, &d.UserBlocked, &d.ChatID, &d.Allowed)
			return d, err
		})
		if err != nil {
			return fmt.Errorf("scan due reminders: %w", err)
		}

		sent := make([]int64, 0, len(due))
		for _, d := range due {
			if handle(d) {
				sent = append(sent, d.ReminderID)
			}
		}
		if len(sent) == 0 {
			return nil
		}
		_, err = tx.Exec(ctx, `UPDATE reminders SET sent_at = $2 WHERE id = ANY($1)`, sent, now)
		return err
	})
}

type DigestRecipient struct {
	UserID         int64
	Name           string
	Timezone       string
	DigestTime     string
	LastDigestDate *string
	ChatID         int64
}

func (s *Store) DigestRecipients(ctx context.Context) ([]DigestRecipient, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.name, u.timezone, to_char(u.digest_time, 'HH24:MI'), to_char(u.last_digest_date, 'YYYY-MM-DD'), tl.chat_id
		FROM users u
		JOIN telegram_links tl ON tl.user_id = u.id
		WHERE u.digest_enabled AND NOT u.is_blocked
		ORDER BY u.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (DigestRecipient, error) {
		var r DigestRecipient
		err := row.Scan(&r.UserID, &r.Name, &r.Timezone, &r.DigestTime, &r.LastDigestDate, &r.ChatID)
		return r, err
	})
}

func (s *Store) SetLastDigestDate(ctx context.Context, userID int64, date string) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET last_digest_date = $2::text::date WHERE id = $1`, userID, date)
	return err
}
