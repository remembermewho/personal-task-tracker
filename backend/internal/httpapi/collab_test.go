package httpapi_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/remembermewho/personal-task-tracker/backend/internal/plans"
	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
)

type team struct {
	h     *harness
	alice *client
	bob   *client
	carol *client
	users map[string]store.User
}

func newTeam(t *testing.T) *team {
	t.Helper()
	h := newHarness(t)
	tm := &team{h: h, users: map[string]store.User{}}
	for _, login := range []string{"alice", "bob", "carol"} {
		tm.users[login] = h.createUser(login, "password-1", store.RoleUser, false)
	}
	tm.alice, tm.bob, tm.carol = h.client(), h.client(), h.client()
	tm.alice.mustLogin("alice", "password-1")
	tm.bob.mustLogin("bob", "password-1")
	tm.carol.mustLogin("carol", "password-1")
	return tm
}

func (tm *team) id(login string) int64 {
	return tm.users[login].ID
}

func createProject(t *testing.T, c *client, name string, shared bool) store.Project {
	t.Helper()
	r := c.do(http.MethodPost, "/api/projects", map[string]any{"name": name, "is_shared": shared})
	expectStatus(t, r, http.StatusCreated)
	var p store.Project
	r.json(t, &p)
	return p
}

func createTask(t *testing.T, c *client, projectID int64, body map[string]any) store.Task {
	t.Helper()
	r := c.do(http.MethodPost, "/api/projects/"+itoa(projectID)+"/tasks", body)
	expectStatus(t, r, http.StatusCreated)
	var task store.Task
	r.json(t, &task)
	return task
}

func addMember(t *testing.T, c *client, projectID int64, login string) {
	t.Helper()
	expectStatus(t, c.do(http.MethodPost, "/api/projects/"+itoa(projectID)+"/members", map[string]string{"login": login}), http.StatusCreated)
}

func createInvite(t *testing.T, c *client, projectID int64) string {
	t.Helper()
	r := c.do(http.MethodPost, "/api/projects/"+itoa(projectID)+"/invite", nil)
	expectStatus(t, r, http.StatusCreated)
	var resp struct {
		URL string `json:"url"`
	}
	r.json(t, &resp)
	token := resp.URL[strings.LastIndex(resp.URL, "/")+1:]
	if !strings.HasPrefix(resp.URL, "https://task.example.com/invite/") || token == "" {
		t.Fatalf("invite url %q", resp.URL)
	}
	return token
}

func (tm *team) remindIn(c *client, taskID int64, d time.Duration) store.Reminder {
	tm.h.t.Helper()
	r := c.do(http.MethodPost, "/api/tasks/"+itoa(taskID)+"/reminders", map[string]string{"remind_at": tm.h.clock.Now().Add(d).Format(time.RFC3339)})
	expectStatus(tm.h.t, r, http.StatusCreated)
	var rem store.Reminder
	r.json(tm.h.t, &rem)
	return rem
}

type check struct {
	method string
	path   string
	body   any
}

func resourceChecks(h *harness, projectID, taskID, reminderID int64) []check {
	project, task := itoa(projectID), itoa(taskID)
	return []check{
		{http.MethodPatch, "/api/projects/" + project, map[string]string{"name": "x"}},
		{http.MethodDelete, "/api/projects/" + project, nil},
		{http.MethodGet, "/api/projects/" + project + "/tasks", nil},
		{http.MethodPost, "/api/projects/" + project + "/tasks", map[string]string{"title": "x"}},
		{http.MethodGet, "/api/projects/" + project + "/members", nil},
		{http.MethodPost, "/api/projects/" + project + "/members", map[string]string{"login": "carol"}},
		{http.MethodDelete, "/api/projects/" + project + "/members/1", nil},
		{http.MethodPost, "/api/projects/" + project + "/leave", nil},
		{http.MethodGet, "/api/projects/" + project + "/invite", nil},
		{http.MethodPost, "/api/projects/" + project + "/invite", nil},
		{http.MethodDelete, "/api/projects/" + project + "/invite", nil},
		{http.MethodGet, "/api/tasks/" + task, nil},
		{http.MethodPatch, "/api/tasks/" + task, map[string]string{"status": "done"}},
		{http.MethodDelete, "/api/tasks/" + task, nil},
		{http.MethodGet, "/api/tasks/" + task + "/reminders", nil},
		{http.MethodPost, "/api/tasks/" + task + "/reminders", map[string]string{"remind_at": h.clock.Now().Add(time.Hour).Format(time.RFC3339)}},
		{http.MethodDelete, "/api/reminders/" + itoa(reminderID), nil},
	}
}

