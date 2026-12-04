package scheduler_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/remembermewho/personal-task-tracker/backend/internal/scheduler"
	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
	"github.com/remembermewho/personal-task-tracker/backend/internal/testdb"
)

type fakeSender struct {
	mu        sync.Mutex
	reminders []scheduler.ReminderMessage
	digests   []scheduler.DigestMessage
	err       error
}

func (f *fakeSender) SendReminder(_ context.Context, _ int64, m scheduler.ReminderMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.reminders = append(f.reminders, m)
	return nil
}

func (f *fakeSender) SendDigest(_ context.Context, _ int64, m scheduler.DigestMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.digests = append(f.digests, m)
	return nil
}

type env struct {
	ctx    context.Context
	store  *store.Store
	sender *fakeSender
	now    time.Time
	sched  *scheduler.Scheduler
	user   store.User
	inbox  store.Project
}

func newEnv(t *testing.T, withTelegram bool) *env {
	t.Helper()
	ctx := context.Background()
	st := store.New(testdb.New(t))
	e := &env{ctx: ctx, store: st, sender: &fakeSender{}, now: time.Date(2026, 12, 1, 4, 0, 0, 0, time.UTC)}
	e.sched = scheduler.New(st, e.sender, slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return e.now })

	u, err := st.CreateUser(ctx, store.NewUser{Login: "alice", Name: "Алиса", PasswordHash: "x", Role: store.RoleUser, Timezone: "Asia/Bishkek"})
	if err != nil {
		t.Fatal(err)
	}
	e.user = u
	e.inbox, err = st.InboxProject(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if withTelegram {
		if err := st.CreateCode(ctx, u.ID, "code", store.CodeTelegramLink, e.now, e.now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		if _, err := st.LinkTelegramWithCode(ctx, "code", 777, nil, e.now); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func (e *env) task(t *testing.T, title string, status string, due *string) store.Task {
	t.Helper()
	task, err := e.store.CreateTask(e.ctx, e.user.ID, e.inbox.ID, store.TaskInput{Title: title, Status: status, DueDate: due}, e.now)
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func (e *env) reminder(t *testing.T, taskID int64, at time.Time) store.Reminder {
	t.Helper()
	r, err := e.store.CreateReminder(e.ctx, e.user.ID, taskID, at, e.now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (e *env) pending(t *testing.T, taskID int64) int {
	t.Helper()
	list, err := e.store.PendingTaskReminders(e.ctx, e.user.ID, taskID)
	if err != nil {
		t.Fatal(err)
	}
	return len(list)
}

func TestRemindersAreSentOnce(t *testing.T) {
	e := newEnv(t, true)
	task := e.task(t, "Купить билеты", store.StatusTodo, nil)
	e.reminder(t, task.ID, e.now.Add(-time.Minute))
	e.reminder(t, task.ID, e.now.Add(time.Hour))

	if err := e.sched.SendDueReminders(e.ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.sender.reminders) != 1 {
		t.Fatalf("sent %d reminders, want 1", len(e.sender.reminders))
	}
	got := e.sender.reminders[0]
	if got.TaskTitle != "Купить билеты" || got.ProjectName != "Входящие" || got.LocalTime != "09:59" {
		t.Fatalf("unexpected message %+v", got)
	}

	if err := e.sched.SendDueReminders(e.ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.sender.reminders) != 1 {
		t.Fatal("reminder sent twice")
	}
	if e.pending(t, task.ID) != 1 {
		t.Fatal("future reminder must stay pending")
	}

	e.now = e.now.Add(2 * time.Hour)
	if err := e.sched.SendDueReminders(e.ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.sender.reminders) != 2 {
		t.Fatal("second reminder was not sent")
	}
}

func TestDoneTaskReminderIsSkipped(t *testing.T) {
	e := newEnv(t, true)
	task := e.task(t, "Готово уже", store.StatusDone, nil)
	e.reminder(t, task.ID, e.now.Add(-time.Minute))

	if err := e.sched.SendDueReminders(e.ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.sender.reminders) != 0 {
		t.Fatal("reminder for done task was sent")
	}
	if e.pending(t, task.ID) != 0 {
		t.Fatal("reminder for done task must be marked as sent")
	}
}

func TestReminderWithoutTelegramIsMarked(t *testing.T) {
	e := newEnv(t, false)
	task := e.task(t, "Без телеграма", store.StatusTodo, nil)
	e.reminder(t, task.ID, e.now.Add(-time.Minute))

	if err := e.sched.SendDueReminders(e.ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.sender.reminders) != 0 || e.pending(t, task.ID) != 0 {
		t.Fatal("reminder must be marked without sending")
	}
}

func TestTemporaryErrorIsRetried(t *testing.T) {
	e := newEnv(t, true)
	task := e.task(t, "Сеть", store.StatusTodo, nil)
	e.reminder(t, task.ID, e.now.Add(-time.Minute))

	e.sender.err = &scheduler.TemporaryError{Err: errors.New("connection reset")}
	if err := e.sched.SendDueReminders(e.ctx); err != nil {
		t.Fatal(err)
	}
	if e.pending(t, task.ID) != 1 {
		t.Fatal("reminder must stay pending after a network error")
	}

	e.sender.err = nil
	if err := e.sched.SendDueReminders(e.ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.sender.reminders) != 1 || e.pending(t, task.ID) != 0 {
		t.Fatal("reminder must be delivered on the next tick")
	}
}

func TestPermanentErrorsAreNotRetried(t *testing.T) {
	e := newEnv(t, true)
	task := e.task(t, "Ошибка", store.StatusTodo, nil)
	e.reminder(t, task.ID, e.now.Add(-time.Minute))

	e.sender.err = errors.New("bad request")
	if err := e.sched.SendDueReminders(e.ctx); err != nil {
		t.Fatal(err)
	}
	if e.pending(t, task.ID) != 0 {
		t.Fatal("reminder must be marked after a permanent error")
	}
	if _, err := e.store.TelegramLinkByUser(e.ctx, e.user.ID); err != nil {
		t.Fatal("link must stay after an ordinary error")
	}
}

func TestBlockedBotUnlinksChat(t *testing.T) {
	e := newEnv(t, true)
	task := e.task(t, "Блок", store.StatusTodo, nil)
	e.reminder(t, task.ID, e.now.Add(-time.Minute))

	e.sender.err = scheduler.ErrChatUnavailable
	if err := e.sched.SendDueReminders(e.ctx); err != nil {
		t.Fatal(err)
	}
	if e.pending(t, task.ID) != 0 {
		t.Fatal("reminder must be marked")
	}
	if _, err := e.store.TelegramLinkByUser(e.ctx, e.user.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("link must be removed, got %v", err)
	}
}

func TestDigestOncePerDay(t *testing.T) {
	e := newEnv(t, true)
	yesterday, today := "2026-11-30", "2026-12-01"
	e.task(t, "Просроченная", store.StatusTodo, &yesterday)
	e.task(t, "На сегодня", store.StatusTodo, &today)
	e.task(t, "Уже сделана", store.StatusDone, &today)

	e.now = time.Date(2026, 12, 1, 1, 59, 0, 0, time.UTC)
	if err := e.sched.SendDigests(e.ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.sender.digests) != 0 {
		t.Fatal("digest sent before 08:00 local time")
	}

	e.now = time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)
	for range 3 {
		if err := e.sched.SendDigests(e.ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(e.sender.digests) != 1 {
		t.Fatalf("sent %d digests, want exactly 1", len(e.sender.digests))
	}
	d := e.sender.digests[0]
	if d.Date != today || len(d.Overdue) != 1 || len(d.Today) != 1 || d.Today[0].Title != "На сегодня" {
		t.Fatalf("unexpected digest %+v", d)
	}

	e.now = e.now.Add(24 * time.Hour)
	if err := e.sched.SendDigests(e.ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.sender.digests) != 2 {
		t.Fatal("digest must be sent again the next day")
	}
}

func TestDigestSkippedWhenTooLate(t *testing.T) {
	e := newEnv(t, true)
	e.now = time.Date(2026, 12, 1, 7, 30, 0, 0, time.UTC)
	if err := e.sched.SendDigests(e.ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.sender.digests) != 0 {
		t.Fatal("stale digest must not be sent after 12:00")
	}
	u, err := e.store.UserByID(e.ctx, e.user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if u.LastDigestDate == nil || *u.LastDigestDate != "2026-12-01" {
		t.Fatalf("last digest date must be updated, got %v", u.LastDigestDate)
	}
}

func TestDigestRespectsSettings(t *testing.T) {
	e := newEnv(t, true)
	disabled := false
	if _, err := e.store.UpdateProfile(e.ctx, e.user.ID, store.ProfileUpdate{DigestEnabled: &disabled}); err != nil {
		t.Fatal(err)
	}
	e.now = time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	if err := e.sched.SendDigests(e.ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.sender.digests) != 0 {
		t.Fatal("digest sent while disabled")
	}
}

func TestDecideDigest(t *testing.T) {
	loc := time.UTC
	at := func(h, m int) time.Time { return time.Date(2026, 12, 1, h, m, 0, 0, loc) }
	yesterday, today := "2026-11-30", "2026-12-01"
	cases := []struct {
		name string
		now  time.Time
		time string
		last *string
		want scheduler.DigestDecision
	}{
		{"before time", at(7, 59), "08:00", nil, scheduler.DigestWait},
		{"on time", at(8, 0), "08:00", &yesterday, scheduler.DigestSend},
		{"already sent", at(9, 0), "08:00", &today, scheduler.DigestWait},
		{"late morning still ok", at(11, 59), "08:00", nil, scheduler.DigestSend},
		{"after noon skip", at(12, 0), "08:00", nil, scheduler.DigestSkip},
		{"afternoon digest", at(13, 30), "13:00", nil, scheduler.DigestSend},
		{"afternoon digest stale", at(15, 0), "13:00", nil, scheduler.DigestSkip},
	}
	for _, c := range cases {
		if got := scheduler.DecideDigest(c.now, c.time, c.last); got != c.want {
			t.Errorf("%s: got %d want %d", c.name, got, c.want)
		}
	}
}
