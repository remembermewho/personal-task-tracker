package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tele "gopkg.in/telebot.v3"

	"github.com/remembermewho/personal-task-tracker/backend/internal/auth"
	"github.com/remembermewho/personal-task-tracker/backend/internal/notify"
	"github.com/remembermewho/personal-task-tracker/backend/internal/plans"
	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
	"github.com/remembermewho/personal-task-tracker/backend/internal/timeutil"
)

const (
	dialogTTL      = 15 * time.Minute
	handlerTimeout = 15 * time.Second
	maxTitleRunes  = 200
)

type Options struct {
	Token  string
	APIURL string
	AppURL string
	Store  *store.Store
	Hasher auth.Hasher
	Log    *slog.Logger
	Now    func() time.Time
}

type Bot struct {
	tb         *tele.Bot
	store      *store.Store
	hasher     auth.Hasher
	appURL     string
	urlButtons bool
	log        *slog.Logger
	now        func() time.Time
	dialogs    *dialogs
	ctx        context.Context
	collab     *notify.Notifier
}

func New(o Options) (*Bot, error) {
	return build(o, false)
}

func build(o Options, synchronous bool) (*Bot, error) {
	now := o.Now
	if now == nil {
		now = time.Now
	}
	b := &Bot{
		store:      o.Store,
		hasher:     o.Hasher,
		appURL:     strings.TrimRight(o.AppURL, "/"),
		urlButtons: telegramAcceptsURL(o.AppURL),
		log:        o.Log,
		now:        now,
		dialogs:    newDialogs(dialogTTL, now),
		ctx:        context.Background(),
	}
	tb, err := tele.NewBot(tele.Settings{
		Token:       o.Token,
		URL:         o.APIURL,
		Synchronous: synchronous,
		Poller:      &backoffPoller{timeout: 25 * time.Second, log: o.Log, maxDelay: time.Minute},
		ParseMode:   tele.ModeHTML,
		Offline:     true,
		Client:      &http.Client{Timeout: 40 * time.Second},
		OnError: func(err error, _ tele.Context) {
			o.Log.Error("telegram handler failed", "err", err)
		},
	})
	if err != nil {
		return nil, fmt.Errorf("create telegram bot: %w", err)
	}
	b.tb = tb
	b.collab = notify.New(o.Store, b, o.Log)

	tb.Handle("/start", b.private(b.onStart))
	tb.Handle("/today", b.private(b.withUser(b.cmdToday)))
	tb.Handle("/add", b.private(b.withUser(b.cmdAdd)))
	tb.Handle("/cancel", b.private(b.withUser(b.cmdCancel)))
	tb.Handle(tele.OnText, b.private(b.withUser(b.onText)))
	tb.Handle(tele.OnMedia, b.private(b.withUser(b.onMedia)))
	tb.Handle(tele.OnCallback, b.private(b.onCallback))
	return b, nil
}

func (b *Bot) Collab() *notify.Notifier {
	return b.collab
}

func (b *Bot) Run(ctx context.Context) {
	b.ctx = ctx
	done := make(chan struct{})
	go func() {
		defer close(done)
		b.tb.Start()
	}()
	<-ctx.Done()
	b.tb.Stop()
	<-done
}

func telegramAcceptsURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return false
	}
	host := u.Hostname()
	if host == "localhost" || net.ParseIP(host) != nil {
		return false
	}
	return strings.Contains(host, ".")
}

func (b *Bot) handlerContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(b.ctx, handlerTimeout)
}

func (b *Bot) private(next tele.HandlerFunc) tele.HandlerFunc {
	return func(c tele.Context) error {
		if c.Chat() == nil || c.Chat().Type != tele.ChatPrivate {
			return nil
		}
		return next(c)
	}
}

type userHandler func(ctx context.Context, c tele.Context, u store.User) error

func (b *Bot) withUser(h userHandler) tele.HandlerFunc {
	return func(c tele.Context) error {
		ctx, cancel := b.handlerContext()
		defer cancel()
		u, err := b.store.UserByChatID(ctx, c.Chat().ID)
		if errors.Is(err, store.ErrNotFound) {
			return b.replyUnlinked(c)
		}
		if err != nil {
			return err
		}
		if u.IsBlocked {
			return c.Send("Аккаунт заблокирован")
		}
		return h(ctx, c, u)
	}
}

func (b *Bot) siteURL(path string) string {
	return b.appURL + path
}

func (b *Bot) withLink(text, label, path string, rows [][]tele.InlineButton) (string, *tele.ReplyMarkup) {
	link := b.siteURL(path)
	if b.urlButtons {
		rows = append(rows, row(urlBtn(label, link)))
	} else {
		text += "\n\n" + label + ": " + esc(link)
	}
	if len(rows) == 0 {
		return text, nil
	}
	return text, inline(rows...)
}