func expectAllNotFound(t *testing.T, c *client, checks []check) {
	t.Helper()
	for _, ch := range checks {
		r := c.do(ch.method, ch.path, ch.body)
		if r.status != http.StatusNotFound {
			t.Errorf("%s %s: status %d, want 404 (%s)", ch.method, ch.path, r.status, r.body)
		}
	}
}

func TestPersonalProjectIsInvisibleToOthers(t *testing.T) {
	tm := newTeam(t)
	personal := createProject(t, tm.alice, "Личное", false)
	task := createTask(t, tm.alice, personal.ID, map[string]any{"title": "Секрет", "due_date": "2026-12-01"})
	reminder := tm.remindIn(tm.alice, task.ID, time.Hour)

	expectAllNotFound(t, tm.bob, resourceChecks(tm.h, personal.ID, task.ID, reminder.ID))

	var projects []store.Project
	tm.bob.do(http.MethodGet, "/api/projects", nil).json(t, &projects)
	for _, p := range projects {
		if p.ID == personal.ID {
			t.Fatal("bob sees alice's personal project")
		}
	}
	var today struct {
		Today             []store.Task             `json:"today"`
		UpcomingReminders []store.UpcomingReminder `json:"upcoming_reminders"`
	}
	tm.bob.do(http.MethodGet, "/api/tasks/today", nil).json(t, &today)
	if len(today.Today) != 0 || len(today.UpcomingReminders) != 0 {
		t.Fatalf("bob's today leaks alice's data: %+v", today)
	}
}

func TestSharedProjectIsVisibleOnlyToMembers(t *testing.T) {
	tm := newTeam(t)
	shared := createProject(t, tm.alice, "Игра", true)
	task := createTask(t, tm.alice, shared.ID, map[string]any{"title": "Меню"})
	reminder := tm.remindIn(tm.alice, task.ID, time.Hour)

	expectAllNotFound(t, tm.bob, resourceChecks(tm.h, shared.ID, task.ID, reminder.ID))

	addMember(t, tm.alice, shared.ID, "bob")
	var got store.Task
	r := tm.bob.do(http.MethodGet, "/api/tasks/"+itoa(task.ID), nil)
	expectStatus(t, r, http.StatusOK)
	r.json(t, &got)
	if got.CreatedByName == nil || *got.CreatedByName != "alice" || !got.ProjectShared {
		t.Fatalf("member must see the task history: %+v", got)
	}
	var members []map[string]any
	tm.bob.do(http.MethodGet, "/api/projects/"+itoa(shared.ID)+"/members", nil).json(t, &members)
	if len(members) != 2 {
		t.Fatalf("members: %+v", members)
	}
	for _, m := range members {
		if _, ok := m["login"]; ok {
			t.Fatal("members list must not expose logins")
		}
	}

	expectAllNotFound(t, tm.carol, resourceChecks(tm.h, shared.ID, task.ID, reminder.ID))
}

