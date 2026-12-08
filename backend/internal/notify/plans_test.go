package notify_test

import (
	"context"
	"testing"

	"github.com/remembermewho/personal-task-tracker/backend/internal/notify"
	"github.com/remembermewho/personal-task-tracker/backend/internal/plans"
)

func (f *fakeSender) SendPlanChanged(_ context.Context, chatID int64, m notify.PlanChanged) error {
	until := "бессрочно"
	if m.Until != nil {
		until = *m.Until
	}
	return f.add("plan", chatID, m.Plan+"|"+until)
}

func TestPlanChangedNotification(t *testing.T) {
	e := newEnv(t)
	linked := e.user("linked", "Связан", 303)
	plain := e.user("plain", "Без бота", 0)

	until := "2027-03-01"
	e.n.PlanChanged(e.ctx, linked.ID, plans.Plus, &until)
	e.n.PlanChanged(e.ctx, linked.ID, plans.Unlimited, nil)
	e.n.PlanChanged(e.ctx, plain.ID, plans.Plus, nil)
	e.expect(sent{"plan", 303, "plus|2027-03-01"}, sent{"plan", 303, "unlimited|бессрочно"})

	if err := e.store.SetBlocked(e.ctx, linked.ID, true); err != nil {
		t.Fatal(err)
	}
	e.n.PlanChanged(e.ctx, linked.ID, plans.Plus, nil)
	e.expect()
}
