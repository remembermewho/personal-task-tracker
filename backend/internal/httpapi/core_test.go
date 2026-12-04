package httpapi_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
)

type fixture struct {
	project  store.Project
	task     store.Task
	reminder store.Reminder
}

func buildFixture(t *testing.T, c *client, h *harness) fixture {
	t.Helper()
	var f fixture
	r := c.do(http.MethodPost, "/api/projects", map[string]string{"name": "Прототип", "color": "#22C55E"})
	expectStatus(t, r, http.StatusCreated)
	r.json(t, &f.project)

	r = c.do(http.MethodPost, "/api/projects/"+itoa(f.project.ID)+"/tasks", map[string]any{"title": "Сделать меню"})
	expectStatus(t, r, http.StatusCreated)
	r.json(t, &f.task)

	remindAt := h.clock.Now().Add(2 * time.Hour).Format(time.RFC3339)
	r = c.do(http.MethodPost, "/api/tasks/"+itoa(f.task.ID)+"/reminders", map[string]string{"remind_at": remindAt})
	expectStatus(t, r, http.StatusCreated)
	r.json(t, &f.reminder)
	return f
}

func TestDataIsolationBetweenUsers(t *testing.T) {
	h := newHarness(t)
	h.createUser("alice", "password-1", store.RoleUser, false)
	h.createUser("bob", "password-1", store.RoleUser, false)
	alice, bob := h.client(), h.client()
	alice.mustLogin("alice", "password-1")
	bob.mustLogin("bob", "password-1")

	a := buildFixture(t, alice, h)
	b := buildFixture(t, bob, h)

	project, task, reminder := itoa(a.project.ID), itoa(a.task.ID), itoa(a.reminder.ID)
	checks := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodPatch, "/api/projects/" + project, map[string]string{"name": "x"}},
		{http.MethodDelete, "/api/projects/" + project, nil},
		{http.MethodGet, "/api/projects/" + project + "/tasks", nil},
		{http.MethodPost, "/api/projects/" + project + "/tasks", map[string]string{"title": "x"}},

		{http.MethodGet, "/api/tasks/" + task, nil},
		{http.MethodPatch, "/api/tasks/" + task, map[string]string{"status": "done"}},
		{http.MethodDelete, "/api/tasks/" + task, nil},
		{http.MethodGet, "/api/tasks/" + task + "/reminders", nil},
		{http.MethodPost, "/api/tasks/" + task + "/reminders", map[string]string{"remind_at": h.clock.Now().Add(time.Hour).Format(time.RFC3339)}},

		{http.MethodDelete, "/api/reminders/" + reminder, nil},

		{http.MethodPatch, "/api/tasks/" + itoa(b.task.ID), map[string]any{"project_id": a.project.ID}},
	}
	for _, ch := range checks {
		r := bob.do(ch.method, ch.path, ch.body)
		if r.status != http.StatusNotFound {
			t.Errorf("%s %s: status %d, want 404 (%s)", ch.method, ch.path, r.status, r.body)
		}
	}

	var bobProjects []store.Project
	bob.do(http.MethodGet, "/api/projects", nil).json(t, &bobProjects)
	if len(bobProjects) != 2 {
		t.Fatalf("bob must see only his inbox and project, got %+v", bobProjects)
	}
	for _, p := range bobProjects {
		if p.ID == a.project.ID {
			t.Fatal("bob sees alice's project")
		}
	}

	ctx := context.Background()
	aliceUser, _ := h.store.UserByLogin(ctx, "alice")
	got, err := h.store.GetTask(ctx, aliceUser.ID, a.task.ID)
	if err != nil {
		t.Fatalf("alice task vanished: %v", err)
	}
	if got.Status != store.StatusTodo || got.ProjectID != a.project.ID {
		t.Fatalf("alice task changed: %+v", got)
	}
	reminders, err := h.store.ListReminders(ctx, aliceUser.ID, a.task.ID)
	if err != nil || len(reminders) != 1 {
		t.Fatalf("alice reminders changed: %v %d", err, len(reminders))
	}
	p, err := h.store.GetProject(ctx, aliceUser.ID, a.project.ID)
	if err != nil || p.Name != "Прототип" {
		t.Fatalf("alice project changed: %v %+v", err, p)
	}
}

