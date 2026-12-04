package bot

import (
	"fmt"
	"html"
	"strings"
	"time"
	"unicode/utf8"

	tele "gopkg.in/telebot.v3"

	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
	"github.com/remembermewho/personal-task-tracker/backend/internal/timeutil"
)

const (
	BtnToday    = "📅 Сегодня"
	BtnAdd      = "➕ Добавить задачу"
	BtnProjects = "📁 Проекты"
	BtnSettings = "⚙️ Настройки"
)

var (
	monthsShort    = []string{"янв", "фев", "мар", "апр", "мая", "июн", "июл", "авг", "сен", "окт", "ноя", "дек"}
	monthsGenitive = []string{"января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"}
	monthsNominal  = []string{"Январь", "Февраль", "Март", "Апрель", "Май", "Июнь", "Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь"}
	weekdays       = []string{"Пн", "Вт", "Ср", "Чт", "Пт", "Сб", "Вс"}
	quickTimes     = []string{"0900", "1300", "1900"}
	digestTimes    = []string{"0600", "0700", "0800", "0900", "1000", "1100"}
	statusNames    = map[string]string{store.StatusTodo: "Сделать", store.StatusInProgress: "В работе", store.StatusDone: "Готово"}
)

func mainMenu() *tele.ReplyMarkup {
	return &tele.ReplyMarkup{
		ResizeKeyboard: true,
		ReplyKeyboard: [][]tele.ReplyButton{
			{{Text: BtnToday}, {Text: BtnAdd}},
			{{Text: BtnProjects}, {Text: BtnSettings}},
		},
	}
}

func esc(s string) string {
	return html.EscapeString(s)
}

func shorten(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:max-1])) + "…"
}

func plural(n int, one, few, many string) string {
	mod10, mod100 := n%10, n%100
	switch {
	case mod10 == 1 && mod100 != 11:
		return one
	case mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14):
		return few
	default:
		return many
	}
}

func humanDate(date, today string) string {
	switch date {
	case today:
		return "сегодня"
	case timeutil.AddDays(today, 1):
		return "завтра"
	case timeutil.AddDays(today, -1):
		return "вчера"
	}
	d, err := timeutil.ParseDate(date)
	if err != nil {
		return date
	}
	label := fmt.Sprintf("%d %s", d.Day(), monthsShort[d.Month()-1])
	if date[:4] != today[:4] {
		label += fmt.Sprintf(" %d", d.Year())
	}
	return label
}

func longDate(date string) string {
	d, err := timeutil.ParseDate(date)
	if err != nil {
		return date
	}
	return fmt.Sprintf("%d %s", d.Day(), monthsGenitive[d.Month()-1])
}

func clockLabel(arg string) string {
	return arg[:2] + ":" + arg[2:]
}

func inline(rows ...[]tele.InlineButton) *tele.ReplyMarkup {
	return &tele.ReplyMarkup{InlineKeyboard: rows}
}

func btn(text, data string) tele.InlineButton {
	return tele.InlineButton{Text: text, Data: data}
}

func urlBtn(text, url string) tele.InlineButton {
	return tele.InlineButton{Text: text, URL: url}
}

func row(buttons ...tele.InlineButton) []tele.InlineButton {
	return buttons
}

func chunk(buttons []tele.InlineButton, size int) [][]tele.InlineButton {
	var rows [][]tele.InlineButton
	for len(buttons) > size {
		rows = append(rows, buttons[:size])
		buttons = buttons[size:]
	}
	if len(buttons) > 0 {
		rows = append(rows, buttons)
	}
	return rows
}

func calendar(month time.Time, today string, pick func(date string) string, nav func(month string) string, back tele.InlineButton) [][]tele.InlineButton {
	first := time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, time.UTC)
	todayDate, _ := timeutil.ParseDate(today)
	currentMonth := time.Date(todayDate.Year(), todayDate.Month(), 1, 0, 0, 0, 0, time.UTC)
	lastMonth := currentMonth.AddDate(1, 0, 0)

	noop := cb(ActNoop, 0)
	header := []tele.InlineButton{btn(" ", noop)}
	if first.After(currentMonth) {
		header[0] = btn("◀", nav(first.AddDate(0, -1, 0).Format("2006-01")))
	}
	header = append(header, btn(fmt.Sprintf("%s %d", monthsNominal[first.Month()-1], first.Year()), noop))
	if first.Before(lastMonth) {
		header = append(header, btn("▶", nav(first.AddDate(0, 1, 0).Format("2006-01"))))
	} else {
		header = append(header, btn(" ", noop))
	}

	rows := [][]tele.InlineButton{header}
	dayNames := make([]tele.InlineButton, 0, 7)
	for _, w := range weekdays {
		dayNames = append(dayNames, btn(w, noop))
	}
	rows = append(rows, dayNames)

	offset := (int(first.Weekday()) + 6) % 7
	cells := make([]tele.InlineButton, 0, 42)
	for range offset {
		cells = append(cells, btn(" ", noop))
	}
	for d := first; d.Month() == first.Month(); d = d.AddDate(0, 0, 1) {
		date := d.Format(timeutil.DateLayout)
		if date < today {
			cells = append(cells, btn("·", noop))
			continue
		}
		label := fmt.Sprintf("%d", d.Day())
		if date == today {
			label = "•" + label
		}
		cells = append(cells, btn(label, pick(date)))
	}
	for len(cells)%7 != 0 {
		cells = append(cells, btn(" ", noop))
	}
	rows = append(rows, chunk(cells, 7)...)
	rows = append(rows, row(back))
	return rows
}

