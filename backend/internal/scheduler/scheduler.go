package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/remembermewho/personal-task-tracker/backend/internal/plans"
	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
	"github.com/remembermewho/personal-task-tracker/backend/internal/timeutil"
)

var ErrChatUnavailable = errors.New("telegram chat is unavailable")

type TemporaryError struct {
	Err error
}

func (e *TemporaryError) Error() string {
	return "temporary: " + e.Err.Error()
}

func (e *TemporaryError) Unwrap() error {
	return e.Err
}

func IsTemporary(err error) bool {
	var t *TemporaryError
	return errors.As(err, &t)
}

type ReminderMessage struct {
	ReminderID  int64
	TaskID      int64
	TaskTitle   string
	ProjectName string
	DueDate     *string
	Timezone    string
	LocalTime   string
}

type DigestMessage struct {
	UserName string
	Timezone string
	Date     string
	Overdue  []store.Task
	Today    []store.Task
}

type PlanMessage struct {
	OldPlan string
	Plan    string
	Until   string
}

type Sender interface {
	SendReminder(ctx context.Context, chatID int64, m ReminderMessage) error
	SendDigest(ctx context.Context, chatID int64, m DigestMessage) error
	SendPlanExpired(ctx context.Context, chatID int64, m PlanMessage) error
	SendPlanWarning(ctx context.Context, chatID int64, m PlanMessage) error
}

type Scheduler struct {
	store       *store.Store
	sender      Sender
	log         *slog.Logger
	now         func() time.Time
	interval    time.Duration
	lastCleanup time.Time
	lastPlans   time.Time
}

func New(st *store.Store, sender Sender, log *slog.Logger, now func() time.Time) *Scheduler {
	if now == nil {
		now = time.Now
	}
	return &Scheduler{store: st, sender: sender, log: log, now: now, interval: 30 * time.Second}
}

func (s *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		s.Tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Scheduler) Tick(ctx context.Context) {
	if err := s.SendDueReminders(ctx); err != nil && ctx.Err() == nil {
		s.log.Error("process reminders", "err", err)
	}
	if err := s.SendDigests(ctx); err != nil && ctx.Err() == nil {
		s.log.Error("process digests", "err", err)
	}
	now := s.now()
	if now.Sub(s.lastPlans) >= time.Hour {
		s.lastPlans = now
		if err := s.ProcessPlans(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("process plan expiry", "err", err)
		}
	}
	if now.Sub(s.lastCleanup) >= time.Hour {
		s.lastCleanup = now
		if err := s.store.DeleteExpired(ctx, now); err != nil && ctx.Err() == nil {
			s.log.Error("cleanup expired sessions", "err", err)
		}
	}
}

func (s *Scheduler) SendDueReminders(ctx context.Context) error {
	now := s.now().UTC()
	networkDown := false
	return s.store.ProcessDueReminders(ctx, now, 100, func(d store.DueReminder) bool {
		if d.TaskStatus == store.StatusDone || d.ChatID == nil || d.UserBlocked || !d.Allowed {
			return true
		}
		if networkDown {
			return false
		}
		loc := timeutil.Location(d.Timezone)
		msg := ReminderMessage{
			ReminderID:  d.ReminderID,
			TaskID:      d.TaskID,
			TaskTitle:   d.TaskTitle,
			ProjectName: d.ProjectName,
			DueDate:     d.DueDate,
			Timezone:    d.Timezone,
			LocalTime:   d.RemindAt.In(loc).Format("15:04"),
		}
		err := s.sender.SendReminder(ctx, *d.ChatID, msg)
		return s.handleSendResult(ctx, err, *d.ChatID, "reminder", d.ReminderID, &networkDown)
	})
}

func (s *Scheduler) handleSendResult(ctx context.Context, err error, chatID int64, kind string, id int64, networkDown *bool) bool {
	switch {
	case err == nil:
		return true
	case IsTemporary(err):
		*networkDown = true
		s.log.Warn("telegram temporarily unavailable, will retry", "kind", kind, "id", id, "err", err)
		return false
	case errors.Is(err, ErrChatUnavailable):
		s.log.Warn("telegram chat unavailable, unlinking", "kind", kind, "id", id, "chat_id", chatID, "err", err)
		if unlinkErr := s.store.UnlinkChat(ctx, chatID); unlinkErr != nil {
			s.log.Error("unlink chat", "chat_id", chatID, "err", unlinkErr)
		}
		return true
	default:
		s.log.Error("send failed", "kind", kind, "id", id, "err", err)
		return true
	}
}