func options(markup *tele.ReplyMarkup) []any {
	opts := []any{tele.NoPreview}
	if markup != nil {
		opts = append(opts, markup)
	}
	return opts
}

func (b *Bot) send(c tele.Context, text string, markup *tele.ReplyMarkup) error {
	return c.Send(text, options(markup)...)
}

func (b *Bot) edit(c tele.Context, text string, markup *tele.ReplyMarkup) error {
	err := c.Edit(text, options(markup)...)
	if isNotModified(err) {
		return nil
	}
	return err
}

func isNotModified(err error) bool {
	return errors.Is(err, tele.ErrMessageNotModified) || errors.Is(err, tele.ErrSameMessageContent)
}

func (b *Bot) replyUnlinked(c tele.Context) error {
	text, markup := b.withLink(
		"Этот чат не подключён к аккаунту. Откройте личный кабинет на сайте и нажмите «Подключить Telegram».",
		"Открыть личный кабинет", "/profile", nil)
	return b.send(c, text, markup)
}

func (b *Bot) onStart(c tele.Context) error {
	ctx, cancel := b.handlerContext()
	defer cancel()
	payload := strings.TrimSpace(c.Message().Payload)
	if payload == "" {
		return b.withUser(func(_ context.Context, c tele.Context, u store.User) error {
			return c.Send(fmt.Sprintf("Привет, %s! Выберите действие в меню внизу.", esc(u.Name)), mainMenu())
		})(c)
	}

	var username *string
	if c.Sender() != nil && c.Sender().Username != "" {
		name := c.Sender().Username
		username = &name
	}
	u, err := b.store.LinkTelegramWithCode(ctx, b.hasher.Hash(payload), c.Chat().ID, username, b.now())
	switch {
	case errors.Is(err, store.ErrNotFound):
		text, markup := b.withLink(
			"Ссылка устарела. Откройте личный кабинет и нажмите «Подключить Telegram» ещё раз.",
			"Открыть личный кабинет", "/profile", nil)
		return b.send(c, text, markup)
	case errors.Is(err, store.ErrChatLinkedElsewhere):
		return c.Send("Этот Telegram уже подключён к другому аккаунту.")
	case err != nil:
		return err
	}
	if u.IsBlocked {
		return c.Send("Аккаунт заблокирован")
	}
	b.dialogs.clear(c.Chat().ID)
	return c.Send(fmt.Sprintf("Аккаунт подключён, %s! 👋\n\nСюда будут приходить напоминания и утренний дайджест. Пользуйтесь кнопками внизу.", esc(u.Name)), mainMenu())
}

func (b *Bot) cmdToday(ctx context.Context, c tele.Context, u store.User) error {
	b.dialogs.clear(c.Chat().ID)
	return b.sendToday(ctx, c, u)
}

func (b *Bot) cmdAdd(_ context.Context, c tele.Context, _ store.User) error {
	return b.startAdd(c)
}

func (b *Bot) cmdCancel(_ context.Context, c tele.Context, _ store.User) error {
	b.dialogs.clear(c.Chat().ID)
	return c.Send("Отменено.", mainMenu())
}

func (b *Bot) onMedia(_ context.Context, c tele.Context, _ store.User) error {
	return c.Send("Я понимаю только текст и кнопки. Отправьте название задачи текстом.", mainMenu())
}

func (b *Bot) onText(ctx context.Context, c tele.Context, u store.User) error {
	chatID := c.Chat().ID
	text := strings.TrimSpace(c.Text())
	switch text {
	case BtnToday:
		b.dialogs.clear(chatID)
		return b.sendToday(ctx, c, u)
	case BtnAdd:
		return b.startAdd(c)
	case BtnProjects:
		b.dialogs.clear(chatID)
		return b.sendProjects(ctx, c, u)
	case BtnSettings:
		b.dialogs.clear(chatID)
		text, markup := b.settingsView(u)
		return b.send(c, text, markup)
	}
	if strings.HasPrefix(text, "/") {
		return c.Send("Пользуйтесь кнопками меню внизу 👇", mainMenu())
	}

	title := strings.Join(strings.Fields(text), " ")
	if title == "" {
		return nil
	}
	if utf8.RuneCountInString(title) > maxTitleRunes {
		return c.Send(fmt.Sprintf("Слишком длинное название — максимум %d символов. Попробуйте короче.", maxTitleRunes))
	}

	d, ok := b.dialogs.get(chatID)
	if ok && d.step == stepTitle {
		d.title = title
		d.step = stepProject
		b.dialogs.set(chatID, d)
		text, markup, err := b.projectChoice(ctx, chatID, u, d)
		if err != nil {
			return err
		}
		return b.send(c, text, markup)
	}

	b.dialogs.set(chatID, dialog{step: stepConfirm, title: title})
	return b.send(c, fmt.Sprintf("Создать задачу «%s»?", esc(title)), inline(row(
		btn("✅ Создать", cb(ActNewConfirm, 0)),
		btn("Отмена", cb(ActCancel, 0)),
	)))
}

