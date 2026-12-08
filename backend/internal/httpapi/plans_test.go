package httpapi_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/remembermewho/personal-task-tracker/backend/internal/auth"
	"github.com/remembermewho/personal-task-tracker/backend/internal/httpapi"
	"github.com/remembermewho/personal-task-tracker/backend/internal/notify"
	"github.com/remembermewho/personal-task-tracker/backend/internal/plans"
	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
	"github.com/remembermewho/personal-task-tracker/backend/internal/testdb"
)

type limitBody struct {
	Error   string `json:"error"`
	Limit   string `json:"limit"`
	Max     int    `json:"max"`
	Used    int    `json:"used"`
	Plan    string `json:"plan"`
	Message string `json:"message"`
}

func expectLimit(t *testing.T, r response, limit string, max, used int, plan, message string) {
	t.Helper()
	if r.status != http.StatusForbidden {
		t.Fatalf("status %d, want 403 plan_limit: %s", r.status, r.body)
	}
	var b limitBody
	r.json(t, &b)
	if b.Error != "plan_limit" || b.Limit != limit || b.Max != max || b.Used != used || b.Plan != plan {
		t.Fatalf("limit body %+v, want %s %d/%d on %s", b, limit, used, max, plan)
	}
	if message != "" && b.Message != message {
		t.Fatalf("message %q, want %q", b.Message, message)
	}
}

func (h *harness) userWithPlan(login, plan string) (store.User, *client) {
	h.t.Helper()
	u := h.createUser(login, "password-1", store.RoleUser, false)
	h.setPlan(u.ID, plan)
	c := h.client()
	c.mustLogin(login, "password-1")
	return u, c
}

func (h *harness) fillOpenTasks(userID, projectID int64, n int) {
	h.t.Helper()
	for i := range n {
		if _, err := h.store.CreateTask(context.Background(), userID, projectID, store.TaskInput{Title: fmt.Sprintf("Задача %d", i)}, h.clock.Now()); err != nil {
			h.t.Fatal(err)
		}
	}
}

func patchProject(c *client, id int64, body map[string]any) response {
	return c.do(http.MethodPatch, "/api/projects/"+itoa(id), body)
}

func TestProjectLimit(t *testing.T) {
	h := newHarness(t)
	_, c := h.userWithPlan("basic", plans.Basic)
	const msg = "Достигнут лимит уровня «Базовый»: 5 активных проектов. Заархивируйте ненужные или напишите администратору"

	var ids []int64
	for i := range 5 {
		ids = append(ids, createProject(t, c, fmt.Sprintf("Проект %d", i), false).ID)
	}
	expectLimit(t, c.do(http.MethodPost, "/api/projects", map[string]any{"name": "Шестой"}), plans.LimitProjects, 5, 5, plans.Basic, msg)

	expectStatus(t, patchProject(c, ids[0], map[string]any{"archived": true}), http.StatusOK)
	createProject(t, c, "Вместо архивного", false)
	expectLimit(t, patchProject(c, ids[0], map[string]any{"archived": false}), plans.LimitProjects, 5, 5, plans.Basic, msg)

	var me struct {
		Plan   string         `json:"plan"`
		Usage  store.Usage    `json:"usage"`
		Limits map[string]any `json:"limits"`
	}
	c.do(http.MethodGet, "/api/auth/me", nil).json(t, &me)
	if me.Plan != plans.Basic || me.Usage.Projects != 5 || me.Limits["projects"] != float64(5) {
		t.Fatalf("me must not count inbox and archived projects: %+v", me)
	}
	expectStatus(t, patchProject(c, ids[1], map[string]any{"name": "Переименован", "color": "#22c55e"}), http.StatusOK)
}

func TestSharedProjectLimit(t *testing.T) {
	h := newHarness(t)
	_, c := h.userWithPlan("basic", plans.Basic)
	const msg = "Достигнут лимит уровня «Базовый»: 1 общий проект. Заархивируйте ненужные или напишите администратору"

	first := createProject(t, c, "Общий", true)
	expectLimit(t, c.do(http.MethodPost, "/api/projects", map[string]any{"name": "Второй", "is_shared": true}), plans.LimitSharedProjects, 1, 1, plans.Basic, msg)
	personal := createProject(t, c, "Личный", false)
	expectLimit(t, patchProject(c, personal.ID, map[string]any{"is_shared": true}), plans.LimitSharedProjects, 1, 1, plans.Basic, msg)

	expectStatus(t, patchProject(c, first.ID, map[string]any{"archived": true}), http.StatusOK)
	expectStatus(t, patchProject(c, personal.ID, map[string]any{"is_shared": true}), http.StatusOK)
	expectLimit(t, patchProject(c, first.ID, map[string]any{"archived": false}), plans.LimitSharedProjects, 1, 1, plans.Basic, msg)

	archivedPersonal := createProject(t, c, "Архивный личный", false)
	expectStatus(t, patchProject(c, archivedPersonal.ID, map[string]any{"archived": true}), http.StatusOK)
	expectLimit(t, patchProject(c, archivedPersonal.ID, map[string]any{"archived": false, "is_shared": true}), plans.LimitSharedProjects, 1, 1, plans.Basic, "")
	expectStatus(t, patchProject(c, archivedPersonal.ID, map[string]any{"archived": false}), http.StatusOK)
}

