package bot

import (
	"sync"
	"time"
)

type step int

const (
	stepTitle step = iota + 1
	stepConfirm
	stepProject
	stepDue
	stepRemind
	stepAssignee
)

type dialog struct {
	step         step
	title        string
	projectID    int64
	assigneeID   *int64
	assigneeName string
	due          *string
	expires      time.Time
}

type dialogs struct {
	mu          sync.Mutex
	ttl         time.Duration
	now         func() time.Time
	items       map[int64]dialog
	lastProject map[int64]int64
}

func newDialogs(ttl time.Duration, now func() time.Time) *dialogs {
	return &dialogs{ttl: ttl, now: now, items: make(map[int64]dialog), lastProject: make(map[int64]int64)}
}

func (d *dialogs) get(chatID int64) (dialog, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	item, ok := d.items[chatID]
	if !ok {
		return dialog{}, false
	}
	if d.now().After(item.expires) {
		delete(d.items, chatID)
		return dialog{}, false
	}
	return item, true
}

func (d *dialogs) set(chatID int64, item dialog) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	item.expires = now.Add(d.ttl)
	d.items[chatID] = item
	for id, other := range d.items {
		if now.After(other.expires) {
			delete(d.items, id)
		}
	}
}

func (d *dialogs) clear(chatID int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.items, chatID)
}

func (d *dialogs) rememberProject(chatID, projectID int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.lastProject[chatID] = projectID
}

func (d *dialogs) lastProjectFor(chatID int64) int64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.lastProject[chatID]
}