func (b *Bot) startAdd(c tele.Context) error {
	b.dialogs.set(c.Chat().ID, dialog{step: stepTitle})
	return b.send(c, "Как назвать задачу? Напишите название сообщением.", inline(row(btn("Отмена", cb(ActCancel, 0)))))
}

func (b *Bot) userToday(u store.User) (*time.Location, string) {
	loc := timeutil.Location(u.Timezone)
	return loc, timeutil.Today(loc, b.now())
}

func (b *Bot) todayView(ctx context.Context, u store.User) (string, *tele.ReplyMarkup, error) {
	_, today := b.userToday(u)
	overdue, todays, err := b.store.TodayTasks(ctx, u.ID, today)
	if err != nil {
		return "", nil, err
	}
	open := make([]store.Task, 0, len(todays))
	for _, t := range todays {
		if t.Status != store.StatusDone {
			open = append(open, t)
		}
	}
	text, markup := todayView{
		header:  "<b>📅 Сегодня, " + longDate(today) + "</b>",
		today:   today,
		overdue: overdue,
		tasks:   open,
	}.render()
	return text, markup, nil
}

func (b *Bot) sendToday(ctx context.Context, c tele.Context, u store.User) error {
	text, markup, err := b.todayView(ctx, u)
	if err != nil {
		return err
	}
	return b.send(c, text, markup)
}

func (b *Bot) editToday(ctx context.Context, c tele.Context, u store.User) error {
	text, markup, err := b.todayView(ctx, u)
	if err != nil {
		return err
	}
	return b.edit(c, text, markup)
}

func (b *Bot) projectsView(ctx context.Context, u store.User) (string, *tele.ReplyMarkup, error) {
	projects, err := b.store.ListActiveProjects(ctx, u.ID)
	if err != nil {
		return "", nil, err
	}
	if len(projects) == 0 {
		return "Проектов пока нет — создайте их на сайте.", nil, nil
	}
	rows := make([][]tele.InlineButton, 0, len(projects))
	for _, p := range projects {
		label := shorten(p.Name, 45)
		if p.IsShared {
			label = "👥 " + label
		}
		if p.OpenTasks > 0 {
			label += " (" + strconv.Itoa(p.OpenTasks) + ")"
		}
		rows = append(rows, row(btn(label, cb(ActProjectTasks, p.ID))))
	}
	return "📁 <b>Проекты</b>\nВыберите проект:", inline(rows...), nil
}

func (b *Bot) sendProjects(ctx context.Context, c tele.Context, u store.User) error {
	text, markup, err := b.projectsView(ctx, u)
	if err != nil {
		return err
	}
	return b.send(c, text, markup)
}

func (b *Bot) projectChoice(ctx context.Context, chatID int64, u store.User, d dialog) (string, *tele.ReplyMarkup, error) {
	projects, err := b.store.ListActiveProjects(ctx, u.ID)
	if err != nil {
		return "", nil, err
	}
	last := b.dialogs.lastProjectFor(chatID)
	rank := func(p store.Project) int {
		switch {
		case p.ID == last:
			return 0
		case p.IsInbox:
			return 1
		default:
			return 2
		}
	}
	slices.SortStableFunc(projects, func(a, c store.Project) int { return rank(a) - rank(c) })
	if len(projects) > 30 {
		projects = projects[:30]
	}
	rows := make([][]tele.InlineButton, 0, len(projects)+1)
	for _, p := range projects {
		label := shorten(p.Name, 50)
		if p.IsShared {
			label = "👥 " + label
		}
		rows = append(rows, row(btn(label, cb(ActNewProject, p.ID))))
	}
	rows = append(rows, row(btn("Отмена", cb(ActCancel, 0))))
	return "Задача: <b>" + esc(d.title) + "</b>\n\nВ какой проект?", inline(rows...), nil
}

func (b *Bot) draftSummary(ctx context.Context, u store.User, d dialog) string {
	text := "Задача: <b>" + esc(d.title) + "</b>"
	if p, err := b.store.GetProject(ctx, u.ID, d.projectID); err == nil {
		text += "\n📁 " + esc(p.Name)
		if p.IsShared && d.step != stepAssignee {
			text += "\n👤 " + esc(assigneeLabel(d))
		}
	}
	if d.step == stepRemind {
		_, today := b.userToday(u)
		if d.due != nil {
			text += "\n📅 " + humanDate(*d.due, today)
		} else {
			text += "\n📅 Без срока"
		}
	}
	return text
}

func dueChoice(today string) *tele.ReplyMarkup {
	return inline(
		row(btn("Без срока", cb(ActNewDue, 0, MoveNone)), btn("Сегодня", cb(ActNewDue, 0, MoveToday))),
		row(btn("Завтра", cb(ActNewDue, 0, MoveTomorrow)), btn("Через неделю", cb(ActNewDue, 0, MoveWeek))),
		row(btn("📅 Выбрать дату", cb(ActNewCalendar, 0, monthOf(today).Format("2006-01")))),
		row(btn("Отмена", cb(ActCancel, 0))),
	)
}

