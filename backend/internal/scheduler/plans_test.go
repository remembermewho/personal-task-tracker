package scheduler_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/remembermewho/personal-task-tracker/backend/internal/plans"
	"github.com/remembermewho/personal-task-tracker/backend/internal/scheduler"
	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
)

type planSent struct {
	kind   string
	chatID int64
	msg    scheduler.PlanMessage
}

var (
	planMu   sync.Mutex
	planLogs = map[*fakeSender][]planSent{}
)

func (f *fakeSender) recordPlan(kind string, chatID int64, m scheduler.PlanMessage) error {
	f.mu.Lock()
	err := f.err
	f.mu.Unlock()
	if err != nil {
		return err
	}
	planMu.Lock()
	defer planMu.Unlock()
	planLogs[f] = append(planLogs[f], planSent{kind: kind, chatID: chatID, msg: m})
	return nil
}

func (f *fakeSender) SendPlanExpired(_ context.Context, chatID int64, m scheduler.PlanMessage) error {
	return f.recordPlan("expired", chatID, m)
}

func (f *fakeSender) SendPlanWarning(_ context.Context, chatID int64, m scheduler.PlanMessage) error {
	return f.recordPlan("warning", chatID, m)
}

func (f *fakeSender) planMessages() []planSent {
	planMu.Lock()
	defer planMu.Unlock()
	return append([]planSent(nil), planLogs[f]...)
}

func (e *env) setPlan(t *testing.T, userID int64, plan string, expires *time.Time) {
	t.Helper()
	if _, err := e.store.SetPlan(e.ctx, userID, plan, expires); err != nil {
		t.Fatal(err)
	}
}

func TestPlanExpiryDowngradesAndNotifies(t *testing.T) {
	e := newEnv(t, true)
	past := e.now.Add(-time.Minute)
	e.setPlan(t, e.user.ID, plans.Plus, &past)
	e.task(t, "Остаётся", store.StatusTodo, nil)

	if err := e.sched.ProcessPlans(e.ctx); err != nil {
		t.Fatal(err)
	}
	u, err := e.store.UserByID(e.ctx, e.user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if u.Plan != plans.Basic || u.PlanExpiresAt != nil {
		t.Fatalf("plan after expiry: %s %v", u.Plan, u.PlanExpiresAt)
	}
	got := e.sender.planMessages()
	if len(got) != 1 || got[0].kind != "expired" || got[0].chatID != 777 || got[0].msg.OldPlan != plans.Plus || got[0].msg.Plan != plans.Basic {
		t.Fatalf("expiry message: %+v", got)
	}
	tasks, err := e.store.ListProjectTasks(e.ctx, e.user.ID, e.inbox.ID, "")
	if err != nil || len(tasks) != 1 {
		t.Fatalf("data must stay after downgrade: %v %d", err, len(tasks))
	}

	if err := e.sched.ProcessPlans(e.ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.sender.planMessages()) != 1 {
		t.Fatal("expiry must be reported once")
	}
}

func TestPlanWarningOnceAndResetByAdmin(t *testing.T) {
	e := newEnv(t, true)
	soon := e.now.Add(2 * 24 * time.Hour)
	e.setPlan(t, e.user.ID, plans.Plus, &soon)

	for range 3 {
		if err := e.sched.ProcessPlans(e.ctx); err != nil {
			t.Fatal(err)
		}
	}
	got := e.sender.planMessages()
	if len(got) != 1 || got[0].kind != "warning" || got[0].msg.Plan != plans.Plus || got[0].msg.Until != "2026-12-03" {
		t.Fatalf("warning must be sent exactly once: %+v", got)
	}

	later := e.now.Add(10 * 24 * time.Hour)
	e.setPlan(t, e.user.ID, plans.Plus, &later)
	if err := e.sched.ProcessPlans(e.ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.sender.planMessages()) != 1 {
		t.Fatal("no warning more than 3 days before expiry")
	}

	e.setPlan(t, e.user.ID, plans.Plus, &soon)
	if err := e.sched.ProcessPlans(e.ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.sender.planMessages(); len(got) != 2 || got[1].kind != "warning" {
		t.Fatalf("changing the plan must reset the warning: %+v", got)
	}
}

func TestPlanWarningWithoutTelegramIsMarked(t *testing.T) {
	e := newEnv(t, false)
	soon := e.now.Add(24 * time.Hour)
	e.setPlan(t, e.user.ID, plans.Plus, &soon)
	if err := e.sched.ProcessPlans(e.ctx); err != nil {
		t.Fatal(err)
	}
	u, err := e.store.UserByID(e.ctx, e.user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if u.PlanWarnedAt == nil || len(e.sender.planMessages()) != 0 {
		t.Fatalf("warning must be marked without sending: %v", u.PlanWarnedAt)
	}
}

func TestPlanCheckRunsHourly(t *testing.T) {
	e := newEnv(t, true)
	e.sched.Tick(e.ctx)
	past := e.now.Add(-time.Minute)
	e.setPlan(t, e.user.ID, plans.Plus, &past)
	e.now = e.now.Add(30 * time.Minute)
	e.sched.Tick(e.ctx)
	if len(e.sender.planMessages()) != 0 {
		t.Fatal("plans must be checked once an hour")
	}
	e.now = e.now.Add(31 * time.Minute)
	e.sched.Tick(e.ctx)
	if got := e.sender.planMessages(); len(got) != 1 || got[0].kind != "expired" {
		t.Fatalf("hourly check: %+v", got)
	}
}
