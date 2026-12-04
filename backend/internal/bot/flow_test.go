package bot

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	tele "gopkg.in/telebot.v3"

	"github.com/remembermewho/personal-task-tracker/backend/internal/auth"
	"github.com/remembermewho/personal-task-tracker/backend/internal/scheduler"
	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
	"github.com/remembermewho/personal-task-tracker/backend/internal/testdb"
)

type apiCall struct {
	method  string
	payload map[string]any
}

type fakeTelegram struct {
	mu    sync.Mutex
	calls []apiCall
	fail  string
}

func (f *fakeTelegram) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	var payload map[string]any
	_ = json.NewDecoder(r.Body).Decode(&payload)
	f.mu.Lock()
	f.calls = append(f.calls, apiCall{method: method, payload: payload})
	fail := f.fail
	f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	if fail != "" && method == "sendMessage" {
		_, _ = w.Write([]byte(fail))
		return
	}
	if method == "answerCallbackQuery" {
		_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
		return
	}
	_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":100,"date":0,"chat":{"id":555,"type":"private"},"text":"ok"}}`))
}

func (f *fakeTelegram) last(t *testing.T, methods ...string) apiCall {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.calls) - 1; i >= 0; i-- {
		for _, m := range methods {
			if f.calls[i].method == m {
				return f.calls[i]
			}
		}
	}
	t.Fatalf("no %v call recorded", methods)
	return apiCall{}
}

func (f *fakeTelegram) lastText(t *testing.T) string {
	t.Helper()
	text, _ := f.last(t, "sendMessage", "editMessageText").payload["text"].(string)
	return text
}

func (f *fakeTelegram) lastToast(t *testing.T) string {
	t.Helper()
	text, _ := f.last(t, "answerCallbackQuery").payload["text"].(string)
	return text
}

func (f *fakeTelegram) buttons(t *testing.T) []map[string]any {
	t.Helper()
	call := f.last(t, "sendMessage", "editMessageText")
	raw, ok := call.payload["reply_markup"]
	if !ok {
		return nil
	}
	var markup struct {
		InlineKeyboard [][]map[string]any `json:"inline_keyboard"`
	}
	switch v := raw.(type) {
	case string:
		_ = json.Unmarshal([]byte(v), &markup)
	default:
		data, _ := json.Marshal(v)
		_ = json.Unmarshal(data, &markup)
	}
	var out []map[string]any
	for _, r := range markup.InlineKeyboard {
		out = append(out, r...)
	}
	return out
}

func (f *fakeTelegram) hasButton(t *testing.T, data string) bool {
	t.Helper()
	for _, b := range f.buttons(t) {
		if b["callback_data"] == data {
			return true
		}
	}
	return false
}

type flow struct {
	t        *testing.T
	ctx      context.Context
	bot      *Bot
	tg       *fakeTelegram
	store    *store.Store
	now      time.Time
	chatID   int64
	updateID int
}