func remindChoice() *tele.ReplyMarkup {
	times := make([]tele.InlineButton, 0, len(quickTimes))
	for _, t := range quickTimes {
		times = append(times, btn(clockLabel(t), cb(ActNewRemind, 0, t)))
	}
	return inline(
		row(btn("Без напоминания", cb(ActNewRemind, 0, MoveNone))),
		times,
		row(btn("Другое время", cb(ActNewHours, 0))),
		row(btn("Отмена", cb(ActCancel, 0))),
	)
}

func dueArg(due *string) string {
	if due == nil {
		return MoveNone
	}
	return *due
}

func (b *Bot) onCallback(c tele.Context) error {
	ctx, cancel := b.handlerContext()
	defer cancel()

	toast := ""
	defer func() {
		if err := c.Respond(&tele.CallbackResponse{Text: toast}); err != nil {
			b.log.Warn("answer callback", "err", err)
		}
	}()

	data, err := ParseCallback(c.Callback().Data)
	if err != nil {
		toast = "Кнопка устарела"
		return nil
	}
	if data.Action == ActNoop {
		return nil
	}

	u, err := b.store.UserByChatID(ctx, c.Chat().ID)
	if errors.Is(err, store.ErrNotFound) {
		return b.replyUnlinked(c)
	}
	if err != nil {
		toast = "Что-то пошло не так, попробуйте ещё раз"
		return err
	}
	if u.IsBlocked {
		toast = "Аккаунт заблокирован"
		return nil
	}

	toast, err = b.dispatch(ctx, c, u, data)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, store.ErrNotFound):
		toast = "Не найдено — возможно, задачу удалили"
		return nil
	case errors.Is(err, errStaleDialog):
		toast = "Сценарий устарел — начните заново"
		return nil
	default:
		toast = "Что-то пошло не так, попробуйте ещё раз"
		return err
	}
}

var errStaleDialog = errors.New("dialog is stale")

func (b *Bot) dispatch(ctx context.Context, c tele.Context, u store.User, data Callback) (string, error) {
	switch data.Action {
	case ActTodayDone, ActTodayMoveMenu, ActTodayMove, ActTodayCalendar, ActTodayRefresh:
		return b.handleToday(ctx, c, u, data)
	case ActProjects, ActProjectTasks:
		return b.handleProjects(ctx, c, u, data)
	case ActCardView, ActCardDone, ActCardMoveMenu, ActCardMove, ActCardCalendar,
		ActCardRemindMenu, ActCardRemindHours, ActCardRemindMins, ActCardRemindSet:
		return b.handleCard(ctx, c, u, data)
	case ActNewConfirm, ActNewProject, ActNewDueMenu, ActNewDue, ActNewCalendar,
		ActNewRemind, ActNewHours, ActNewMinutes, ActCancel:
		return b.handleNewTask(ctx, c, u, data)
	case ActReminderDone, ActReminderHour, ActReminderTomorrow:
		return b.handleReminder(ctx, c, u, data)
	case ActDigestToggle, ActDigestTime:
		return b.handleSettings(ctx, c, u, data)
	case ActAssignedStart:
		return b.handleAssigned(ctx, c, u, data)
	case ActNewAssignee:
		return b.handleNewTask(ctx, c, u, data)
	}
	return "", nil
}

func (b *Bot) updateTask(ctx context.Context, u store.User, taskID int64, update store.TaskUpdate) (store.Task, error) {
	change, err := b.store.UpdateTaskChange(ctx, u.ID, taskID, update, b.now())
	if err != nil {
		return store.Task{}, err
	}
	b.collab.TaskChanged(ctx, u, change)
	return change.After, nil
}

func (b *Bot) setDue(ctx context.Context, u store.User, taskID int64, due *string) (store.Task, error) {
	return b.updateTask(ctx, u, taskID, store.TaskUpdate{DueDate: store.Optional[string]{Set: true, Value: due}})
}

func (b *Bot) markDone(ctx context.Context, u store.User, taskID int64) (store.Task, error) {
	done := store.StatusDone
	return b.updateTask(ctx, u, taskID, store.TaskUpdate{Status: &done})
}

func (b *Bot) handleAssigned(ctx context.Context, c tele.Context, u store.User, data Callback) (string, error) {
	task, err := b.store.GetTask(ctx, u.ID, data.ID)
	if err != nil {
		return "", err
	}
	title := esc(task.Title)
	link := fmt.Sprintf("/tasks/%d", task.ID)
	if task.Status == store.StatusDone {
		text, markup := b.withLink("✅ <b>"+title+"</b> — уже выполнена", "Открыть", link, nil)
		return "Задача уже выполнена", b.edit(c, text, markup)
	}
	if task.Status != store.StatusInProgress {
		status := store.StatusInProgress
		if _, err := b.updateTask(ctx, u, task.ID, store.TaskUpdate{Status: &status}); err != nil {
			return "", err
		}
	}
	text, markup := b.withLink("▶ <b>"+title+"</b> — в работе\n📁 "+esc(task.ProjectName), "Открыть", link, nil)
	return "▶ В работе", b.edit(c, text, markup)
}

