package notify

import (
	"context"
	"log/slog"

	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
)

type Assigned struct {
	TaskID      int64
	TaskTitle   string
	ProjectName string
}

type Done struct {
	TaskID      int64
	TaskTitle   string
	ProjectName string
	ActorName   string
}

type ProjectEvent struct {
	ProjectID   int64
	ProjectName string
	ActorName   string
}

type PlanChanged struct {
	Plan  string
	Until *string
}

type Sender interface {
	SendPlanChanged(ctx context.Context, chatID int64, m PlanChanged) error
	SendAssigned(ctx context.Context, chatID int64, m Assigned) error
	SendDone(ctx context.Context, chatID int64, m Done) error
	SendAddedToProject(ctx context.Context, chatID int64, m ProjectEvent) error
	SendJoined(ctx context.Context, chatID int64, m ProjectEvent) error
}

type Notifier struct {
	store  *store.Store
	sender Sender
	log    *slog.Logger
}

func New(st *store.Store, sender Sender, log *slog.Logger) *Notifier {
	return &Notifier{store: st, sender: sender, log: log}
}

func DisplayName(u store.User) string {
	if u.Name != "" {
		return u.Name
	}
	return "Участник"
}

func AssignedRecipient(actorID int64, before *store.Task, after store.Task) (int64, bool) {
	if !after.ProjectShared || after.AssigneeID == nil || *after.AssigneeID == actorID {
		return 0, false
	}
	if before != nil && before.ProjectShared && before.AssigneeID != nil && *before.AssigneeID == *after.AssigneeID {
		return 0, false
	}
	return *after.AssigneeID, true
}

func DoneRecipient(actorID int64, before, after store.Task) (int64, bool) {
	if !after.ProjectShared || after.Status != store.StatusDone || before.Status == store.StatusDone {
		return 0, false
	}
	if after.CreatedBy == nil || *after.CreatedBy == actorID {
		return 0, false
	}
	return *after.CreatedBy, true
}

func (n *Notifier) recipient(ctx context.Context, userID, projectID int64, kind string) (store.CollabRecipient, bool) {
	r, ok, err := n.store.CollabRecipient(ctx, userID, projectID, kind)
	if err != nil {
		n.log.Error("load notification recipient", "user_id", userID, "err", err)
		return store.CollabRecipient{}, false
	}
	return r, ok
}

func (n *Notifier) report(err error, kind string, userID int64) {
	if err != nil {
		n.log.Warn("send collab notification", "kind", kind, "user_id", userID, "err", err)
	}
}

func (n *Notifier) TaskCreated(ctx context.Context, actor store.User, task store.Task) {
	if n == nil {
		return
	}
	n.assigned(ctx, actor, nil, task)
}

func (n *Notifier) TaskChanged(ctx context.Context, actor store.User, change store.TaskChange) {
	if n == nil {
		return
	}
	n.assigned(ctx, actor, &change.Before, change.After)
	if to, ok := DoneRecipient(actor.ID, change.Before, change.After); ok {
		if r, ok := n.recipient(ctx, to, change.After.ProjectID, store.NotifyDone); ok {
			n.report(n.sender.SendDone(ctx, r.ChatID, Done{
				TaskID:      change.After.ID,
				TaskTitle:   change.After.Title,
				ProjectName: change.After.ProjectName,
				ActorName:   DisplayName(actor),
			}), store.NotifyDone, to)
		}
	}
}

func (n *Notifier) assigned(ctx context.Context, actor store.User, before *store.Task, after store.Task) {
	to, ok := AssignedRecipient(actor.ID, before, after)
	if !ok {
		return
	}
	r, ok := n.recipient(ctx, to, after.ProjectID, store.NotifyAssigned)
	if !ok {
		return
	}
	n.report(n.sender.SendAssigned(ctx, r.ChatID, Assigned{
		TaskID:      after.ID,
		TaskTitle:   after.Title,
		ProjectName: after.ProjectName,
	}), store.NotifyAssigned, to)
}

func (n *Notifier) MemberAdded(ctx context.Context, actor store.User, project store.Project, memberID int64) {
	if n == nil {
		return
	}
	r, ok := n.recipient(ctx, memberID, project.ID, store.NotifyProject)
	if !ok {
		return
	}
	n.report(n.sender.SendAddedToProject(ctx, r.ChatID, ProjectEvent{
		ProjectID:   project.ID,
		ProjectName: project.Name,
		ActorName:   DisplayName(actor),
	}), "added", memberID)
}

func (n *Notifier) MemberJoined(ctx context.Context, member store.User, info store.InviteInfo) {
	if n == nil {
		return
	}
	r, ok := n.recipient(ctx, info.OwnerID, info.ProjectID, store.NotifyProject)
	if !ok {
		return
	}
	n.report(n.sender.SendJoined(ctx, r.ChatID, ProjectEvent{
		ProjectID:   info.ProjectID,
		ProjectName: info.ProjectName,
		ActorName:   DisplayName(member),
	}), "joined", info.OwnerID)
}

func (n *Notifier) PlanChanged(ctx context.Context, userID int64, plan string, until *string) {
	if n == nil {
		return
	}
	chatID, ok, err := n.store.ChatOf(ctx, userID)
	if err != nil {
		n.log.Error("load plan notification chat", "user_id", userID, "err", err)
		return
	}
	if !ok {
		return
	}
	n.report(n.sender.SendPlanChanged(ctx, chatID, PlanChanged{Plan: plan, Until: until}), "plan", userID)
}