func TestProjectTypeRules(t *testing.T) {
	tm := newTeam(t)
	p := createProject(t, tm.alice, "Пока личный", false)
	path := "/api/projects/" + itoa(p.ID)

	r := tm.alice.do(http.MethodPost, path+"/members", map[string]string{"login": "bob"})
	if r.status != http.StatusBadRequest || r.errorCode(t) != "not_shared" {
		t.Fatalf("add member to personal: %d %s", r.status, r.body)
	}
	r = tm.alice.do(http.MethodPost, path+"/invite", nil)
	if r.status != http.StatusBadRequest || r.errorCode(t) != "not_shared" {
		t.Fatalf("invite to personal: %d %s", r.status, r.body)
	}
	r = tm.alice.do(http.MethodPost, path+"/tasks", map[string]any{"title": "x", "assignee_id": tm.id("alice")})
	if r.status != http.StatusBadRequest || r.errorCode(t) != "not_shared" {
		t.Fatalf("assignee in personal: %d %s", r.status, r.body)
	}
	personalTask := createTask(t, tm.alice, p.ID, map[string]any{"title": "y"})
	r = tm.alice.do(http.MethodPatch, "/api/tasks/"+itoa(personalTask.ID), map[string]any{"assignee_id": tm.id("alice")})
	if r.status != http.StatusBadRequest || r.errorCode(t) != "not_shared" {
		t.Fatalf("assign in personal: %d %s", r.status, r.body)
	}

	var updated store.Project
	r = tm.alice.do(http.MethodPatch, path, map[string]any{"is_shared": true})
	expectStatus(t, r, http.StatusOK)
	r.json(t, &updated)
	if !updated.IsShared {
		t.Fatal("personal → shared must work")
	}

	addMember(t, tm.alice, p.ID, "bob")
	token := createInvite(t, tm.alice, p.ID)
	task := createTask(t, tm.alice, p.ID, map[string]any{"title": "z", "assignee_id": tm.id("bob")})

	r = tm.alice.do(http.MethodPatch, path, map[string]any{"is_shared": false})
	if r.status != http.StatusBadRequest || r.errorCode(t) != "has_members" {
		t.Fatalf("shared → personal with members: %d %s", r.status, r.body)
	}

	expectStatus(t, tm.alice.do(http.MethodDelete, path+"/members/"+itoa(tm.id("bob")), nil), http.StatusNoContent)
	expectStatus(t, tm.alice.do(http.MethodPatch, "/api/tasks/"+itoa(task.ID), map[string]any{"assignee_id": tm.id("alice")}), http.StatusOK)
	r = tm.alice.do(http.MethodPatch, path, map[string]any{"is_shared": false})
	expectStatus(t, r, http.StatusOK)
	r.json(t, &updated)
	if updated.IsShared {
		t.Fatal("shared → personal without members must work")
	}

	var invite struct {
		Invite *store.Invite `json:"invite"`
	}
	tm.alice.do(http.MethodGet, path+"/invite", nil).json(t, &invite)
	if invite.Invite != nil {
		t.Fatal("invite must be revoked")
	}
	expectStatus(t, tm.carol.do(http.MethodGet, "/api/invites/"+token, nil), http.StatusNotFound)
	expectStatus(t, tm.carol.do(http.MethodPost, "/api/invites/"+token+"/accept", nil), http.StatusNotFound)

	expectStatus(t, tm.alice.do(http.MethodPatch, path, map[string]any{"is_shared": true}), http.StatusOK)
	expectStatus(t, tm.carol.do(http.MethodGet, "/api/invites/"+token, nil), http.StatusNotFound)
	var raw store.Task
	tm.alice.do(http.MethodGet, "/api/tasks/"+itoa(task.ID), nil).json(t, &raw)
	if raw.AssigneeID != nil {
		t.Fatalf("assignee must be reset after becoming personal: %+v", raw)
	}

	inbox, err := tm.h.store.InboxProject(context.Background(), tm.id("alice"))
	if err != nil {
		t.Fatal(err)
	}
	r = tm.alice.do(http.MethodPatch, "/api/projects/"+itoa(inbox.ID), map[string]any{"is_shared": true})
	if r.status != http.StatusBadRequest || r.errorCode(t) != "inbox_personal" {
		t.Fatalf("inbox → shared: %d %s", r.status, r.body)
	}
}