func assigneeLabel(d dialog) string {
	if d.assigneeID == nil {
		return "Без исполнителя"
	}
	return d.assigneeName
}

func (b *Bot) assigneeChoice(ctx context.Context, u store.User, d dialog) (string, *tele.ReplyMarkup, error) {
	members, err := b.store.ListMembers(ctx, u.ID, d.projectID)
	if err != nil {
		return "", nil, err
	}
	rows := [][]tele.InlineButton{row(btn("Я", cb(ActNewAssignee, u.ID)), btn("Без исполнителя", cb(ActNewAssignee, 0)))}
	others := make([]tele.InlineButton, 0, len(members))
	for _, m := range members {
		if m.UserID != u.ID {
			others = append(others, btn(shorten(memberName(m), 30), cb(ActNewAssignee, m.UserID)))
		}
	}
	rows = append(rows, chunk(others, 2)...)
	rows = append(rows, row(btn("Отмена", cb(ActCancel, 0))))
	return b.draftSummary(ctx, u, d) + "\n\nКто исполнитель?", inline(rows...), nil
}

func memberName(m store.Member) string {
	if m.Name != "" {
		return m.Name
	}
	return "Участник"
}

func calendarMonth(arg, today string) time.Time {
	if arg == "" {
		return monthOf(today)
	}
	return parseMonth(arg)
}

func (b *Bot) handleToday(ctx context.Context, c tele.Context, u store.User, data Callback) (string, error) {
	_, today := b.userToday(u)
	switch data.Action {
	case ActTodayRefresh:
		return "Обновлено", b.editToday(ctx, c, u)
	case ActTodayDone:
		if _, err := b.markDone(ctx, u, data.ID); err != nil {
			return "", err
		}
		return "✅ Готово", b.editToday(ctx, c, u)
	case ActTodayMove:
		due := resolveMove(data.Arg, today)
		if _, err := b.setDue(ctx, u, data.ID, due); err != nil {
			return "", err
		}
		return "📅 Перенесено на " + humanDate(*due, today), b.editToday(ctx, c, u)
	}

	task, err := b.store.GetTask(ctx, u.ID, data.ID)
	if err != nil {
		return "", err
	}
	if data.Action == ActTodayMoveMenu {
		return "", b.edit(c, "Перенести «"+esc(task.Title)+"»?", inline(
			row(btn("Завтра", cb(ActTodayMove, task.ID, MoveTomorrow)), btn("Через неделю", cb(ActTodayMove, task.ID, MoveWeek))),
			row(btn("📅 Выбрать дату", cb(ActTodayCalendar, task.ID, monthOf(today).Format("2006-01")))),
			row(btn("◀ Назад", cb(ActTodayRefresh, 0))),
		))
	}
	rows := calendar(calendarMonth(data.Arg, today), today,
		func(date string) string { return cb(ActTodayMove, task.ID, date) },
		func(month string) string { return cb(ActTodayCalendar, task.ID, month) },
		btn("◀ Назад", cb(ActTodayMoveMenu, task.ID)))
	return "", b.edit(c, "Новая дата для «"+esc(task.Title)+"»:", inline(rows...))
}

func (b *Bot) handleProjects(ctx context.Context, c tele.Context, u store.User, data Callback) (string, error) {
	if data.Action == ActProjects {
		text, markup, err := b.projectsView(ctx, u)
		if err != nil {
			return "", err
		}
		return "", b.edit(c, text, markup)
	}
	project, err := b.store.GetProject(ctx, u.ID, data.ID)
	if err != nil {
		return "", err
	}
	tasks, err := b.store.ListOpenProjectTasks(ctx, u.ID, project.ID, 20)
	if err != nil {
		return "", err
	}
	_, today := b.userToday(u)
	text := "📁 <b>" + esc(project.Name) + "</b>\n"
	if len(tasks) == 0 {
		text += "Открытых задач нет"
	} else {
		text += fmt.Sprintf("Открытые задачи: %d", project.OpenTasks)
		if project.OpenTasks > len(tasks) {
			text += fmt.Sprintf(" (показаны первые %d)", len(tasks))
		}
	}
	rows := make([][]tele.InlineButton, 0, len(tasks)+1)
	for _, t := range tasks {
		label := shorten(t.Title, 40)
		if t.Status == store.StatusInProgress {
			label = "▶ " + label
		}
		if t.DueDate != nil {
			label += " · " + humanDate(*t.DueDate, today)
		}
		rows = append(rows, row(btn(label, cb(ActCardView, t.ID))))
	}
	rows = append(rows, row(btn("◀ К проектам", cb(ActProjects, 0))))
	return "", b.edit(c, text, inline(rows...))
}

