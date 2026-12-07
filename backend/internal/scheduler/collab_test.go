package scheduler_test

import (
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
)

func TestDigestIncludesOnlyMySharedTasks(t *testing.T) {
	e := newEnv(t, true)
	bob, err := e.store.CreateUser(e.ctx, store.NewUser{Login: "bob", Name: "Боб", PasswordHash: "x", Role: store.RoleUser, Timezone: "Asia/Bishkek"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.store.CreateProjectShared(e.ctx, bob.ID, "Игра", "#22c55e", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.AddMemberByLogin(e.ctx, bob.ID, p.ID, "alice", e.now); err != nil {
		t.Fatal(err)
	}
	today := "2026-12-01"
	add := func(actor int64, title string, assignee *int64) {
		t.Helper()
		if _, err := e.store.CreateTask(e.ctx, actor, p.ID, store.TaskInput{Title: title, DueDate: &today, AssigneeID: assignee}, e.now); err != nil {
			t.Fatal(err)
		}
	}
	add(bob.ID, "Алисе", &e.user.ID)
	add(e.user.ID, "Алиса без исполнителя", nil)
	add(bob.ID, "Боб без исполнителя", nil)
	add(e.user.ID, "Алиса Бобу", &bob.ID)
	e.task(t, "Личная", store.StatusTodo, &today)

	e.now = time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)
	if err := e.sched.SendDigests(e.ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.sender.digests) != 1 {
		t.Fatalf("digests: %d", len(e.sender.digests))
	}
	var titles []string
	for _, task := range e.sender.digests[0].Today {
		titles = append(titles, task.Title)
	}
	sort.Strings(titles)
	if got := strings.Join(titles, "|"); got != "Алиса без исполнителя|Алисе|Личная" {
		t.Fatalf("digest tasks: %s", got)
	}
}

func TestSharedRemindersGoToTheirAuthors(t *testing.T) {
	e := newEnv(t, true)
	bob, err := e.store.CreateUser(e.ctx, store.NewUser{Login: "bob", Name: "Боб", PasswordHash: "x", Role: store.RoleUser, Timezone: "Asia/Bishkek"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.store.CreateProjectShared(e.ctx, bob.ID, "Игра", "#22c55e", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.AddMemberByLogin(e.ctx, bob.ID, p.ID, "alice", e.now); err != nil {
		t.Fatal(err)
	}
	task, err := e.store.CreateTask(e.ctx, bob.ID, p.ID, store.TaskInput{Title: "Меню"}, e.now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.CreateReminder(e.ctx, bob.ID, task.ID, e.now.Add(-time.Minute), e.now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	e.reminder(t, task.ID, e.now.Add(-time.Minute))
	if err := e.sched.SendDueReminders(e.ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.sender.reminders) != 1 || e.sender.reminders[0].TaskTitle != "Меню" {
		t.Fatalf("alice must get exactly her reminder: %+v", e.sender.reminders)
	}

	e.reminder(t, task.ID, e.now.Add(time.Minute))
	if err := e.store.LeaveProject(e.ctx, e.user.ID, p.ID); err != nil {
		t.Fatal(err)
	}
	e.now = e.now.Add(time.Hour)
	if err := e.sched.SendDueReminders(e.ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.sender.reminders) != 1 {
		t.Fatalf("reminders after leaving must not be sent: %+v", e.sender.reminders)
	}
}