func TestForeignRemindersAreHidden(t *testing.T) {
	tm := newTeam(t)
	p := createProject(t, tm.alice, "Игра", true)
	addMember(t, tm.alice, p.ID, "bob")
	task := createTask(t, tm.alice, p.ID, map[string]any{"title": "Меню"})
	aliceReminder := tm.remindIn(tm.alice, task.ID, time.Hour)
	bobReminder := tm.remindIn(tm.bob, task.ID, 2*time.Hour)

	var list []store.Reminder
	tm.bob.do(http.MethodGet, "/api/tasks/"+itoa(task.ID)+"/reminders", nil).json(t, &list)
	if len(list) != 1 || list[0].ID != bobReminder.ID {
		t.Fatalf("bob must see only his reminder: %+v", list)
	}
	expectStatus(t, tm.bob.do(http.MethodDelete, "/api/reminders/"+itoa(aliceReminder.ID), nil), http.StatusNotFound)
	tm.alice.do(http.MethodGet, "/api/tasks/"+itoa(task.ID)+"/reminders", nil).json(t, &list)
	if len(list) != 1 || list[0].ID != aliceReminder.ID {
		t.Fatalf("alice's reminder must survive: %+v", list)
	}

	var today struct {
		UpcomingReminders []store.UpcomingReminder `json:"upcoming_reminders"`
	}
	tm.bob.do(http.MethodGet, "/api/tasks/today", nil).json(t, &today)
	if len(today.UpcomingReminders) != 1 || today.UpcomingReminders[0].ID != bobReminder.ID {
		t.Fatalf("bob's upcoming reminders: %+v", today.UpcomingReminders)
	}
}

func TestMemberPermissions(t *testing.T) {
	tm := newTeam(t)
	p := createProject(t, tm.alice, "Игра", true)
	addMember(t, tm.alice, p.ID, "bob")
	path := "/api/projects/" + itoa(p.ID)
	ownerTask := createTask(t, tm.alice, p.ID, map[string]any{"title": "Чужая"})
	bobTask := createTask(t, tm.bob, p.ID, map[string]any{"title": "Своя"})

	forbidden := []check{
		{http.MethodPatch, path, map[string]any{"name": "Моя"}},
		{http.MethodPatch, path, map[string]any{"color": "#22c55e"}},
		{http.MethodPatch, path, map[string]any{"archived": true}},
		{http.MethodPatch, path, map[string]any{"is_shared": false}},
		{http.MethodDelete, path, nil},
		{http.MethodPost, path + "/members", map[string]string{"login": "carol"}},
		{http.MethodDelete, path + "/members/" + itoa(tm.id("alice")), nil},
		{http.MethodGet, path + "/invite", nil},
		{http.MethodPost, path + "/invite", nil},
		{http.MethodDelete, path + "/invite", nil},
		{http.MethodDelete, "/api/tasks/" + itoa(ownerTask.ID), nil},
	}
	for _, ch := range forbidden {
		r := tm.bob.do(ch.method, ch.path, ch.body)
		if r.status != http.StatusForbidden {
			t.Errorf("%s %s: status %d, want 403 (%s)", ch.method, ch.path, r.status, r.body)
		}
	}

	expectStatus(t, tm.bob.do(http.MethodPatch, "/api/tasks/"+itoa(ownerTask.ID), map[string]any{"status": "in_progress", "position": 0}), http.StatusOK)
	expectStatus(t, tm.bob.do(http.MethodDelete, "/api/tasks/"+itoa(bobTask.ID), nil), http.StatusNoContent)
	expectStatus(t, tm.alice.do(http.MethodGet, "/api/tasks/"+itoa(ownerTask.ID), nil), http.StatusOK)

	r := tm.alice.do(http.MethodPost, path+"/leave", nil)
	if r.status != http.StatusBadRequest || r.errorCode(t) != "owner_cannot_leave" {
		t.Fatalf("owner leave: %d %s", r.status, r.body)
	}
	var projects []store.Project
	tm.bob.do(http.MethodGet, "/api/projects", nil).json(t, &projects)
	found := false
	for _, pr := range projects {
		if pr.ID == p.ID {
			found = true
			if pr.Role != store.MemberMember || pr.OwnerName != "alice" || pr.MemberCount != 2 {
				t.Fatalf("member view of project: %+v", pr)
			}
		}
	}
	if !found {
		t.Fatal("member must see the shared project")
	}
}