func (b *Bot) renderCard(ctx context.Context, c tele.Context, u store.User, task store.Task) error {
	reminders, err := b.store.PendingTaskReminders(ctx, u.ID, task.ID)
	if err != nil {
		return err
	}
	loc, today := b.userToday(u)
	var rows [][]tele.InlineButton
	if task.Status != store.StatusDone {
		rows = append(rows, row(btn("✅ Готово", cb(ActCardDone, task.ID))))
	}
	rows = append(rows, row(btn("📅 Перенести", cb(ActCardMoveMenu, task.ID)), btn("⏰ Напомнить", cb(ActCardRemindMenu, task.ID))))
	text, markup := b.withLink(taskCardText(task, reminders, loc, today), "🌐 Открыть на сайте", fmt.Sprintf("/tasks/%d", task.ID), rows)
	markup.InlineKeyboard = append(markup.InlineKeyboard, row(btn("◀ Назад", cb(ActProjectTasks, task.ProjectID))))
	return b.edit(c, text, markup)
}

func (b *Bot) handleCard(ctx context.Context, c tele.Context, u store.User, data Callback) (string, error) {
	loc, today := b.userToday(u)
	task, err := b.store.GetTask(ctx, u.ID, data.ID)
	if err != nil {
		return "", err
	}
	title := esc(task.Title)

	switch data.Action {
	case ActCardView:
		return "", b.renderCard(ctx, c, u, task)
	case ActCardDone:
		task, err = b.markDone(ctx, u, task.ID)
		if err != nil {
			return "", err
		}
		return "✅ Готово", b.renderCard(ctx, c, u, task)
	case ActCardMoveMenu:
		return "", b.edit(c, "Перенести «"+title+"»?", inline(
			row(btn("Завтра", cb(ActCardMove, task.ID, MoveTomorrow)), btn("Через неделю", cb(ActCardMove, task.ID, MoveWeek))),
			row(btn("📅 Выбрать дату", cb(ActCardCalendar, task.ID, monthOf(today).Format("2006-01")))),
			row(btn("◀ Назад", cb(ActCardView, task.ID))),
		))
	case ActCardMove:
		due := resolveMove(data.Arg, today)
		task, err = b.setDue(ctx, u, task.ID, due)
		if err != nil {
			return "", err
		}
		return "📅 Перенесено на " + humanDate(*due, today), b.renderCard(ctx, c, u, task)
	case ActCardCalendar:
		rows := calendar(calendarMonth(data.Arg, today), today,
			func(date string) string { return cb(ActCardMove, task.ID, date) },
			func(month string) string { return cb(ActCardCalendar, task.ID, month) },
			btn("◀ Назад", cb(ActCardMoveMenu, task.ID)))
		return "", b.edit(c, "Новая дата для «"+title+"»:", inline(rows...))
	case ActCardRemindMenu:
		times := make([]tele.InlineButton, 0, len(quickTimes))
		for _, t := range quickTimes {
			times = append(times, btn(clockLabel(t), cb(ActCardRemindSet, task.ID, t)))
		}
		return "", b.edit(c, "Когда напомнить о «"+title+"»?", inline(
			times,
			row(btn("Другое время", cb(ActCardRemindHours, task.ID))),
			row(btn("◀ Назад", cb(ActCardView, task.ID))),
		))
	case ActCardRemindHours:
		rows := hoursGrid(func(hour string) string { return cb(ActCardRemindMins, task.ID, hour) }, btn("◀ Назад", cb(ActCardRemindMenu, task.ID)))
		return "", b.edit(c, "Во сколько напомнить о «"+title+"»? Выберите час:", inline(rows...))
	case ActCardRemindMins:
		rows := minutesGrid(data.Arg, func(clock string) string { return cb(ActCardRemindSet, task.ID, clock) }, btn("◀ Назад", cb(ActCardRemindHours, task.ID)))
		return "", b.edit(c, "Выберите минуты:", inline(rows...))
	case ActCardRemindSet:
		hour, minute := clockArg(data.Arg)
		at := timeutil.ReminderTime(loc, b.now(), task.DueDate, hour, minute)
		if _, err := b.store.CreateReminder(ctx, u.ID, task.ID, at, b.now()); err != nil {
			return "", err
		}
		local := at.In(loc)
		return "⏰ Напомню " + humanDate(local.Format(timeutil.DateLayout), today) + " в " + local.Format("15:04"), b.renderCard(ctx, c, u, task)
	}
	return "", nil
}