func TestTodayUsesUserTimezone(t *testing.T) {
	h := newHarness(t)
	h.createUser("alice", "password-1", store.RoleUser, false)
	h.createUser("utcuser", "password-1", store.RoleUser, false)
	alice, utc := h.client(), h.client()
	alice.mustLogin("alice", "password-1")
	utc.mustLogin("utcuser", "password-1")
	expectStatus(t, utc.do(http.MethodPatch, "/api/profile", map[string]string{"timezone": "UTC"}), http.StatusOK)

	h.clock.Set(time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC))

	for _, c := range []*client{alice, utc} {
		var projects []store.Project
		c.do(http.MethodGet, "/api/projects", nil).json(t, &projects)
		inbox := itoa(projects[0].ID)
		for _, task := range []map[string]any{
			{"title": "first", "due_date": "2026-12-01"},
			{"title": "second", "due_date": "2026-12-02"},
			{"title": "old done", "due_date": "2026-11-20", "status": "done"},
			{"title": "no date"},
		} {
			expectStatus(t, c.do(http.MethodPost, "/api/projects/"+inbox+"/tasks", task), http.StatusCreated)
		}
	}

	type today struct {
		Date    string       `json:"date"`
		Overdue []store.Task `json:"overdue"`
		Today   []store.Task `json:"today"`
	}
	titles := func(tasks []store.Task) []string {
		out := []string{}
		for _, t := range tasks {
			out = append(out, t.Title)
		}
		return out
	}

	var bishkek today
	alice.do(http.MethodGet, "/api/tasks/today", nil).json(t, &bishkek)
	if bishkek.Date != "2026-12-02" {
		t.Fatalf("bishkek date %s", bishkek.Date)
	}
	if got := titles(bishkek.Overdue); len(got) != 1 || got[0] != "first" {
		t.Fatalf("bishkek overdue %v", got)
	}
	if got := titles(bishkek.Today); len(got) != 1 || got[0] != "second" {
		t.Fatalf("bishkek today %v", got)
	}

	var inUTC today
	utc.do(http.MethodGet, "/api/tasks/today", nil).json(t, &inUTC)
	if inUTC.Date != "2026-12-01" {
		t.Fatalf("utc date %s", inUTC.Date)
	}
	if got := titles(inUTC.Overdue); len(got) != 0 {
		t.Fatalf("utc overdue %v", got)
	}
	if got := titles(inUTC.Today); len(got) != 1 || got[0] != "first" {
		t.Fatalf("utc today %v", got)
	}
}

func TestTaskStatusPositionAndMove(t *testing.T) {
	h := newHarness(t)
	h.createUser("alice", "password-1", store.RoleUser, false)
	c := h.client()
	c.mustLogin("alice", "password-1")
	f := buildFixture(t, c, h)
	project := itoa(f.project.ID)

	var second, third store.Task
	c.do(http.MethodPost, "/api/projects/"+project+"/tasks", map[string]any{"title": "Второе"}).json(t, &second)
	c.do(http.MethodPost, "/api/projects/"+project+"/tasks", map[string]any{"title": "Третье"}).json(t, &third)

	order := func(status string) []string {
		var tasks []store.Task
		r := c.do(http.MethodGet, "/api/projects/"+project+"/tasks?status="+status, nil)
		expectStatus(t, r, http.StatusOK)
		r.json(t, &tasks)
		out := []string{}
		for _, t := range tasks {
			out = append(out, t.Title)
		}
		return out
	}
	if got := order("todo"); len(got) != 3 || got[0] != "Третье" || got[2] != "Сделать меню" {
		t.Fatalf("new tasks should be on top: %v", got)
	}

	expectStatus(t, c.do(http.MethodPatch, "/api/tasks/"+itoa(third.ID), map[string]any{"position": 2}), http.StatusOK)
	if got := order("todo"); got[0] != "Второе" || got[1] != "Сделать меню" || got[2] != "Третье" {
		t.Fatalf("reorder failed: %v", got)
	}

	var done store.Task
	r := c.do(http.MethodPatch, "/api/tasks/"+itoa(second.ID), map[string]any{"status": "done"})
	expectStatus(t, r, http.StatusOK)
	r.json(t, &done)
	if done.CompletedAt == nil || !done.CompletedAt.Equal(h.clock.Now()) {
		t.Fatalf("completed_at not set: %v", done.CompletedAt)
	}

	c.do(http.MethodPatch, "/api/tasks/"+itoa(second.ID), map[string]any{"status": "in_progress"}).json(t, &done)
	if done.CompletedAt != nil {
		t.Fatal("completed_at must be cleared when leaving done")
	}

	var cleared store.Task
	r = c.do(http.MethodPatch, "/api/tasks/"+itoa(f.task.ID), map[string]any{"due_date": "2026-12-24"})
	expectStatus(t, r, http.StatusOK)
	r.json(t, &cleared)
	if cleared.DueDate == nil || *cleared.DueDate != "2026-12-24" {
		t.Fatalf("patch failed: %+v", cleared)
	}
	c.do(http.MethodPatch, "/api/tasks/"+itoa(f.task.ID), map[string]any{"due_date": nil}).json(t, &cleared)
	if cleared.DueDate != nil {
		t.Fatal("due_date must be cleared by null")
	}

	var projects []store.Project
	c.do(http.MethodGet, "/api/projects", nil).json(t, &projects)
	inboxID := projects[0].ID
	var moved store.Task
	r = c.do(http.MethodPatch, "/api/tasks/"+itoa(second.ID), map[string]any{"project_id": inboxID})
	expectStatus(t, r, http.StatusOK)
	r.json(t, &moved)
	if moved.ProjectID != inboxID || moved.ProjectName != "Входящие" {
		t.Fatalf("task was not moved: %+v", moved)
	}

	expectStatus(t, c.do(http.MethodPatch, "/api/tasks/"+itoa(f.task.ID), map[string]any{"status": "bogus"}), http.StatusBadRequest)
	expectStatus(t, c.do(http.MethodPatch, "/api/tasks/"+itoa(f.task.ID), map[string]any{"title": "  "}), http.StatusBadRequest)
	expectStatus(t, c.do(http.MethodPost, "/api/projects/"+project+"/tasks", map[string]any{"title": ""}), http.StatusBadRequest)
}