func TestRemovedMemberLosesAccess(t *testing.T) {
	for _, mode := range []string{"remove", "leave"} {
		t.Run(mode, func(t *testing.T) {
			tm := newTeam(t)
			p := createProject(t, tm.alice, "Игра", true)
			addMember(t, tm.alice, p.ID, "bob")
			task := createTask(t, tm.bob, p.ID, map[string]any{"title": "Задача Боба", "assignee_id": tm.id("bob")})
			bobReminder := tm.remindIn(tm.bob, task.ID, time.Hour)
			aliceReminder := tm.remindIn(tm.alice, task.ID, time.Hour)

			if mode == "remove" {
				expectStatus(t, tm.alice.do(http.MethodDelete, "/api/projects/"+itoa(p.ID)+"/members/"+itoa(tm.id("bob")), nil), http.StatusNoContent)
			} else {
				expectStatus(t, tm.bob.do(http.MethodPost, "/api/projects/"+itoa(p.ID)+"/leave", nil), http.StatusNoContent)
			}

			expectAllNotFound(t, tm.bob, resourceChecks(tm.h, p.ID, task.ID, bobReminder.ID))

			var got store.Task
			r := tm.alice.do(http.MethodGet, "/api/tasks/"+itoa(task.ID), nil)
			expectStatus(t, r, http.StatusOK)
			r.json(t, &got)
			if got.AssigneeID != nil {
				t.Fatal("assignee must be reset")
			}
			var list []store.Reminder
			tm.alice.do(http.MethodGet, "/api/tasks/"+itoa(task.ID)+"/reminders", nil).json(t, &list)
			if len(list) != 1 || list[0].ID != aliceReminder.ID {
				t.Fatalf("owner's reminder must stay: %+v", list)
			}

			addMember(t, tm.alice, p.ID, "bob")
			tm.bob.do(http.MethodGet, "/api/tasks/"+itoa(task.ID)+"/reminders", nil).json(t, &list)
			if len(list) != 0 {
				t.Fatalf("removed member's reminders must be deleted: %+v", list)
			}
		})
	}
}

func TestAddMemberByLogin(t *testing.T) {
	tm := newTeam(t)
	tm.h.setPlan(tm.id("alice"), plans.Plus)
	tm.h.createUser("blocked", "password-1", store.RoleUser, false)
	if err := tm.h.store.SetBlocked(context.Background(), tm.h.mustUser("blocked").ID, true); err != nil {
		t.Fatal(err)
	}
	p := createProject(t, tm.alice, "Игра", true)
	path := "/api/projects/" + itoa(p.ID) + "/members"

	missing := tm.alice.do(http.MethodPost, path, map[string]string{"login": "nobody"})
	blocked := tm.alice.do(http.MethodPost, path, map[string]string{"login": "blocked"})
	if missing.status != http.StatusBadRequest || missing.message(t) != "Пользователь с таким логином не найден" {
		t.Fatalf("missing: %d %s", missing.status, missing.body)
	}
	if blocked.status != missing.status || string(blocked.body) != string(missing.body) {
		t.Fatalf("blocked and missing must look the same: %s vs %s", blocked.body, missing.body)
	}

	r := tm.alice.do(http.MethodPost, path, map[string]string{"login": "alice"})
	if r.status != http.StatusBadRequest || r.message(t) != "Это вы" {
		t.Fatalf("self: %d %s", r.status, r.body)
	}
	expectStatus(t, tm.alice.do(http.MethodPost, path, map[string]string{"login": " BOB "}), http.StatusCreated)
	r = tm.alice.do(http.MethodPost, path, map[string]string{"login": "bob"})
	if r.status != http.StatusBadRequest || r.message(t) != "Он уже в проекте" {
		t.Fatalf("already: %d %s", r.status, r.body)
	}

	for i := range 7 {
		login := fmt.Sprintf("extra%d", i)
		tm.h.createUser(login, "password-1", store.RoleUser, false)
		addMember(t, tm.alice, p.ID, login)
	}
	tm.h.createUser("eleventh", "password-1", store.RoleUser, false)
	tm.h.createUser("twelfth", "password-1", store.RoleUser, false)
	addMember(t, tm.alice, p.ID, "carol")
	r = tm.alice.do(http.MethodPost, path, map[string]string{"login": "eleventh"})
	if r.status != http.StatusForbidden || r.message(t) != "В проекте уже 10 участников — это лимит уровня владельца" {
		t.Fatalf("limit: %d %s", r.status, r.body)
	}

	other := createProject(t, tm.alice, "Другой", true)
	otherPath := "/api/projects/" + itoa(other.ID) + "/members"
	limited := false
	for range 20 {
		if tm.alice.do(http.MethodPost, otherPath, map[string]string{"login": "nobody"}).status == http.StatusTooManyRequests {
			limited = true
		}
	}
	if !limited {
		t.Fatal("more than 20 attempts a minute must be limited")
	}
	tm.h.clock.Advance(time.Minute)
	expectStatus(t, tm.alice.do(http.MethodPost, otherPath, map[string]string{"login": "twelfth"}), http.StatusCreated)
}