func (b *Bot) handleNewTask(ctx context.Context, c tele.Context, u store.User, data Callback) (string, error) {
	chatID := c.Chat().ID
	if data.Action == ActCancel {
		b.dialogs.clear(chatID)
		return "", b.edit(c, "Отменено.", nil)
	}

	d, ok := b.dialogs.get(chatID)
	if !ok {
		return "", errStaleDialog
	}
	loc, today := b.userToday(u)

	switch data.Action {
	case ActNewConfirm:
		if d.step != stepConfirm {
			return "", errStaleDialog
		}
		d.step = stepProject
		b.dialogs.set(chatID, d)
		text, markup, err := b.projectChoice(ctx, chatID, u, d)
		if err != nil {
			return "", err
		}
		return "", b.edit(c, text, markup)

	case ActNewProject:
		if d.step != stepProject {
			return "", errStaleDialog
		}
		project, err := b.store.GetProject(ctx, u.ID, data.ID)
		if err != nil {
			return "", err
		}
		d.projectID = data.ID
		d.assigneeID = nil
		d.assigneeName = ""
		if project.IsShared {
			d.step = stepAssignee
			b.dialogs.set(chatID, d)
			text, markup, err := b.assigneeChoice(ctx, u, d)
			if err != nil {
				return "", err
			}
			return "", b.edit(c, text, markup)
		}
		d.step = stepDue
		b.dialogs.set(chatID, d)
		return "", b.edit(c, b.draftSummary(ctx, u, d)+"\n\nКакой срок?", dueChoice(today))

	case ActNewAssignee:
		if d.step != stepAssignee {
			return "", errStaleDialog
		}
		if data.ID != 0 {
			members, err := b.store.ListMembers(ctx, u.ID, d.projectID)
			if err != nil {
				return "", err
			}
			found := false
			for _, m := range members {
				if m.UserID == data.ID {
					id := m.UserID
					d.assigneeID = &id
					d.assigneeName = memberName(m)
					if id == u.ID {
						d.assigneeName = "Я"
					}
					found = true
				}
			}
			if !found {
				return "", store.ErrNotFound
			}
		}
		d.step = stepDue
		b.dialogs.set(chatID, d)
		return "", b.edit(c, b.draftSummary(ctx, u, d)+"\n\nКакой срок?", dueChoice(today))

	case ActNewDueMenu:
		if d.step != stepDue {
			return "", errStaleDialog
		}
		b.dialogs.set(chatID, d)
		return "", b.edit(c, b.draftSummary(ctx, u, d)+"\n\nКакой срок?", dueChoice(today))

	case ActNewCalendar:
		if d.step != stepDue {
			return "", errStaleDialog
		}
		rows := calendar(calendarMonth(data.Arg, today), today,
			func(date string) string { return cb(ActNewDue, 0, date) },
			func(month string) string { return cb(ActNewCalendar, 0, month) },
			btn("◀ Назад", cb(ActNewDueMenu, 0)))
		return "", b.edit(c, b.draftSummary(ctx, u, d)+"\n\nВыберите дату:", inline(rows...))

	case ActNewDue:
		if d.step != stepDue && d.step != stepRemind {
			return "", errStaleDialog
		}
		d.due = resolveMove(data.Arg, today)
		d.step = stepRemind
		b.dialogs.set(chatID, d)
		return "", b.edit(c, b.draftSummary(ctx, u, d)+"\n\nНапомнить?", remindChoice())

	case ActNewHours:
		if d.step != stepRemind {
			return "", errStaleDialog
		}
		rows := hoursGrid(func(hour string) string { return cb(ActNewMinutes, 0, hour) }, btn("◀ Назад", cb(ActNewDue, 0, dueArg(d.due))))
		return "", b.edit(c, b.draftSummary(ctx, u, d)+"\n\nВо сколько напомнить? Выберите час:", inline(rows...))

	case ActNewMinutes:
		if d.step != stepRemind {
			return "", errStaleDialog
		}
		rows := minutesGrid(data.Arg, func(clock string) string { return cb(ActNewRemind, 0, clock) }, btn("◀ Назад", cb(ActNewHours, 0)))
		return "", b.edit(c, b.draftSummary(ctx, u, d)+"\n\nВыберите минуты:", inline(rows...))

	case ActNewRemind:
		if d.step != stepRemind {
			return "", errStaleDialog
		}
		return b.finishNewTask(ctx, c, u, d, data.Arg, loc, today)
	}
	return "", nil
}