func TestRemindersValidation(t *testing.T) {
	h := newHarness(t)
	h.createUser("alice", "password-1", store.RoleUser, false)
	c := h.client()
	c.mustLogin("alice", "password-1")
	f := buildFixture(t, c, h)
	path := "/api/tasks/" + itoa(f.task.ID) + "/reminders"

	expectStatus(t, c.do(http.MethodPost, path, map[string]string{"remind_at": h.clock.Now().Add(-time.Minute).Format(time.RFC3339)}), http.StatusBadRequest)
	expectStatus(t, c.do(http.MethodPost, path, map[string]string{"remind_at": "tomorrow"}), http.StatusBadRequest)

	var local store.Reminder
	r := c.do(http.MethodPost, path, map[string]string{"remind_at": "2026-12-02T09:30"})
	expectStatus(t, r, http.StatusCreated)
	r.json(t, &local)
	want := time.Date(2026, 12, 2, 3, 30, 0, 0, time.UTC)
	if !local.RemindAt.Equal(want) {
		t.Fatalf("local time must be interpreted in Asia/Bishkek: got %v want %v", local.RemindAt, want)
	}

	var list []store.Reminder
	c.do(http.MethodGet, path, nil).json(t, &list)
	if len(list) != 2 {
		t.Fatalf("got %d reminders", len(list))
	}
	expectStatus(t, c.do(http.MethodDelete, "/api/reminders/"+itoa(local.ID), nil), http.StatusNoContent)
	expectStatus(t, c.do(http.MethodDelete, "/api/reminders/"+itoa(local.ID), nil), http.StatusNotFound)

	var todayResp struct {
		UpcomingReminders []store.UpcomingReminder `json:"upcoming_reminders"`
	}
	c.do(http.MethodGet, "/api/tasks/today", nil).json(t, &todayResp)
	if len(todayResp.UpcomingReminders) != 1 || todayResp.UpcomingReminders[0].TaskTitle != "Сделать меню" {
		t.Fatalf("upcoming reminders %+v", todayResp.UpcomingReminders)
	}
}

func TestDeleteProjectCascade(t *testing.T) {
	h := newHarness(t)
	h.createUser("alice", "password-1", store.RoleUser, false)
	c := h.client()
	c.mustLogin("alice", "password-1")
	f := buildFixture(t, c, h)

	expectStatus(t, c.do(http.MethodDelete, "/api/projects/"+itoa(f.project.ID), nil), http.StatusNoContent)
	expectStatus(t, c.do(http.MethodGet, "/api/tasks/"+itoa(f.task.ID), nil), http.StatusNotFound)
}

func TestEmptyListsAreArrays(t *testing.T) {
	h := newHarness(t)
	h.createUser("alice", "password-1", store.RoleUser, false)
	c := h.client()
	c.mustLogin("alice", "password-1")
	r := c.do(http.MethodGet, "/api/tasks/today", nil)
	expectStatus(t, r, http.StatusOK)
	want := `{"date":"2026-12-01","overdue":[],"today":[],"upcoming_reminders":[]}`
	if string(r.body) != want+"\n" {
		t.Fatalf("got %s", r.body)
	}
}
