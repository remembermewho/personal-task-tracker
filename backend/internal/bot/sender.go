package bot

import (
	"context"
	"errors"
	"fmt"
	"net"

	tele "gopkg.in/telebot.v3"

	"github.com/remembermewho/personal-task-tracker/backend/internal/notify"
	"github.com/remembermewho/personal-task-tracker/backend/internal/plans"
	"github.com/remembermewho/personal-task-tracker/backend/internal/scheduler"
	"github.com/remembermewho/personal-task-tracker/backend/internal/timeutil"
)

func classifySendError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, tele.ErrBlockedByUser) || errors.Is(err, tele.ErrUserIsDeactivated) ||
		errors.Is(err, tele.ErrChatNotFound) || errors.Is(err, tele.ErrKickedFromGroup) {
		return fmt.Errorf("%w: %w", scheduler.ErrChatUnavailable, err)
	}
	var flood tele.FloodError
	if errors.As(err, &flood) {
		return &scheduler.TemporaryError{Err: err}
	}
	var apiErr *tele.Error
	if errors.As(err, &apiErr) {
		if apiErr.Code >= 500 || apiErr.Code == 429 {
			return &scheduler.TemporaryError{Err: err}
		}
		return err
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return &scheduler.TemporaryError{Err: err}
	}
	return err
}

func (b *Bot) sendTo(chatID int64, text string, markup *tele.ReplyMarkup) error {
	_, err := b.tb.Send(tele.ChatID(chatID), text, options(markup)...)
	return classifySendError(err)
}

func (b *Bot) SendReminder(_ context.Context, chatID int64, m scheduler.ReminderMessage) error {
	today := timeutil.Today(timeutil.Location(m.Timezone), b.now())
	text := "⏰ <b>" + esc(m.TaskTitle) + "</b>\n📁 " + esc(m.ProjectName)
	if m.DueDate != nil {
		text += " · 📅 " + humanDate(*m.DueDate, today)
	}
	rows := [][]tele.InlineButton{row(
		btn("✅ Готово", cb(ActReminderDone, m.TaskID)),
		btn("+1 час", cb(ActReminderHour, m.TaskID)),
		btn("На завтра", cb(ActReminderTomorrow, m.TaskID, m.LocalTime[:2]+m.LocalTime[3:])),
	)}
	text, markup := b.withLink(text, "🌐 Открыть", fmt.Sprintf("/tasks/%d", m.TaskID), rows)
	return b.sendTo(chatID, text, markup)
}

func (b *Bot) SendDigest(_ context.Context, chatID int64, m scheduler.DigestMessage) error {
	total := len(m.Overdue) + len(m.Today)
	header := "☀️ <b>Доброе утро!</b>"
	if total > 0 {
		header += fmt.Sprintf(" На сегодня %d %s", total, plural(total, "задача", "задачи", "задач"))
	}
	text, markup := todayView{header: header, today: m.Date, overdue: m.Overdue, tasks: m.Today}.render()
	return b.sendTo(chatID, text, markup)
}

func (b *Bot) SendPasswordReset(_ context.Context, chatID int64, resetURL string) error {
	text := "🔑 <b>Сброс пароля</b>\n\nКто-то запросил сброс пароля для вашего аккаунта. Ссылка действует 15 минут и сработает один раз.\nЕсли это были не вы — просто проигнорируйте сообщение."
	var markup *tele.ReplyMarkup
	if b.urlButtons {
		markup = inline(row(urlBtn("Сбросить пароль", resetURL)))
	} else {
		text += "\n\n" + esc(resetURL)
	}
	return b.sendTo(chatID, text, markup)
}

func (b *Bot) SendAssigned(_ context.Context, chatID int64, m notify.Assigned) error {
	text := "📌 Вам назначили задачу «" + esc(m.TaskTitle) + "» в проекте «" + esc(m.ProjectName) + "»"
	rows := [][]tele.InlineButton{row(btn("▶ В работу", cb(ActAssignedStart, m.TaskID)))}
	text, markup := b.withLink(text, "Открыть", fmt.Sprintf("/tasks/%d", m.TaskID), rows)
	return b.sendTo(chatID, text, markup)
}

func (b *Bot) SendDone(_ context.Context, chatID int64, m notify.Done) error {
	text := "✅ " + esc(m.ActorName) + " выполнил задачу «" + esc(m.TaskTitle) + "»\n📁 " + esc(m.ProjectName)
	text, markup := b.withLink(text, "Открыть", fmt.Sprintf("/tasks/%d", m.TaskID), nil)
	return b.sendTo(chatID, text, markup)
}

func (b *Bot) SendAddedToProject(_ context.Context, chatID int64, m notify.ProjectEvent) error {
	text := "👥 " + esc(m.ActorName) + " добавил вас в проект «" + esc(m.ProjectName) + "»"
	text, markup := b.withLink(text, "Открыть", fmt.Sprintf("/projects/%d", m.ProjectID), nil)
	return b.sendTo(chatID, text, markup)
}

func (b *Bot) SendJoined(_ context.Context, chatID int64, m notify.ProjectEvent) error {
	text := "👥 " + esc(m.ActorName) + " вступил в проект «" + esc(m.ProjectName) + "»"
	text, markup := b.withLink(text, "Открыть", fmt.Sprintf("/projects/%d", m.ProjectID), nil)
	return b.sendTo(chatID, text, markup)
}

func (b *Bot) SendPlanChanged(_ context.Context, chatID int64, m notify.PlanChanged) error {
	text := "⭐ Ваш уровень изменён на «" + plans.Name(m.Plan) + "»"
	if m.Until != nil {
		text += " до " + plans.HumanDate(*m.Until)
	} else {
		text += " бессрочно"
	}
	text, markup := b.withLink(text, "Открыть кабинет", "/profile", nil)
	return b.sendTo(chatID, text, markup)
}

func (b *Bot) SendPlanExpired(_ context.Context, chatID int64, m scheduler.PlanMessage) error {
	text := "Срок уровня «" + plans.Name(m.OldPlan) + "» закончился, теперь у вас «" + plans.Name(m.Plan) + "». Все ваши данные на месте"
	text, markup := b.withLink(text, "Открыть кабинет", "/profile", nil)
	return b.sendTo(chatID, text, markup)
}

func (b *Bot) SendPlanWarning(_ context.Context, chatID int64, m scheduler.PlanMessage) error {
	text := "⏳ Уровень «" + plans.Name(m.Plan) + "» действует до " + plans.HumanDate(m.Until)
	text, markup := b.withLink(text, "Открыть кабинет", "/profile", nil)
	return b.sendTo(chatID, text, markup)
}