func TestInviteLinks(t *testing.T) {
	tm := newTeam(t)
	p := createProject(t, tm.alice, "Игра", true)
	token := createInvite(t, tm.alice, p.ID)

	var info store.InviteInfo
	r := tm.bob.do(http.MethodGet, "/api/invites/"+token, nil)
	expectStatus(t, r, http.StatusOK)
	r.json(t, &info)
	if info.ProjectName != "Игра" || info.OwnerName != "alice" || info.IsMember {
		t.Fatalf("invite info: %+v", info)
	}
	expectStatus(t, tm.bob.do(http.MethodPost, "/api/invites/"+token+"/accept", nil), http.StatusOK)
	expectStatus(t, tm.bob.do(http.MethodGet, "/api/projects/"+itoa(p.ID)+"/tasks", nil), http.StatusOK)

	r = tm.bob.do(http.MethodGet, "/api/invites/"+token, nil)
	r.json(t, &info)
	if !info.IsMember {
		t.Fatal("repeat visit must report membership")
	}
	expectStatus(t, tm.bob.do(http.MethodPost, "/api/invites/"+token+"/accept", nil), http.StatusOK)
	var members []store.Member
	tm.alice.do(http.MethodGet, "/api/projects/"+itoa(p.ID)+"/members", nil).json(t, &members)
	if len(members) != 2 {
		t.Fatalf("repeat accept must not duplicate: %+v", members)
	}

	fresh := createInvite(t, tm.alice, p.ID)
	expectStatus(t, tm.carol.do(http.MethodGet, "/api/invites/"+token, nil), http.StatusNotFound)
	expectStatus(t, tm.carol.do(http.MethodPost, "/api/invites/"+token+"/accept", nil), http.StatusNotFound)
	expectStatus(t, tm.carol.do(http.MethodGet, "/api/invites/"+fresh, nil), http.StatusOK)

	expectStatus(t, tm.alice.do(http.MethodDelete, "/api/projects/"+itoa(p.ID)+"/invite", nil), http.StatusNoContent)
	expectStatus(t, tm.carol.do(http.MethodPost, "/api/invites/"+fresh+"/accept", nil), http.StatusNotFound)

	expiring := createInvite(t, tm.alice, p.ID)
	tm.h.clock.Advance(7*24*time.Hour + time.Minute)
	r = tm.carol.do(http.MethodPost, "/api/invites/"+expiring+"/accept", nil)
	if r.status != http.StatusNotFound || r.errorCode(t) != "invite_invalid" {
		t.Fatalf("expired invite: %d %s", r.status, r.body)
	}
	expectStatus(t, tm.carol.do(http.MethodGet, "/api/projects/"+itoa(p.ID)+"/tasks", nil), http.StatusNotFound)
	expectStatus(t, tm.carol.do(http.MethodGet, "/api/invites/not-a-token", nil), http.StatusNotFound)
}

