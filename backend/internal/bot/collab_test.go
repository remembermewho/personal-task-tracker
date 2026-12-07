package bot

import (
	"strings"
	"testing"

	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
)

func (f *flow) sharedProject(owner store.User, name string, members ...string) store.Project {
	f.t.Helper()
	p, err := f.store.CreateProjectShared(f.ctx, owner.ID, name, "#22c55e", true)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, login := range members {
		if _, err := f.store.AddMemberByLogin(f.ctx, owner.ID, p.ID, login, f.now); err != nil {
			f.t.Fatal(err)
		}
	}
	return p
}

func TestBotCallbacksCheckMembership(t *testing.T) {
	f := newFlow(t)
	alice := f.linkUser("alice")
	bob, err := f.store.CreateUser(f.ctx, store.NewUser{Login: "bob", Name: "Боб", PasswordHash: "x", Role: store.RoleUser, Timezone: "Asia/Bishkek"})
	if err != nil {
		t.Fatal(err)
	}
	p := f.sharedProject(bob, "Игра", "alice")
	first, err := f.store.CreateTask(f.ctx, bob.ID, p.ID, store.TaskInput{Title: "Первая"}, f.now)
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.store.CreateTask(f.ctx, bob.ID, p.ID, store.TaskInput{Title: "Вторая"}, f.now)
	if err != nil {
		t.Fatal(err)
	}

	f.text(BtnProjects)
	if !f.tg.hasButton(t, cb(ActProjectTasks, p.ID)) || !strings.Contains(f.buttonText(t, cb(ActProjectTasks, p.ID)), "👥") {
		t.Fatal("shared project must be listed with 👥")
	}
	f.press(cb(ActCardDone, first.ID))
	if task, err := f.store.GetTask(f.ctx, bob.ID, first.ID); err != nil || task.Status != store.StatusDone {
		t.Fatalf("member must be able to finish a task: %v %+v", err, task)
	}

	if err := f.store.RemoveMember(f.ctx, bob.ID, p.ID, alice.ID); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{
		cb(ActCardDone, second.ID), cb(ActTodayDone, second.ID), cb(ActReminderDone, second.ID),
		cb(ActCardMove, second.ID, MoveTomorrow), cb(ActCardRemindSet, second.ID, "1900"),
		cb(ActAssignedStart, second.ID), cb(ActProjectTasks, p.ID),
	} {
		f.press(data)
		if f.tg.lastToast(t) != "Не найдено — возможно, задачу удалили" {
			t.Fatalf("%s: toast %q", data, f.tg.lastToast(t))
		}
	}
	task, err := f.store.GetTask(f.ctx, bob.ID, second.ID)
	if err != nil || task.Status != store.StatusTodo || task.DueDate != nil {
		t.Fatalf("task must stay untouched: %v %+v", err, task)
	}
	if reminders, err := f.store.ListReminders(f.ctx, alice.ID, second.ID); err == nil || len(reminders) != 0 {
		t.Fatalf("no reminders for a former member: %v %+v", err, reminders)
	}
}

func TestBotAddTaskToSharedProject(t *testing.T) {
	f := newFlow(t)
	alice := f.linkUser("alice")
	bob, err := f.store.CreateUser(f.ctx, store.NewUser{Login: "bob", Name: "Боб", PasswordHash: "x", Role: store.RoleUser, Timezone: "Asia/Bishkek"})
	if err != nil {
		t.Fatal(err)
	}
	p := f.sharedProject(alice, "Игра", "bob")

	f.text(BtnAdd)
	f.text("Нарисовать врага")
	f.press(cb(ActNewProject, p.ID))
	if !strings.Contains(f.tg.lastText(t), "Кто исполнитель?") ||
		!f.tg.hasButton(t, cb(ActNewAssignee, alice.ID)) || !f.tg.hasButton(t, cb(ActNewAssignee, 0)) || !f.tg.hasButton(t, cb(ActNewAssignee, bob.ID)) {
		t.Fatalf("assignee step: %q", f.tg.lastText(t))
	}
	f.press(cb(ActNewAssignee, 999))
	if f.tg.lastToast(t) != "Не найдено — возможно, задачу удалили" {
		t.Fatalf("unknown assignee: %q", f.tg.lastToast(t))
	}
	f.press(cb(ActNewAssignee, bob.ID))
	if !strings.Contains(f.tg.lastText(t), "👤 Боб") || !strings.Contains(f.tg.lastText(t), "Какой срок?") {
		t.Fatalf("due step: %q", f.tg.lastText(t))
	}
	f.press(cb(ActNewDue, 0, MoveToday))
	f.press(cb(ActNewRemind, 0, MoveNone))
	if !strings.Contains(f.tg.lastText(t), "Задача создана") || !strings.Contains(f.tg.lastText(t), "👤 Боб") {
		t.Fatalf("summary: %q", f.tg.lastText(t))
	}
	tasks, err := f.store.ListProjectTasks(f.ctx, alice.ID, p.ID, "")
	if err != nil || len(tasks) != 1 || tasks[0].AssigneeID == nil || *tasks[0].AssigneeID != bob.ID {
		t.Fatalf("task with assignee: %v %+v", err, tasks)
	}

	inbox, err := f.store.InboxProject(f.ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	f.text(BtnAdd)
	f.text("Личная")
	f.press(cb(ActNewProject, inbox.ID))
	if !strings.Contains(f.tg.lastText(t), "Какой срок?") || strings.Contains(f.tg.lastText(t), "👤") {
		t.Fatalf("personal project must skip the assignee step: %q", f.tg.lastText(t))
	}
}

func TestBotAssignedStart(t *testing.T) {
	f := newFlow(t)
	alice := f.linkUser("alice")
	bob, err := f.store.CreateUser(f.ctx, store.NewUser{Login: "bob", Name: "Боб", PasswordHash: "x", Role: store.RoleUser, Timezone: "Asia/Bishkek"})
	if err != nil {
		t.Fatal(err)
	}
	p := f.sharedProject(bob, "Игра", "alice")
	task, err := f.store.CreateTask(f.ctx, bob.ID, p.ID, store.TaskInput{Title: "Меню", AssigneeID: &alice.ID}, f.now)
	if err != nil {
		t.Fatal(err)
	}
	f.press(cb(ActAssignedStart, task.ID))
	got, err := f.store.GetTask(f.ctx, alice.ID, task.ID)
	if err != nil || got.Status != store.StatusInProgress {
		t.Fatalf("task must be in progress: %v %+v", err, got)
	}
	if !strings.Contains(f.tg.lastText(t), "в работе") {
		t.Fatalf("message: %q", f.tg.lastText(t))
	}
}

func (f *fakeTelegram) buttonTextFor(t *testing.T, data string) string {
	t.Helper()
	for _, b := range f.buttons(t) {
		if b["callback_data"] == data {
			text, _ := b["text"].(string)
			return text
		}
	}
	return ""
}

func (f *flow) buttonText(t *testing.T, data string) string {
	return f.tg.buttonTextFor(t, data)
}
