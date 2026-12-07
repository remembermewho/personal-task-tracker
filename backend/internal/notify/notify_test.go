package notify_test

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/remembermewho/personal-task-tracker/backend/internal/notify"
	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
	"github.com/remembermewho/personal-task-tracker/backend/internal/testdb"
)

type sent struct {
	kind   string
	chatID int64
	text   string
}

type fakeSender struct {
	mu   sync.Mutex
	sent []sent
}

func (f *fakeSender) add(kind string, chatID int64, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, sent{kind: kind, chatID: chatID, text: text})
	return nil
}

func (f *fakeSender) SendAssigned(_ context.Context, chatID int64, m notify.Assigned) error {
	return f.add("assigned", chatID, m.TaskTitle+"|"+m.ProjectName)
}

func (f *fakeSender) SendDone(_ context.Context, chatID int64, m notify.Done) error {
	return f.add("done", chatID, m.ActorName+"|"+m.TaskTitle)
}

func (f *fakeSender) SendAddedToProject(_ context.Context, chatID int64, m notify.ProjectEvent) error {
	return f.add("added", chatID, m.ActorName+"|"+m.ProjectName)
}

func (f *fakeSender) SendJoined(_ context.Context, chatID int64, m notify.ProjectEvent) error {
	return f.add("joined", chatID, m.ActorName+"|"+m.ProjectName)
}

func (f *fakeSender) take() []sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.sent
	f.sent = nil
	return out
}

type env struct {
	t      *testing.T
	ctx    context.Context
	store  *store.Store
	sender *fakeSender
	n      *notify.Notifier
	now    time.Time
}

func newEnv(t *testing.T) *env {
	st := store.New(testdb.New(t))
	sender := &fakeSender{}
	return &env{t: t, ctx: context.Background(), store: st, sender: sender, now: time.Date(2026, 12, 1, 4, 0, 0, 0, time.UTC),
		n: notify.New(st, sender, slog.New(slog.NewTextHandler(io.Discard, nil)))}
}

func (e *env) user(login, name string, chatID int64) store.User {
	e.t.Helper()
	u, err := e.store.CreateUser(e.ctx, store.NewUser{Login: login, Name: name, PasswordHash: "x", Role: store.RoleUser, Timezone: "UTC"})
	if err != nil {
		e.t.Fatal(err)
	}
	if chatID != 0 {
		if err := e.store.CreateCode(e.ctx, u.ID, "code-"+login, store.CodeTelegramLink, e.now, e.now.Add(time.Hour)); err != nil {
			e.t.Fatal(err)
		}
		if _, err := e.store.LinkTelegramWithCode(e.ctx, "code-"+login, chatID, nil, e.now); err != nil {
			e.t.Fatal(err)
		}
	}
	return u
}

func (e *env) expect(want ...sent) {
	e.t.Helper()
	got := e.sender.take()
	if len(got) != len(want) {
		e.t.Fatalf("sent %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			e.t.Fatalf("sent %+v, want %+v", got[i], want[i])
		}
	}
}

