package bot

import (
	"fmt"
	"strings"
	"testing"

	"github.com/remembermewho/personal-task-tracker/backend/internal/plans"
	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
)

func TestBotRespectsOpenTaskLimit(t *testing.T) {
	f := newFlow(t)
	u := f.linkUser("alice")
	if _, err := f.store.SetPlan(f.ctx, u.ID, plans.Basic, nil); err != nil {
		t.Fatal(err)
	}
	inbox, err := f.store.InboxProject(f.ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 200 {
		if _, err := f.store.CreateTask(f.ctx, u.ID, inbox.ID, store.TaskInput{Title: fmt.Sprintf("Задача %d", i)}, f.now); err != nil {
			t.Fatal(err)
		}
	}

	f.text("Ещё одна задача")
	f.press(cb(ActNewConfirm, 0))
	f.press(cb(ActNewProject, inbox.ID))
	f.press(cb(ActNewDue, 0, MoveNone))
	f.press(cb(ActNewRemind, 0, MoveNone))

	text := f.tg.lastText(t)
	if !strings.Contains(text, "Достигнут лимит уровня «Базовый»: 200 открытых задач") {
		t.Fatalf("limit reply: %q", text)
	}
	found := false
	for _, b := range f.tg.buttons(t) {
		if b["text"] == "Открыть кабинет" && b["url"] == "https://task.example.com/profile" {
			found = true
		}
	}
	if !found {
		t.Fatalf("limit reply must link to the profile: %+v", f.tg.buttons(t))
	}
	tasks, err := f.store.ListProjectTasks(f.ctx, u.ID, inbox.ID, "")
	if err != nil || len(tasks) != 200 {
		t.Fatalf("no task must be created over the limit: %v %d", err, len(tasks))
	}
	if _, ok := f.bot.dialogs.get(f.chatID); ok {
		t.Fatal("dialog must be closed after the limit reply")
	}
}