func TestMemberLimitFollowsOwnerPlan(t *testing.T) {
	h := newHarness(t)
	_, owner := h.userWithPlan("owner", plans.Basic)
	for _, login := range []string{"mem1", "mem2", "mem3", "mem4"} {
		h.userWithPlan(login, plans.Plus)
	}
	p := createProject(t, owner, "Игра", true)
	if p.MemberLimit != 3 {
		t.Fatalf("member limit of a basic owner: %d", p.MemberLimit)
	}
	addMember(t, owner, p.ID, "mem1")
	addMember(t, owner, p.ID, "mem2")
	r := owner.do(http.MethodPost, "/api/projects/"+itoa(p.ID)+"/members", map[string]string{"login": "mem3"})
	expectLimit(t, r, plans.LimitMembers, 3, 3, plans.Basic, "В проекте уже 3 участника — это лимит уровня владельца")

	token := createInvite(t, owner, p.ID)
	joiner := h.client()
	joiner.mustLogin("mem3", "password-1")
	expectLimit(t, joiner.do(http.MethodPost, "/api/invites/"+token+"/accept", nil), plans.LimitMembers, 3, 3, plans.Basic, "В проекте нет свободных мест, обратитесь к владельцу")

	_, rich := h.userWithPlan("rich", plans.Plus)
	big := createProject(t, rich, "Большой", true)
	for _, login := range []string{"mem1", "mem2", "mem3"} {
		addMember(t, rich, big.ID, login)
	}
	h.userWithPlan("poor", plans.Basic)
	poor := h.client()
	poor.mustLogin("poor", "password-1")
	expectStatus(t, poor.do(http.MethodPost, "/api/invites/"+createInvite(t, rich, big.ID)+"/accept", nil), http.StatusOK)
}

func TestOpenTaskLimit(t *testing.T) {
	h := newHarness(t)
	owner, oc := h.userWithPlan("owner", plans.Basic)
	member, mc := h.userWithPlan("member", plans.Plus)
	const msg = "Достигнут лимит уровня «Базовый»: 200 открытых задач. Завершите или удалите часть задач или напишите администратору"

	shared := createProject(t, oc, "Игра", true)
	addMember(t, oc, shared.ID, "member")
	other := createProject(t, oc, "Второй", false)
	done := createTask(t, oc, shared.ID, map[string]any{"title": "Готовая", "status": "done"})
	memberTask := createTask(t, mc, shared.ID, map[string]any{"title": "От участника"})
	h.fillOpenTasks(owner.ID, other.ID, 198)

	last := createTask(t, oc, shared.ID, map[string]any{"title": "Двухсотая"})
	expectLimit(t, oc.do(http.MethodPost, "/api/projects/"+itoa(shared.ID)+"/tasks", map[string]any{"title": "Лишняя"}), plans.LimitOpenTasks, 200, 200, plans.Basic, msg)
	expectLimit(t, mc.do(http.MethodPost, "/api/projects/"+itoa(shared.ID)+"/tasks", map[string]any{"title": "Лишняя от участника"}), plans.LimitOpenTasks, 200, 200, plans.Basic, msg)
	createTask(t, oc, shared.ID, map[string]any{"title": "Сразу готовая", "status": "done"})

	for _, status := range []string{"todo", "in_progress"} {
		r := oc.do(http.MethodPatch, "/api/tasks/"+itoa(done.ID), map[string]any{"status": status})
		expectLimit(t, r, plans.LimitOpenTasks, 200, 200, plans.Basic, msg)
	}
	expectLimit(t, mc.do(http.MethodPatch, "/api/tasks/"+itoa(done.ID), map[string]any{"status": "todo", "position": 0}), plans.LimitOpenTasks, 200, 200, plans.Basic, msg)

	memberOwn := createProject(t, mc, "Своё", false)
	outside := createTask(t, mc, memberOwn.ID, map[string]any{"title": "Перенесу к владельцу"})
	expectLimit(t, mc.do(http.MethodPatch, "/api/tasks/"+itoa(outside.ID), map[string]any{"project_id": shared.ID}), plans.LimitOpenTasks, 200, 200, plans.Basic, msg)
	expectStatus(t, oc.do(http.MethodPatch, "/api/tasks/"+itoa(last.ID), map[string]any{"project_id": other.ID}), http.StatusOK)
	expectStatus(t, oc.do(http.MethodPatch, "/api/tasks/"+itoa(last.ID), map[string]any{"title": "Можно править", "priority": "high"}), http.StatusOK)

	expectStatus(t, mc.do(http.MethodPatch, "/api/tasks/"+itoa(memberTask.ID), map[string]any{"project_id": memberOwn.ID}), http.StatusOK)
	var usage struct {
		Usage store.Usage `json:"usage"`
	}
	mc.do(http.MethodGet, "/api/auth/me", nil).json(t, &usage)
	if usage.Usage.OpenTasks != 2 {
		t.Fatalf("member's own open tasks: %d", usage.Usage.OpenTasks)
	}
	expectStatus(t, oc.do(http.MethodPost, "/api/projects/"+itoa(shared.ID)+"/tasks", map[string]any{"title": "Место освободилось"}), http.StatusCreated)

	expectStatus(t, oc.do(http.MethodPatch, "/api/tasks/"+itoa(last.ID), map[string]any{"status": "done"}), http.StatusOK)
	expectStatus(t, oc.do(http.MethodPatch, "/api/tasks/"+itoa(done.ID), map[string]any{"status": "todo"}), http.StatusOK)
	_ = member
}