func (b *Bot) finishNewTask(ctx context.Context, c tele.Context, u store.User, d dialog, remindArg string, loc *time.Location, today string) (string, error) {
	chatID := c.Chat().ID
	now := b.now()
	task, err := b.store.CreateTask(ctx, u.ID, d.projectID, store.TaskInput{Title: d.title, DueDate: d.due, AssigneeID: d.assigneeID}, now)
	var limit *store.LimitError
	if errors.As(err, &limit) {
		b.dialogs.clear(chatID)
		text, markup := b.withLink(esc(plans.Message(limit.Limit, limit.Plan, limit.Max, false)), "Открыть кабинет", "/profile", nil)
		return "Достигнут лимит уровня", b.edit(c, text, markup)
	}
	if err != nil {
		return "", err
	}
	b.collab.TaskCreated(ctx, u, task)
	b.dialogs.clear(chatID)
	b.dialogs.rememberProject(chatID, d.projectID)

	text := "✅ Задача создана: <b>" + esc(task.Title) + "</b>\n📁 " + esc(task.ProjectName)
	if task.ProjectShared {
		text += "\n👤 " + esc(assigneeLabel(d))
	}
	if task.DueDate != nil {
		text += "\n📅 " + humanDate(*task.DueDate, today)
	} else {
		text += "\n📅 Без срока"
	}
	if remindArg != MoveNone {
		hour, minute := clockArg(remindArg)
		at := timeutil.ReminderTime(loc, now, task.DueDate, hour, minute)
		if _, err := b.store.CreateReminder(ctx, u.ID, task.ID, at, now); err != nil {
			return "", err
		}
		local := at.In(loc)
		text += "\n⏰ " + humanDate(local.Format(timeutil.DateLayout), today) + " в " + local.Format("15:04")
	} else {
		text += "\n⏰ Без напоминания"
	}
	text, markup := b.withLink(text, "🌐 Открыть на сайте", fmt.Sprintf("/tasks/%d", task.ID), nil)
	return "Задача создана", b.edit(c, text, markup)
}

func (b *Bot) handleReminder(ctx context.Context, c tele.Context, u store.User, data Callback) (string, error) {
	loc, today := b.userToday(u)
	task, err := b.store.GetTask(ctx, u.ID, data.ID)
	if err != nil {
		return "", err
	}
	title := esc(task.Title)
	now := b.now()

	switch data.Action {
	case ActReminderDone:
		if _, err := b.markDone(ctx, u, task.ID); err != nil {
			return "", err
		}
		return "✅ Готово", b.edit(c, "✅ <b>"+title+"</b> — готово", nil)

	case ActReminderHour:
		at := now.Add(time.Hour).Truncate(time.Minute)
		if _, err := b.store.CreateReminder(ctx, u.ID, task.ID, at, now); err != nil {
			return "", err
		}
		return "⏰ Напомню через час", b.edit(c, "⏰ <b>"+title+"</b>\nНапомню ещё раз в "+at.In(loc).Format("15:04"), nil)

	case ActReminderTomorrow:
		tomorrow := timeutil.AddDays(today, 1)
		if _, err := b.setDue(ctx, u, task.ID, &tomorrow); err != nil {
			return "", err
		}
		hour, minute := clockArg(data.Arg)
		at, err := timeutil.At(loc, tomorrow, hour, minute)
		if err != nil {
			return "", err
		}
		if !at.After(now) {
			at = now.Add(24 * time.Hour)
		}
		if _, err := b.store.CreateReminder(ctx, u.ID, task.ID, at.UTC(), now); err != nil {
			return "", err
		}
		return "📅 Перенесено на завтра", b.edit(c, "📅 <b>"+title+"</b> — перенесено на завтра, напомню в "+at.In(loc).Format("15:04"), nil)
	}
	return "", nil
}

func (b *Bot) settingsView(u store.User) (string, *tele.ReplyMarkup) {
	text := "⚙️ <b>Настройки</b>\n\nУтренний дайджест: "
	toggle := "🔔 Дайджест: выключен — включить"
	if u.DigestEnabled {
		text += "включён, в " + u.DigestTime
		toggle = "🔕 Дайджест: включён — выключить"
	} else {
		text += "выключен"
	}
	text += "\nЧасовой пояс: " + esc(u.Timezone)

	rows := [][]tele.InlineButton{row(btn(toggle, cb(ActDigestToggle, 0)))}
	if u.DigestEnabled {
		times := make([]tele.InlineButton, 0, len(digestTimes))
		for _, t := range digestTimes {
			label := clockLabel(t)
			if label == u.DigestTime {
				label = "✓ " + label
			}
			times = append(times, btn(label, cb(ActDigestTime, 0, t)))
		}
		rows = append(rows, chunk(times, 3)...)
	}
	return b.withLink(text, "🌐 Открыть личный кабинет", "/profile", rows)
}

func (b *Bot) handleSettings(ctx context.Context, c tele.Context, u store.User, data Callback) (string, error) {
	var update store.ProfileUpdate
	toast := ""
	switch data.Action {
	case ActDigestToggle:
		enabled := !u.DigestEnabled
		update.DigestEnabled = &enabled
		toast = "Дайджест выключен"
		if enabled {
			toast = "Дайджест включён"
		}
	case ActDigestTime:
		clock := clockLabel(data.Arg)
		update.DigestTime = &clock
		toast = "Дайджест будет приходить в " + clock
	}
	updated, err := b.store.UpdateProfile(ctx, u.ID, update)
	if err != nil {
		return "", err
	}
	text, markup := b.settingsView(updated)
	return toast, b.edit(c, text, markup)
}