func TestAssigneeRules(t *testing.T) {
	tm := newTeam(t)
	tm.h.setPlan(tm.id("alice"), plans.Plus)
	game := createProject(t, tm.alice, "Игра", true)
	addMember(t, tm.alice, game.ID, "bob")
	other := createProject(t, tm.alice, "Сайт", true)
	addMember(t, tm.alice, other.ID, "bob")
	third := createProject(t, tm.alice, "Музыка", true)
	personal := createProject(t, tm.alice, "Личное", false)

	r := tm.alice.do(http.MethodPost, "/api/projects/"+itoa(game.ID)+"/tasks", map[string]any{"title": "x", "assignee_id": tm.id("carol")})
	if r.status != http.StatusBadRequest || r.errorCode(t) != "assignee_not_member" {
		t.Fatalf("non-member assignee: %d %s", r.status, r.body)
	}
	task := createTask(t, tm.alice, game.ID, map[string]any{"title": "Меню", "assignee_id": tm.id("bob")})
	if task.AssigneeID == nil || *task.AssigneeID != tm.id("bob") || task.AssigneeName == nil || *task.AssigneeName != "bob" {
		t.Fatalf("assignee not stored: %+v", task)
	}
	r = tm.alice.do(http.MethodPatch, "/api/tasks/"+itoa(task.ID), map[string]any{"assignee_id": tm.id("carol")})
	if r.status != http.StatusBadRequest {
		t.Fatalf("patch non-member assignee: %d %s", r.status, r.body)
	}

	move := func(projectID int64) store.Task {
		var got store.Task
		r := tm.alice.do(http.MethodPatch, "/api/tasks/"+itoa(task.ID), map[string]any{"project_id": projectID})
		expectStatus(t, r, http.StatusOK)
		r.json(t, &got)
		return got
	}
	if got := move(other.ID); got.AssigneeID == nil || *got.AssigneeID != tm.id("bob") {
		t.Fatalf("moving to a project with the member keeps the assignee: %+v", got)
	}
	if got := move(third.ID); got.AssigneeID != nil {
		t.Fatalf("moving to a project without the member resets the assignee: %+v", got)
	}
	expectStatus(t, tm.alice.do(http.MethodPatch, "/api/tasks/"+itoa(task.ID), map[string]any{"project_id": game.ID, "assignee_id": tm.id("bob")}), http.StatusOK)
	if got := move(personal.ID); got.AssigneeID != nil || got.ProjectShared {
		t.Fatalf("moving to a personal project resets the assignee: %+v", got)
	}

	bobOwn := createProject(t, tm.bob, "Боб лично", false)
	shared := createTask(t, tm.bob, game.ID, map[string]any{"title": "Общая"})
	expectStatus(t, tm.bob.do(http.MethodPatch, "/api/tasks/"+itoa(shared.ID), map[string]any{"project_id": personal.ID}), http.StatusNotFound)
	expectStatus(t, tm.bob.do(http.MethodPatch, "/api/tasks/"+itoa(shared.ID), map[string]any{"project_id": bobOwn.ID}), http.StatusOK)

	mine := createTask(t, tm.alice, game.ID, map[string]any{"title": "Моя", "assignee_id": tm.id("alice")})
	createTask(t, tm.alice, game.ID, map[string]any{"title": "Ничья"})
	var filtered []store.Task
	tm.alice.do(http.MethodGet, "/api/projects/"+itoa(game.ID)+"/tasks?assignee=me", nil).json(t, &filtered)
	if len(filtered) != 1 || filtered[0].ID != mine.ID {
		t.Fatalf("filter me: %+v", filtered)
	}
	tm.alice.do(http.MethodGet, "/api/projects/"+itoa(game.ID)+"/tasks?assignee=none", nil).json(t, &filtered)
	if len(filtered) != 1 || filtered[0].Title != "Ничья" {
		t.Fatalf("filter none: %+v", filtered)
	}
	expectStatus(t, tm.alice.do(http.MethodGet, "/api/projects/"+itoa(game.ID)+"/tasks?assignee=bad", nil), http.StatusBadRequest)
}