func rawPost(c *client, path string, body string) int {
	req, err := http.NewRequest(http.MethodPost, c.h.server.URL+path, bytes.NewReader([]byte(body)))
	if err != nil {
		return -1
	}
	req.Header.Set("X-Requested-With", "fetch")
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return -1
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

func race(t *testing.T, n int, fn func(i int) int) map[int]int {
	t.Helper()
	statuses := make([]int, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			statuses[i] = fn(i)
		}()
	}
	close(start)
	wg.Wait()
	counts := map[int]int{}
	for _, s := range statuses {
		counts[s]++
	}
	return counts
}

func TestConcurrentRequestsForLastSlot(t *testing.T) {
	h := newHarness(t)
	_, c := h.userWithPlan("basic", plans.Basic)
	for i := range 4 {
		createProject(t, c, fmt.Sprintf("Проект %d", i), false)
	}
	counts := race(t, 6, func(i int) int {
		return rawPost(c, "/api/projects", fmt.Sprintf(`{"name":"Гонка %d"}`, i))
	})
	if counts[http.StatusCreated] != 1 || counts[http.StatusForbidden] != 5 {
		t.Fatalf("projects race: %v", counts)
	}

	owner, oc := h.userWithPlan("tasker", plans.Basic)
	inbox, err := h.store.InboxProject(context.Background(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	h.fillOpenTasks(owner.ID, inbox.ID, 199)
	counts = race(t, 6, func(i int) int {
		return rawPost(oc, "/api/projects/"+itoa(inbox.ID)+"/tasks", fmt.Sprintf(`{"title":"Гонка %d"}`, i))
	})
	if counts[http.StatusCreated] != 1 || counts[http.StatusForbidden] != 5 {
		t.Fatalf("tasks race: %v", counts)
	}

	_, mo := h.userWithPlan("mowner", plans.Basic)
	p := createProject(t, mo, "Игра", true)
	addMember(t, mo, p.ID, "basic")
	token := createInvite(t, mo, p.ID)
	joiners := make([]*client, 5)
	for i := range joiners {
		_, joiners[i] = h.userWithPlan(fmt.Sprintf("joiner%d", i), plans.Basic)
	}
	counts = race(t, len(joiners), func(i int) int {
		return rawPost(joiners[i], "/api/invites/"+token+"/accept", `{}`)
	})
	if counts[http.StatusOK] != 1 || counts[http.StatusForbidden] != 4 {
		t.Fatalf("members race: %v", counts)
	}
}

func TestDowngradeKeepsEverything(t *testing.T) {
	h := newHarness(t)
	u, c := h.userWithPlan("rich", plans.Plus)
	var projects []store.Project
	for i := range 7 {
		projects = append(projects, createProject(t, c, fmt.Sprintf("Проект %d", i), i < 3))
	}
	task := createTask(t, c, projects[0].ID, map[string]any{"title": "Задача"})
	if _, err := h.store.SetPlan(context.Background(), u.ID, plans.Basic, nil); err != nil {
		t.Fatal(err)
	}

	var list []store.Project
	c.do(http.MethodGet, "/api/projects", nil).json(t, &list)
	if len(list) != 8 {
		t.Fatalf("all projects must stay after downgrade: %d", len(list))
	}
	expectStatus(t, patchProject(c, projects[1].ID, map[string]any{"name": "Новое имя"}), http.StatusOK)
	expectStatus(t, c.do(http.MethodPatch, "/api/tasks/"+itoa(task.ID), map[string]any{"title": "Правка", "status": "done"}), http.StatusOK)
	expectStatus(t, c.do(http.MethodPatch, "/api/tasks/"+itoa(task.ID), map[string]any{"status": "todo"}), http.StatusOK)
	expectStatus(t, c.do(http.MethodPost, "/api/projects/"+itoa(projects[2].ID)+"/tasks", map[string]any{"title": "Новая задача"}), http.StatusCreated)
	expectStatus(t, patchProject(c, projects[3].ID, map[string]any{"archived": true}), http.StatusOK)
	expectLimit(t, c.do(http.MethodPost, "/api/projects", map[string]any{"name": "Лишний"}), plans.LimitProjects, 5, 6, plans.Basic, "")
}

func TestAdminIsUnlimited(t *testing.T) {
	h := newHarness(t)
	admin := h.createUser("boss", "password-1", store.RoleAdmin, false)
	if _, err := h.store.SetPlan(context.Background(), admin.ID, plans.Basic, nil); err != nil {
		t.Fatal(err)
	}
	c := h.client()
	c.mustLogin("boss", "password-1")
	for i := range 7 {
		createProject(t, c, fmt.Sprintf("Проект %d", i), true)
	}
	inbox, err := h.store.InboxProject(context.Background(), admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	h.fillOpenTasks(admin.ID, inbox.ID, 201)
	var me struct {
		Plan   string         `json:"plan"`
		Limits map[string]any `json:"limits"`
	}
	c.do(http.MethodGet, "/api/auth/me", nil).json(t, &me)
	if me.Plan != plans.Unlimited || me.Limits["projects"] != nil || me.Limits["members"] != float64(20) {
		t.Fatalf("admin must be unlimited: %+v", me)
	}
}

type planRecorder struct {
	sent chan string
}

func (p *planRecorder) SendAssigned(context.Context, int64, notify.Assigned) error { return nil }
func (p *planRecorder) SendDone(context.Context, int64, notify.Done) error         { return nil }
func (p *planRecorder) SendAddedToProject(context.Context, int64, notify.ProjectEvent) error {
	return nil
}
func (p *planRecorder) SendJoined(context.Context, int64, notify.ProjectEvent) error { return nil }
func (p *planRecorder) SendPlanChanged(_ context.Context, chatID int64, m notify.PlanChanged) error {
	until := "бессрочно"
	if m.Until != nil {
		until = *m.Until
	}
	p.sent <- fmt.Sprintf("%d|%s|%s", chatID, m.Plan, until)
	return nil
}

func newCollabHarness(t *testing.T, sender notify.Sender) *harness {
	t.Helper()
	st := store.New(testdb.New(t))
	clock := &fakeClock{now: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	hasher := auth.NewHasher([]byte("test-secret-test-secret-test-secret"))
	notifier := &fakeNotifier{sent: make(chan sentReset, 4)}
	api := httpapi.New(httpapi.Options{
		Store:           st,
		Sessions:        auth.NewSessions(st, hasher, false, clock.Now, log),
		Hasher:          hasher,
		Notifier:        notifier,
		Collab:          notify.New(st, sender, log),
		AppURL:          "https://task.example.com",
		BotUsername:     "test_bot",
		DefaultTimezone: "Asia/Bishkek",
		Log:             log,
		Now:             clock.Now,
	})
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)
	return &harness{t: t, store: st, clock: clock, server: srv, notifier: notifier}
}

func TestAdminPlanEndpoints(t *testing.T) {
	rec := &planRecorder{sent: make(chan string, 4)}
	h := newCollabHarness(t, rec)
	h.createUser("boss", "password-1", store.RoleAdmin, false)
	admin := h.client()
	admin.mustLogin("boss", "password-1")
	user, uc := h.userWithPlan("friend", plans.Basic)
	ctx := context.Background()
	if err := h.store.CreateCode(ctx, user.ID, "plan-code", store.CodeTelegramLink, h.clock.Now(), h.clock.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.LinkTelegramWithCode(ctx, "plan-code", 4242, nil, h.clock.Now()); err != nil {
		t.Fatal(err)
	}

	secret := createProject(t, uc, "СекретныйПроект", true)
	createTask(t, uc, secret.ID, map[string]any{"title": "СекретнаяЗадача"})

	expectStatus(t, uc.do(http.MethodPatch, "/api/admin/users/"+itoa(user.ID)+"/plan", map[string]any{"plan": "unlimited"}), http.StatusForbidden)
	expectStatus(t, uc.do(http.MethodGet, "/api/admin/users", nil), http.StatusForbidden)

	r := admin.do(http.MethodGet, "/api/admin/users", nil)
	expectStatus(t, r, http.StatusOK)
	if strings.Contains(string(r.body), "Секретн") {
		t.Fatal("admin must not see project or task names")
	}
	var users []struct {
		Login  string         `json:"login"`
		Plan   string         `json:"plan"`
		Usage  store.Usage    `json:"usage"`
		Limits map[string]any `json:"limits"`
	}
	r.json(t, &users)
	for _, u := range users {
		switch u.Login {
		case "boss":
			if u.Plan != plans.Unlimited {
				t.Fatalf("admin row: %+v", u)
			}
		case "friend":
			if u.Plan != plans.Basic || u.Usage.Projects != 1 || u.Usage.SharedProjects != 1 || u.Usage.OpenTasks != 1 || u.Limits["open_tasks"] != float64(200) {
				t.Fatalf("user row: %+v", u)
			}
		}
	}

	path := "/api/admin/users/" + itoa(user.ID) + "/plan"
	expectStatus(t, admin.do(http.MethodPatch, path, map[string]any{"plan": "gold"}), http.StatusBadRequest)
	expectStatus(t, admin.do(http.MethodPatch, path, map[string]any{"plan": "plus", "expires_at": "2026-11-30"}), http.StatusBadRequest)
	boss, _ := h.store.UserByLogin(ctx, "boss")
	expectStatus(t, admin.do(http.MethodPatch, "/api/admin/users/"+itoa(boss.ID)+"/plan", map[string]any{"plan": "basic"}), http.StatusBadRequest)

	if err := h.store.MarkPlanWarned(ctx, user.ID, h.clock.Now()); err != nil {
		t.Fatal(err)
	}
	r = admin.do(http.MethodPatch, path, map[string]any{"plan": "plus", "expires_at": "2027-03-01"})
	expectStatus(t, r, http.StatusOK)
	var resp struct {
		Plan      string     `json:"plan"`
		ExpiresAt *time.Time `json:"plan_expires_at"`
		Until     *string    `json:"plan_until"`
	}
	r.json(t, &resp)
	if resp.Plan != plans.Plus || resp.Until == nil || *resp.Until != "2027-03-01" || resp.ExpiresAt == nil ||
		!resp.ExpiresAt.Equal(time.Date(2027, 3, 1, 18, 0, 0, 0, time.UTC)) {
		t.Fatalf("plan response: %+v", resp)
	}
	updated, _ := h.store.UserByID(ctx, user.ID)
	if updated.PlanWarnedAt != nil {
		t.Fatal("changing the plan must reset the warning mark")
	}
	select {
	case msg := <-rec.sent:
		if msg != "4242|plus|2027-03-01" {
			t.Fatalf("plan notification: %s", msg)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("plan notification was not sent")
	}

	expectStatus(t, admin.do(http.MethodPatch, path, map[string]any{"plan": "unlimited", "expires_at": nil}), http.StatusOK)
	if msg := <-rec.sent; msg != "4242|unlimited|бессрочно" {
		t.Fatalf("plan notification: %s", msg)
	}

	r = admin.do(http.MethodPost, "/api/admin/users", map[string]any{"login": "newbie", "name": "Новичок"})
	expectStatus(t, r, http.StatusCreated)
	if nb, _ := h.store.UserByLogin(ctx, "newbie"); nb.Plan != plans.Basic {
		t.Fatalf("new users default to basic: %s", nb.Plan)
	}
	expectStatus(t, admin.do(http.MethodPost, "/api/admin/users", map[string]any{"login": "plusser", "plan": "plus"}), http.StatusCreated)
	if pu, _ := h.store.UserByLogin(ctx, "plusser"); pu.Plan != plans.Plus {
		t.Fatalf("plan on creation: %s", pu.Plan)
	}
	expectStatus(t, admin.do(http.MethodPost, "/api/admin/users", map[string]any{"login": "golden", "plan": "gold"}), http.StatusBadRequest)

	var table []plans.Info
	uc.do(http.MethodGet, "/api/plans", nil).json(t, &table)
	if len(table) != 3 || table[0].ID != plans.Basic || table[2].ID != plans.Unlimited {
		t.Fatalf("plans table: %+v", table)
	}
}
