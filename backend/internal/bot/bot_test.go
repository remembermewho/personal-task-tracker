package bot

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	tele "gopkg.in/telebot.v3"

	"github.com/remembermewho/personal-task-tracker/backend/internal/scheduler"
	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
)

func TestDialogTTL(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	d := newDialogs(15*time.Minute, func() time.Time { return now })
	d.set(1, dialog{step: stepTitle})
	if _, ok := d.get(1); !ok {
		t.Fatal("dialog must exist")
	}
	now = now.Add(14 * time.Minute)
	if _, ok := d.get(1); !ok {
		t.Fatal("dialog must live 15 minutes")
	}
	now = now.Add(2 * time.Minute)
	if _, ok := d.get(1); ok {
		t.Fatal("dialog must expire")
	}
	d.set(2, dialog{step: stepConfirm, title: "x"})
	d.clear(2)
	if _, ok := d.get(2); ok {
		t.Fatal("dialog must be cleared")
	}
	d.rememberProject(3, 42)
	if d.lastProjectFor(3) != 42 {
		t.Fatal("last project not remembered")
	}
}

func TestClassifySendError(t *testing.T) {
	if err := classifySendError(tele.ErrBlockedByUser); !errors.Is(err, scheduler.ErrChatUnavailable) {
		t.Fatalf("blocked: %v", err)
	}
	if err := classifySendError(tele.ErrChatNotFound); !errors.Is(err, scheduler.ErrChatUnavailable) {
		t.Fatalf("chat not found: %v", err)
	}
	netErr := fmt.Errorf("telebot: %w", &net.OpError{Op: "dial", Err: errors.New("refused")})
	if err := classifySendError(netErr); !scheduler.IsTemporary(err) {
		t.Fatalf("network: %v", err)
	}
	if err := classifySendError(tele.NewError(502, "Bad Gateway")); !scheduler.IsTemporary(err) {
		t.Fatalf("5xx: %v", err)
	}
	bad := tele.NewError(400, "Bad Request: can't parse entities")
	if err := classifySendError(bad); scheduler.IsTemporary(err) || errors.Is(err, scheduler.ErrChatUnavailable) {
		t.Fatalf("400 must be permanent: %v", err)
	}
}

func TestCalendarSkipsPastDays(t *testing.T) {
	rows := calendar(monthOf("2026-12-15"), "2026-12-15",
		func(date string) string { return cb(ActTodayMove, 7, date) },
		func(month string) string { return cb(ActTodayCalendar, 7, month) },
		btn("◀ Назад", cb(ActTodayMoveMenu, 7)))

	if rows[0][0].Data != cb(ActNoop, 0) {
		t.Fatal("no navigation to past months")
	}
	if rows[0][2].Data != cb(ActTodayCalendar, 7, "2027-01") {
		t.Fatalf("next month button: %q", rows[0][2].Data)
	}
	var active []string
	for _, r := range rows[2 : len(rows)-1] {
		if len(r) != 7 {
			t.Fatalf("week row has %d cells", len(r))
		}
		for _, cell := range r {
			if strings.HasPrefix(cell.Data, ActTodayMove+":") {
				active = append(active, cell.Data)
			}
			if len(cell.Data) > MaxCallbackBytes {
				t.Fatalf("callback too long: %q", cell.Data)
			}
		}
	}
	if len(active) != 17 || active[0] != "tp:7:2026-12-15" || active[16] != "tp:7:2026-12-31" {
		t.Fatalf("unexpected active days %v", active)
	}
}

func TestTodayViewRender(t *testing.T) {
	due := "2026-11-30"
	view := todayView{
		header:  "<b>Сегодня</b>",
		today:   "2026-12-01",
		overdue: []store.Task{{ID: 1, Title: "Старая <задача>", ProjectName: "Входящие", DueDate: &due}},
		tasks:   []store.Task{{ID: 2, Title: strings.Repeat("Очень длинное название ", 5), ProjectName: "Игра"}},
	}
	text, markup := view.render()
	if !strings.Contains(text, "Старая &lt;задача&gt;") || !strings.Contains(text, "вчера") {
		t.Fatalf("text not escaped or due missing: %s", text)
	}
	if markup == nil || len(markup.InlineKeyboard) != 3 {
		t.Fatal("expected two task rows and refresh row")
	}
	if markup.InlineKeyboard[0][0].Data != "td:1" || markup.InlineKeyboard[0][1].Data != "tm:1" {
		t.Fatalf("unexpected buttons %+v", markup.InlineKeyboard[0])
	}
	if n := len([]rune(markup.InlineKeyboard[1][0].Text)); n > 33 {
		t.Fatalf("button text too long: %d", n)
	}

	empty, none := todayView{header: "H", today: "2026-12-01"}.render()
	if none != nil || !strings.Contains(empty, "задач нет") {
		t.Fatalf("empty view: %q", empty)
	}
}

func TestResolveMove(t *testing.T) {
	today := "2026-12-31"
	if resolveMove(MoveNone, today) != nil {
		t.Fatal("none must be nil")
	}
	cases := map[string]string{MoveToday: "2026-12-31", MoveTomorrow: "2027-01-01", MoveWeek: "2027-01-07", "2027-02-03": "2027-02-03"}
	for arg, want := range cases {
		if got := resolveMove(arg, today); got == nil || *got != want {
			t.Errorf("%s: got %v want %s", arg, got, want)
		}
	}
}

func TestHumanDateAndPlural(t *testing.T) {
	today := "2026-12-01"
	if humanDate("2026-12-02", today) != "завтра" || humanDate("2026-12-12", today) != "12 дек" || humanDate("2027-01-05", today) != "5 янв 2027" {
		t.Fatal("humanDate")
	}
	if plural(1, "задача", "задачи", "задач") != "задача" || plural(3, "задача", "задачи", "задач") != "задачи" ||
		plural(11, "задача", "задачи", "задач") != "задач" || plural(22, "задача", "задачи", "задач") != "задачи" {
		t.Fatal("plural")
	}
}

func TestTelegramAcceptsURL(t *testing.T) {
	if !telegramAcceptsURL("https://task.asmanlabs.com") {
		t.Fatal("public domain must be accepted")
	}
	for _, u := range []string{"http://localhost:5173", "http://127.0.0.1:8080", "ftp://example.com", "task"} {
		if telegramAcceptsURL(u) {
			t.Errorf("%s must be rejected", u)
		}
	}
}