type DigestDecision int

const (
	DigestWait DigestDecision = iota
	DigestSend
	DigestSkip
)

func DecideDigest(localNow time.Time, digestTime string, lastDate *string) DigestDecision {
	today := localNow.Format(timeutil.DateLayout)
	if lastDate != nil && *lastDate >= today {
		return DigestWait
	}
	hour, minute, err := timeutil.ParseClock(digestTime)
	if err != nil {
		hour, minute = 8, 0
	}
	scheduled := hour*60 + minute
	current := timeutil.ClockMinutes(localNow)
	if current < scheduled {
		return DigestWait
	}
	deadline := 12 * 60
	if scheduled >= deadline {
		deadline = scheduled + 120
	}
	if current >= deadline {
		return DigestSkip
	}
	return DigestSend
}

func (s *Scheduler) SendDigests(ctx context.Context) error {
	recipients, err := s.store.DigestRecipients(ctx)
	if err != nil {
		return fmt.Errorf("load digest recipients: %w", err)
	}
	now := s.now()
	networkDown := false
	for _, r := range recipients {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		loc := timeutil.Location(r.Timezone)
		local := now.In(loc)
		today := local.Format(timeutil.DateLayout)

		switch DecideDigest(local, r.DigestTime, r.LastDigestDate) {
		case DigestWait:
			continue
		case DigestSkip:
			if err := s.store.SetLastDigestDate(ctx, r.UserID, today); err != nil {
				s.log.Error("mark skipped digest", "user_id", r.UserID, "err", err)
			}
			continue
		}
		if networkDown {
			continue
		}

		overdue, todays, err := s.store.TodayTasks(ctx, r.UserID, today)
		if err != nil {
			s.log.Error("load digest tasks", "user_id", r.UserID, "err", err)
			continue
		}
		open := make([]store.Task, 0, len(todays))
		for _, t := range todays {
			if t.Status != store.StatusDone {
				open = append(open, t)
			}
		}
		msg := DigestMessage{UserName: r.Name, Timezone: r.Timezone, Date: today, Overdue: overdue, Today: open}
		sendErr := s.sender.SendDigest(ctx, r.ChatID, msg)
		if !s.handleSendResult(ctx, sendErr, r.ChatID, "digest", r.UserID, &networkDown) {
			continue
		}
		if err := s.store.SetLastDigestDate(ctx, r.UserID, today); err != nil {
			s.log.Error("mark digest sent", "user_id", r.UserID, "err", err)
		}
	}
	return nil
}

func (s *Scheduler) ProcessPlans(ctx context.Context) error {
	now := s.now().UTC()
	expired, err := s.store.ExpirePlans(ctx, now)
	if err != nil {
		return fmt.Errorf("expire plans: %w", err)
	}
	networkDown := false
	for _, e := range expired {
		if e.ChatID == nil || e.Blocked || networkDown {
			continue
		}
		msg := PlanMessage{OldPlan: e.Plan, Plan: plans.Basic}
		err := s.sender.SendPlanExpired(ctx, *e.ChatID, msg)
		s.handleSendResult(ctx, err, *e.ChatID, "plan_expired", e.UserID, &networkDown)
	}

	warn, err := s.store.PlansToWarn(ctx, now)
	if err != nil {
		return fmt.Errorf("load plans to warn: %w", err)
	}
	for _, e := range warn {
		if e.ChatID != nil && !e.Blocked {
			if networkDown {
				continue
			}
			msg := PlanMessage{Plan: e.Plan, Until: plans.UntilDate(e.ExpiresAt, timeutil.Location(e.Timezone))}
			err := s.sender.SendPlanWarning(ctx, *e.ChatID, msg)
			if !s.handleSendResult(ctx, err, *e.ChatID, "plan_warning", e.UserID, &networkDown) {
				continue
			}
		}
		if err := s.store.MarkPlanWarned(ctx, e.UserID, now); err != nil {
			s.log.Error("mark plan warned", "user_id", e.UserID, "err", err)
		}
	}
	return nil
}