func monthOf(date string) time.Time {
	d, err := timeutil.ParseDate(date)
	if err != nil {
		return time.Now().UTC()
	}
	return d
}

func parseMonth(arg string) time.Time {
	m, err := time.Parse("2006-01", arg)
	if err != nil {
		return time.Now().UTC()
	}
	return m
}

func hoursGrid(pick func(hour string) string, back tele.InlineButton) [][]tele.InlineButton {
	buttons := make([]tele.InlineButton, 0, 18)
	for h := 6; h <= 23; h++ {
		hour := fmt.Sprintf("%02d", h)
		buttons = append(buttons, btn(hour+":__", pick(hour)))
	}
	rows := chunk(buttons, 6)
	return append(rows, row(back))
}

func minutesGrid(hour string, pick func(clock string) string, back tele.InlineButton) [][]tele.InlineButton {
	buttons := make([]tele.InlineButton, 0, 4)
	for _, m := range []string{"00", "15", "30", "45"} {
		buttons = append(buttons, btn(hour+":"+m, pick(hour+m)))
	}
	return [][]tele.InlineButton{buttons, row(back)}
}

func resolveMove(arg, today string) *string {
	var date string
	switch arg {
	case MoveNone:
		return nil
	case MoveToday:
		date = today
	case MoveTomorrow:
		date = timeutil.AddDays(today, 1)
	case MoveWeek:
		date = timeutil.AddDays(today, 7)
	default:
		date = arg
	}
	return &date
}

type todayView struct {
	header  string
	today   string
	overdue []store.Task
	tasks   []store.Task
}

const maxListedTasks = 30

func (v todayView) render() (string, *tele.ReplyMarkup) {
	var b strings.Builder
	b.WriteString(v.header)

	total := len(v.overdue) + len(v.tasks)
	if total == 0 {
		b.WriteString("\n\nНа сегодня задач нет 🎉")
		return b.String(), nil
	}

	var rows [][]tele.InlineButton
	listed := 0
	section := func(title string, tasks []store.Task, withDue bool) {
		if len(tasks) == 0 {
			return
		}
		b.WriteString("\n\n<b>" + title + "</b>")
		for _, t := range tasks {
			if listed >= maxListedTasks {
				return
			}
			listed++
			line := "\n• " + esc(t.Title) + " <i>— " + esc(t.ProjectName)
			if withDue && t.DueDate != nil {
				line += ", " + humanDate(*t.DueDate, v.today)
			}
			b.WriteString(line + "</i>")
			rows = append(rows, row(
				btn("✅ "+shorten(t.Title, 30), cb(ActTodayDone, t.ID)),
				btn("📅", cb(ActTodayMoveMenu, t.ID)),
			))
		}
	}
	section("Просрочено", v.overdue, true)
	section("На сегодня", v.tasks, false)
	if total > listed {
		b.WriteString(fmt.Sprintf("\n\n…и ещё %d — смотрите на сайте", total-listed))
	}
	rows = append(rows, row(btn("🔄 Обновить", cb(ActTodayRefresh, 0))))
	return b.String(), inline(rows...)
}

func taskCardText(t store.Task, reminders []store.Reminder, loc *time.Location, today string) string {
	var b strings.Builder
	b.WriteString("<b>" + esc(t.Title) + "</b>\n")
	b.WriteString("📁 " + esc(t.ProjectName) + "\n")
	b.WriteString("Статус: " + statusNames[t.Status] + "\n")
	if t.DueDate != nil {
		b.WriteString("📅 Срок: " + humanDate(*t.DueDate, today) + "\n")
	} else {
		b.WriteString("📅 Без срока\n")
	}
	if len(reminders) == 0 {
		b.WriteString("⏰ Напоминаний нет")
	} else {
		labels := make([]string, 0, len(reminders))
		for _, r := range reminders {
			local := r.RemindAt.In(loc)
			labels = append(labels, humanDate(local.Format(timeutil.DateLayout), today)+" в "+local.Format("15:04"))
		}
		b.WriteString("⏰ " + strings.Join(labels, ", "))
	}
	if t.Description != "" {
		b.WriteString("\n\n" + esc(shorten(t.Description, 300)))
	}
	return b.String()
}