func TestCollabNotifications(t *testing.T) {
	e := newEnv(t)
	alice := e.user("alice", "Алиса", 101)
	bob := e.user("bob", "Боб", 202)
	carol := e.user("carol", "Кэрол", 0)

	p, err := e.store.CreateProjectShared(e.ctx, alice.ID, "Игра", "#22c55e", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.AddMemberByLogin(e.ctx, alice.ID, p.ID, "bob", e.now); err != nil {
		t.Fatal(err)
	}
	e.n.MemberAdded(e.ctx, alice, p, bob.ID)
	e.expect(sent{"added", 202, "Алиса|Игра"})
	if _, err := e.store.AddMemberByLogin(e.ctx, alice.ID, p.ID, "carol", e.now); err != nil {
		t.Fatal(err)
	}
	e.n.MemberAdded(e.ctx, alice, p, carol.ID)
	e.expect()

	e.n.MemberJoined(e.ctx, bob, store.InviteInfo{ProjectID: p.ID, ProjectName: p.Name, OwnerID: alice.ID})
	e.expect(sent{"joined", 101, "Боб|Игра"})

	toBob, err := e.store.CreateTask(e.ctx, alice.ID, p.ID, store.TaskInput{Title: "Меню", AssigneeID: &bob.ID}, e.now)
	if err != nil {
		t.Fatal(err)
	}
	e.n.TaskCreated(e.ctx, alice, toBob)
	e.expect(sent{"assigned", 202, "Меню|Игра"})

	self, err := e.store.CreateTask(e.ctx, alice.ID, p.ID, store.TaskInput{Title: "Себе", AssigneeID: &alice.ID}, e.now)
	if err != nil {
		t.Fatal(err)
	}
	e.n.TaskCreated(e.ctx, alice, self)
	e.expect()

	update := func(actor store.User, taskID int64, u store.TaskUpdate) {
		t.Helper()
		change, err := e.store.UpdateTaskChange(e.ctx, actor.ID, taskID, u, e.now)
		if err != nil {
			t.Fatal(err)
		}
		e.n.TaskChanged(e.ctx, actor, change)
	}
	done := store.StatusDone
	update(bob, toBob.ID, store.TaskUpdate{Status: &done})
	e.expect(sent{"done", 101, "Боб|Меню"})
	update(alice, self.ID, store.TaskUpdate{Status: &done})
	e.expect()

	update(alice, self.ID, store.TaskUpdate{AssigneeID: store.Some(bob.ID)})
	e.expect(sent{"assigned", 202, "Себе|Игра"})
	update(alice, self.ID, store.TaskUpdate{Title: ptr("Себе!")})
	e.expect()

	off := false
	if _, err := e.store.UpdateProfile(e.ctx, bob.ID, store.ProfileUpdate{NotifyAssigned: &off}); err != nil {
		t.Fatal(err)
	}
	quiet, err := e.store.CreateTask(e.ctx, alice.ID, p.ID, store.TaskInput{Title: "Тихо", AssigneeID: &bob.ID}, e.now)
	if err != nil {
		t.Fatal(err)
	}
	e.n.TaskCreated(e.ctx, alice, quiet)
	e.expect()

	if _, err := e.store.UpdateProfile(e.ctx, alice.ID, store.ProfileUpdate{NotifyDone: &off}); err != nil {
		t.Fatal(err)
	}
	update(bob, quiet.ID, store.TaskUpdate{Status: &done})
	e.expect()

	on := true
	if _, err := e.store.UpdateProfile(e.ctx, bob.ID, store.ProfileUpdate{NotifyAssigned: &on}); err != nil {
		t.Fatal(err)
	}
	if err := e.store.SetBlocked(e.ctx, bob.ID, true); err != nil {
		t.Fatal(err)
	}
	blocked, err := e.store.CreateTask(e.ctx, alice.ID, p.ID, store.TaskInput{Title: "Блок", AssigneeID: &bob.ID}, e.now)
	if err != nil {
		t.Fatal(err)
	}
	e.n.TaskCreated(e.ctx, alice, blocked)
	e.expect()
	if err := e.store.SetBlocked(e.ctx, bob.ID, false); err != nil {
		t.Fatal(err)
	}

	if err := e.store.RemoveMember(e.ctx, alice.ID, p.ID, bob.ID); err != nil {
		t.Fatal(err)
	}
	e.n.TaskChanged(e.ctx, alice, store.TaskChange{Before: store.Task{ProjectShared: true}, After: store.Task{ID: toBob.ID, ProjectID: p.ID, ProjectShared: true, AssigneeID: &bob.ID}})
	e.expect()

	personal, err := e.store.CreateProject(e.ctx, alice.ID, "Личное", "#22c55e")
	if err != nil {
		t.Fatal(err)
	}
	own, err := e.store.CreateTask(e.ctx, alice.ID, personal.ID, store.TaskInput{Title: "Личная"}, e.now)
	if err != nil {
		t.Fatal(err)
	}
	update(alice, own.ID, store.TaskUpdate{Status: &done})
	e.expect()
}

func TestRecipientRules(t *testing.T) {
	me, other := int64(1), int64(2)
	shared := store.Task{ProjectShared: true, Status: store.StatusTodo, CreatedBy: &other}
	assigned := shared
	assigned.AssigneeID = &other
	if _, ok := notify.AssignedRecipient(me, &shared, assigned); !ok {
		t.Fatal("assigning another user must notify")
	}
	if _, ok := notify.AssignedRecipient(me, &assigned, assigned); ok {
		t.Fatal("unchanged assignee must not notify")
	}
	self := shared
	self.AssigneeID = &me
	if _, ok := notify.AssignedRecipient(me, &shared, self); ok {
		t.Fatal("self assignment must not notify")
	}
	doneTask := shared
	doneTask.Status = store.StatusDone
	if to, ok := notify.DoneRecipient(me, shared, doneTask); !ok || to != other {
		t.Fatal("done by another user must notify the creator")
	}
	if _, ok := notify.DoneRecipient(other, shared, doneTask); ok {
		t.Fatal("creator finishing own task must not notify")
	}
	if _, ok := notify.DoneRecipient(me, doneTask, doneTask); ok {
		t.Fatal("already done must not notify")
	}
}

func ptr[T any](v T) *T {
	return &v
}