func newFlow(t *testing.T) *flow {
	t.Helper()
	st := store.New(testdb.New(t))
	tg := &fakeTelegram{}
	srv := httptest.NewServer(tg)
	t.Cleanup(srv.Close)

	f := &flow{t: t, ctx: context.Background(), tg: tg, store: st, chatID: 555, now: time.Date(2026, 12, 1, 4, 0, 0, 0, time.UTC)}
	b, err := build(Options{
		Token:  "test-token",
		APIURL: srv.URL,
		AppURL: "https://task.example.com",
		Store:  st,
		Hasher: auth.NewHasher([]byte("test-secret-test-secret-test-secret")),
		Log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:    func() time.Time { return f.now },
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	f.bot = b
	return f
}

func (f *flow) chat() *tele.Chat {
	return &tele.Chat{ID: f.chatID, Type: tele.ChatPrivate}
}

func (f *flow) text(text string) {
	f.updateID++
	f.bot.tb.ProcessUpdate(tele.Update{ID: f.updateID, Message: &tele.Message{
		ID: f.updateID, Text: text, Chat: f.chat(), Sender: &tele.User{ID: f.chatID, Username: "alice_tg"},
	}})
}

func (f *flow) press(data string) {
	f.updateID++
	f.bot.tb.ProcessUpdate(tele.Update{ID: f.updateID, Callback: &tele.Callback{
		ID: "cb", Data: data, Sender: &tele.User{ID: f.chatID},
		Message: &tele.Message{ID: 100, Chat: f.chat()},
	}})
}

func (f *flow) linkUser(login string) store.User {
	f.t.Helper()
	u, err := f.store.CreateUser(f.ctx, store.NewUser{Login: login, Name: "Алиса", PasswordHash: "x", Role: store.RoleUser, Timezone: "Asia/Bishkek"})
	if err != nil {
		f.t.Fatal(err)
	}
	code := "link-" + login
	if err := f.store.CreateCode(f.ctx, u.ID, f.bot.hasher.Hash(code), store.CodeTelegramLink, f.now, f.now.Add(15*time.Minute)); err != nil {
		f.t.Fatal(err)
	}
	f.text("/start " + code)
	return u
}

func TestBotLinking(t *testing.T) {
	f := newFlow(t)

	f.text("привет")
	if !strings.Contains(f.tg.lastText(t), "не подключён") {
		t.Fatalf("unlinked chat reply: %q", f.tg.lastText(t))
	}

	f.text("/start wrong-code")
	if !strings.Contains(f.tg.lastText(t), "Ссылка устарела") {
		t.Fatalf("bad code reply: %q", f.tg.lastText(t))
	}

	u := f.linkUser("alice")
	if !strings.Contains(f.tg.lastText(t), "Аккаунт подключён, Алиса!") {
		t.Fatalf("link reply: %q", f.tg.lastText(t))
	}
	link, err := f.store.TelegramLinkByUser(f.ctx, u.ID)
	if err != nil || link.ChatID != f.chatID || link.Username == nil || *link.Username != "alice_tg" {
		t.Fatalf("link not stored: %v %+v", err, link)
	}

	other, _ := f.store.CreateUser(f.ctx, store.NewUser{Login: "bob", Name: "Боб", PasswordHash: "x", Role: store.RoleUser, Timezone: "UTC"})
	_ = f.store.CreateCode(f.ctx, other.ID, f.bot.hasher.Hash("bob-code"), store.CodeTelegramLink, f.now, f.now.Add(time.Minute))
	f.text("/start bob-code")
	if !strings.Contains(f.tg.lastText(t), "уже подключён к другому аккаунту") {
		t.Fatalf("second account reply: %q", f.tg.lastText(t))
	}

	if err := f.store.SetBlocked(f.ctx, u.ID, true); err != nil {
		t.Fatal(err)
	}
	f.text(BtnToday)
	if f.tg.lastText(t) != "Аккаунт заблокирован" {
		t.Fatalf("blocked reply: %q", f.tg.lastText(t))
	}
}

func TestBotAddTaskFlow(t *testing.T) {
	f := newFlow(t)
	u := f.linkUser("alice")
	inbox, err := f.store.InboxProject(f.ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}

	f.text(BtnAdd)
	if !strings.Contains(f.tg.lastText(t), "Как назвать задачу?") {
		t.Fatalf("step 1: %q", f.tg.lastText(t))
	}
	f.text("Нарисовать <героя>")
	if !strings.Contains(f.tg.lastText(t), "Нарисовать &lt;героя&gt;") || !f.tg.hasButton(t, cb(ActNewProject, inbox.ID)) {
		t.Fatalf("step 2: %q", f.tg.lastText(t))
	}
	f.press(cb(ActNewProject, inbox.ID))
	if !strings.Contains(f.tg.lastText(t), "Какой срок?") || !f.tg.hasButton(t, cb(ActNewCalendar, 0, "2026-12")) {
		t.Fatalf("step 3: %q", f.tg.lastText(t))
	}
	f.press(cb(ActNewCalendar, 0, "2026-12"))
	if !f.tg.hasButton(t, cb(ActNewDue, 0, "2026-12-20")) || f.tg.hasButton(t, cb(ActNewDue, 0, "2026-11-30")) {
		t.Fatal("calendar must offer future days only")
	}
	f.press(cb(ActNewDue, 0, MoveTomorrow))
	if !strings.Contains(f.tg.lastText(t), "Напомнить?") {
		t.Fatalf("step 4: %q", f.tg.lastText(t))
	}
	f.press(cb(ActNewHours, 0))
	f.press(cb(ActNewMinutes, 0, "19"))
	f.press(cb(ActNewRemind, 0, "1930"))
	summary := f.tg.lastText(t)
	if !strings.Contains(summary, "Задача создана") || !strings.Contains(summary, "завтра в 19:30") {
		t.Fatalf("summary: %q", summary)
	}

	tasks, err := f.store.ListProjectTasks(f.ctx, u.ID, inbox.ID, "")
	if err != nil || len(tasks) != 1 {
		t.Fatalf("task not created: %v %d", err, len(tasks))
	}
	task := tasks[0]
	if task.Title != "Нарисовать <героя>" || task.DueDate == nil || *task.DueDate != "2026-12-02" {
		t.Fatalf("unexpected task %+v", task)
	}
	reminders, _ := f.store.ListReminders(f.ctx, u.ID, task.ID)
	if len(reminders) != 1 || !reminders[0].RemindAt.Equal(time.Date(2026, 12, 2, 13, 30, 0, 0, time.UTC)) {
		t.Fatalf("unexpected reminders %+v", reminders)
	}
	if !strings.Contains(f.tg.buttons(t)[0]["url"].(string), "/tasks/") {
		t.Fatal("summary must link to the site")
	}

	f.press(cb(ActNewRemind, 0, "0900"))
	if f.tg.lastToast(t) != "Сценарий устарел — начните заново" {
		t.Fatalf("stale toast: %q", f.tg.lastToast(t))
	}
}

func TestBotFreeTextAndCancel(t *testing.T) {
	f := newFlow(t)
	u := f.linkUser("alice")
	f.text("Позвонить маме")
	if f.tg.lastText(t) != "Создать задачу «Позвонить маме»?" {
		t.Fatalf("confirm: %q", f.tg.lastText(t))
	}
	f.press(cb(ActCancel, 0))
	if f.tg.lastText(t) != "Отменено." {
		t.Fatalf("cancel: %q", f.tg.lastText(t))
	}

	f.text("Позвонить маме")
	f.press(cb(ActNewConfirm, 0))
	inbox, _ := f.store.InboxProject(f.ctx, u.ID)
	f.press(cb(ActNewProject, inbox.ID))
	f.press(cb(ActNewDue, 0, MoveNone))
	f.press(cb(ActNewRemind, 0, MoveNone))
	tasks, _ := f.store.ListProjectTasks(f.ctx, u.ID, inbox.ID, "")
	if len(tasks) != 1 || tasks[0].DueDate != nil {
		t.Fatalf("unexpected tasks %+v", tasks)
	}
}

func TestBotTodayAndCard(t *testing.T) {
	f := newFlow(t)
	u := f.linkUser("alice")
	inbox, _ := f.store.InboxProject(f.ctx, u.ID)
	today := "2026-12-01"
	task, err := f.store.CreateTask(f.ctx, u.ID, inbox.ID, store.TaskInput{Title: "Сегодняшняя", DueDate: &today}, f.now)
	if err != nil {
		t.Fatal(err)
	}

	f.text(BtnToday)
	if !strings.Contains(f.tg.lastText(t), "Сегодняшняя") || !f.tg.hasButton(t, cb(ActTodayDone, task.ID)) {
		t.Fatalf("today: %q", f.tg.lastText(t))
	}
	f.press(cb(ActTodayMoveMenu, task.ID))
	f.press(cb(ActTodayMove, task.ID, MoveWeek))
	got, _ := f.store.GetTask(f.ctx, u.ID, task.ID)
	if got.DueDate == nil || *got.DueDate != "2026-12-08" {
		t.Fatalf("postpone: %+v", got.DueDate)
	}
	if !strings.Contains(f.tg.lastText(t), "задач нет") {
		t.Fatalf("today after move: %q", f.tg.lastText(t))
	}

	f.text(BtnProjects)
	if !f.tg.hasButton(t, cb(ActProjectTasks, inbox.ID)) {
		t.Fatal("projects list")
	}
	f.press(cb(ActProjectTasks, inbox.ID))
	f.press(cb(ActCardView, task.ID))
	if !strings.Contains(f.tg.lastText(t), "Статус: Сделать") {
		t.Fatalf("card: %q", f.tg.lastText(t))
	}
	f.press(cb(ActCardRemindSet, task.ID, "0900"))
	if !strings.Contains(f.tg.lastToast(t), "8 дек в 09:00") {
		t.Fatalf("remind toast: %q", f.tg.lastToast(t))
	}
	f.press(cb(ActCardDone, task.ID))
	got, _ = f.store.GetTask(f.ctx, u.ID, task.ID)
	if got.Status != store.StatusDone {
		t.Fatal("card done did not complete the task")
	}
	if f.tg.hasButton(t, cb(ActCardDone, task.ID)) {
		t.Fatal("done button must disappear")
	}

	stranger, _ := f.store.CreateUser(f.ctx, store.NewUser{Login: "eve", Name: "Ева", PasswordHash: "x", Role: store.RoleUser, Timezone: "UTC"})
	strangerInbox, _ := f.store.InboxProject(f.ctx, stranger.ID)
	foreign, _ := f.store.CreateTask(f.ctx, stranger.ID, strangerInbox.ID, store.TaskInput{Title: "Чужая"}, f.now)
	for _, data := range []string{cb(ActCardDone, foreign.ID), cb(ActTodayDone, foreign.ID), cb(ActReminderDone, foreign.ID), cb(ActProjectTasks, strangerInbox.ID)} {
		f.press(data)
		if !strings.Contains(f.tg.lastToast(t), "Не найдено") {
			t.Fatalf("%s: toast %q", data, f.tg.lastToast(t))
		}
	}
	foreignTask, _ := f.store.GetTask(f.ctx, stranger.ID, foreign.ID)
	if foreignTask.Status != store.StatusTodo {
		t.Fatal("foreign task was changed")
	}
}

func TestBotReminderButtons(t *testing.T) {
	f := newFlow(t)
	u := f.linkUser("alice")
	inbox, _ := f.store.InboxProject(f.ctx, u.ID)
	task, _ := f.store.CreateTask(f.ctx, u.ID, inbox.ID, store.TaskInput{Title: "Созвон"}, f.now)

	err := f.bot.SendReminder(f.ctx, f.chatID, scheduler.ReminderMessage{TaskID: task.ID, TaskTitle: task.Title, ProjectName: "Входящие", Timezone: "Asia/Bishkek", LocalTime: "10:00"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(f.tg.lastText(t), "⏰ <b>Созвон</b>") || !f.tg.hasButton(t, cb(ActReminderTomorrow, task.ID, "1000")) {
		t.Fatalf("reminder: %q", f.tg.lastText(t))
	}

	f.press(cb(ActReminderHour, task.ID))
	if !strings.Contains(f.tg.lastText(t), "в 11:00") {
		t.Fatalf("+1h: %q", f.tg.lastText(t))
	}
	f.press(cb(ActReminderTomorrow, task.ID, "1000"))
	got, _ := f.store.GetTask(f.ctx, u.ID, task.ID)
	if got.DueDate == nil || *got.DueDate != "2026-12-02" {
		t.Fatalf("tomorrow due: %v", got.DueDate)
	}
	reminders, _ := f.store.PendingTaskReminders(f.ctx, u.ID, task.ID)
	if len(reminders) != 2 || !reminders[1].RemindAt.Equal(time.Date(2026, 12, 2, 4, 0, 0, 0, time.UTC)) {
		t.Fatalf("reminders: %+v", reminders)
	}
	f.press(cb(ActReminderDone, task.ID))
	if f.tg.lastText(t) != "✅ <b>Созвон</b> — готово" {
		t.Fatalf("done: %q", f.tg.lastText(t))
	}

	f.tg.fail = `{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`
	err = f.bot.SendDigest(f.ctx, f.chatID, scheduler.DigestMessage{Date: "2026-12-01"})
	if err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("blocked bot must be reported as unavailable, got %v", err)
	}
}

func TestBotSettings(t *testing.T) {
	f := newFlow(t)
	u := f.linkUser("alice")
	f.text(BtnSettings)
	if !strings.Contains(f.tg.lastText(t), "включён, в 08:00") {
		t.Fatalf("settings: %q", f.tg.lastText(t))
	}
	f.press(cb(ActDigestTime, 0, "0700"))
	f.press(cb(ActDigestToggle, 0))
	got, _ := f.store.UserByID(f.ctx, u.ID)
	if got.DigestTime != "07:00" || got.DigestEnabled {
		t.Fatalf("settings not saved: %s %v", got.DigestTime, got.DigestEnabled)
	}
}