func TestTodayIncludesOnlyMySharedTasks(t *testing.T) {
	tm := newTeam(t)
	p := createProject(t, tm.alice, "Игра", true)
	addMember(t, tm.alice, p.ID, "bob")
	today := "2026-12-01"
	createTask(t, tm.alice, p.ID, map[string]any{"title": "Бобу", "due_date": today, "assignee_id": tm.id("bob")})
	createTask(t, tm.bob, p.ID, map[string]any{"title": "Боб без исполнителя", "due_date": today})
	createTask(t, tm.alice, p.ID, map[string]any{"title": "Алиса без исполнителя", "due_date": today})
	createTask(t, tm.bob, p.ID, map[string]any{"title": "Боб для Алисы", "due_date": "2026-11-30", "assignee_id": tm.id("alice")})
	personal := createProject(t, tm.alice, "Личное", false)
	createTask(t, tm.alice, personal.ID, map[string]any{"title": "Личная", "due_date": today})

	titles := func(c *client) []string {
		var resp struct {
			Overdue []store.Task `json:"overdue"`
			Today   []store.Task `json:"today"`
		}
		c.do(http.MethodGet, "/api/tasks/today", nil).json(t, &resp)
		var out []string
		for _, task := range append(resp.Overdue, resp.Today...) {
			out = append(out, task.Title)
		}
		return out
	}
	bob := strings.Join(titles(tm.bob), "|")
	if bob != "Бобу|Боб без исполнителя" && bob != "Боб без исполнителя|Бобу" {
		t.Fatalf("bob's today: %s", bob)
	}
	alice := titles(tm.alice)
	if len(alice) != 3 || alice[0] != "Боб для Алисы" {
		t.Fatalf("alice's today: %v", alice)
	}
}

func TestTaskHistoryAndDeletion(t *testing.T) {
	tm := newTeam(t)
	p := createProject(t, tm.alice, "Игра", true)
	addMember(t, tm.alice, p.ID, "bob")
	task := createTask(t, tm.alice, p.ID, map[string]any{"title": "Меню"})
	tm.h.clock.Advance(24 * time.Hour)
	expectStatus(t, tm.bob.do(http.MethodPatch, "/api/tasks/"+itoa(task.ID), map[string]any{"status": "done"}), http.StatusOK)
	tm.h.clock.Advance(24 * time.Hour)
	expectStatus(t, tm.carol.do(http.MethodPatch, "/api/tasks/"+itoa(task.ID), map[string]any{"title": "x"}), http.StatusNotFound)
	expectStatus(t, tm.bob.do(http.MethodPatch, "/api/tasks/"+itoa(task.ID), map[string]any{"position": 0}), http.StatusOK)

	var got store.Task
	tm.alice.do(http.MethodGet, "/api/tasks/"+itoa(task.ID), nil).json(t, &got)
	if got.StatusChangedByName == nil || *got.StatusChangedByName != "bob" || got.EditedByName != nil {
		t.Fatalf("history after status change: %+v", got)
	}
	expectStatus(t, tm.alice.do(http.MethodPatch, "/api/tasks/"+itoa(task.ID), map[string]any{"priority": "high"}), http.StatusOK)
	tm.bob.do(http.MethodGet, "/api/tasks/"+itoa(task.ID), nil).json(t, &got)
	if got.EditedByName == nil || *got.EditedByName != "alice" || got.CanDelete {
		t.Fatalf("history after edit: %+v", got)
	}

	personal := createProject(t, tm.alice, "Личное", false)
	own := createTask(t, tm.alice, personal.ID, map[string]any{"title": "Своя"})
	if own.CreatedByName != nil || own.AssigneeID != nil || !own.CanDelete {
		t.Fatalf("personal task must not expose history: %+v", own)
	}
}

func (h *harness) mustUser(login string) store.User {
	h.t.Helper()
	u, err := h.store.UserByLogin(context.Background(), login)
	if err != nil {
		h.t.Fatal(err)
	}
	return u
}
