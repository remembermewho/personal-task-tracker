package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
	"github.com/remembermewho/personal-task-tracker/backend/internal/timeutil"
)

const maxDescriptionLength = 10000

func validTitle(title string) bool {
	n := runeLen(title)
	return n >= 1 && n <= 200
}

func (s *Server) listProjectTasks(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	status := r.URL.Query().Get("status")
	if status != "" && !store.ValidStatus(status) {
		badRequest(w, "Неизвестный статус")
		return
	}
	assignee := r.URL.Query().Get("assignee")
	if !validAssigneeFilter(assignee) {
		badRequest(w, "Неизвестный фильтр по исполнителю")
		return
	}
	tasks, err := s.store.ListProjectTasksFiltered(r.Context(), identity(r).User.ID, projectID, status, assignee)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, tasks)
}

type taskFields struct {
	title       *string
	description *string
	status      *string
	priority    *string
	dueDate     *string
}

func validateTaskFields(w http.ResponseWriter, f taskFields) bool {
	if f.title != nil && !validTitle(*f.title) {
		badRequest(w, "Название задачи: от 1 до 200 символов")
		return false
	}
	if f.description != nil && runeLen(*f.description) > maxDescriptionLength {
		badRequest(w, "Описание слишком длинное")
		return false
	}
	if f.status != nil && !store.ValidStatus(*f.status) {
		badRequest(w, "Неизвестный статус")
		return false
	}
	if f.priority != nil && !store.ValidPriority(*f.priority) {
		badRequest(w, "Неизвестный приоритет")
		return false
	}
	if f.dueDate != nil && !timeutil.ValidDate(*f.dueDate) {
		badRequest(w, "Дата должна быть в формате ГГГГ-ММ-ДД")
		return false
	}
	return true
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	var req struct {
		Title       string  `json:"title"`
		Description string  `json:"description"`
		Status      string  `json:"status"`
		Priority    string  `json:"priority"`
		DueDate     *string `json:"due_date"`
		AssigneeID  *int64  `json:"assignee_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	in := store.TaskInput{
		AssigneeID:  req.AssigneeID,
		Title:       strings.TrimSpace(req.Title),
		Description: strings.TrimSpace(req.Description),
		Status:      req.Status,
		Priority:    req.Priority,
		DueDate:     req.DueDate,
	}
	if in.Status == "" {
		in.Status = store.StatusTodo
	}
	if in.Priority == "" {
		in.Priority = store.PriorityMedium
	}
	if !validateTaskFields(w, taskFields{title: &in.Title, description: &in.Description, status: &in.Status, priority: &in.Priority, dueDate: in.DueDate}) {
		return
	}
	user := identity(r).User
	task, err := s.store.CreateTask(r.Context(), user.ID, projectID, in, s.now())
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	s.notifyAsync(func(ctx context.Context) { s.collab.TaskCreated(ctx, user, task) })
	writeJSON(w, http.StatusCreated, task)
}

func (s *Server) getTask(w http.ResponseWriter, r *http.Request) {
	taskID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	task, err := s.store.GetTask(r.Context(), identity(r).User.ID, taskID)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (s *Server) updateTask(w http.ResponseWriter, r *http.Request) {
	taskID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	var req struct {
		Title       *string                `json:"title"`
		Description *string                `json:"description"`
		Status      *string                `json:"status"`
		Priority    *string                `json:"priority"`
		DueDate     store.Optional[string] `json:"due_date"`
		ProjectID   *int64                 `json:"project_id"`
		Position    *int                   `json:"position"`
		AssigneeID  store.Optional[int64]  `json:"assignee_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Title = trimmed(req.Title)
	req.Description = trimmed(req.Description)
	if !validateTaskFields(w, taskFields{title: req.Title, description: req.Description, status: req.Status, priority: req.Priority, dueDate: req.DueDate.Value}) {
		return
	}
	if req.Position != nil && *req.Position < 0 {
		badRequest(w, "Позиция не может быть отрицательной")
		return
	}
	user := identity(r).User
	change, err := s.store.UpdateTaskChange(r.Context(), user.ID, taskID, store.TaskUpdate{
		Title:       req.Title,
		Description: req.Description,
		Status:      req.Status,
		Priority:    req.Priority,
		DueDate:     req.DueDate,
		ProjectID:   req.ProjectID,
		Position:    req.Position,
		AssigneeID:  req.AssigneeID,
	}, s.now())
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	s.notifyAsync(func(ctx context.Context) { s.collab.TaskChanged(ctx, user, change) })
	writeJSON(w, http.StatusOK, change.After)
}

func (s *Server) deleteTask(w http.ResponseWriter, r *http.Request) {
	taskID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	err := s.store.DeleteTask(r.Context(), identity(r).User.ID, taskID)
	if errors.Is(err, store.ErrForbidden) {
		writeError(w, http.StatusForbidden, "forbidden", "Удалить задачу может только её автор или владелец проекта")
		return
	}
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	noContent(w)
}

type todayResponse struct {
	Date              string                   `json:"date"`
	Overdue           []store.Task             `json:"overdue"`
	Today             []store.Task             `json:"today"`
	UpcomingReminders []store.UpcomingReminder `json:"upcoming_reminders"`
}

func (s *Server) today(w http.ResponseWriter, r *http.Request) {
	user := identity(r).User
	date := timeutil.Today(timeutil.Location(user.Timezone), s.now())
	overdue, todays, err := s.store.TodayTasks(r.Context(), user.ID, date)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	reminders, err := s.store.UpcomingReminders(r.Context(), user.ID, 10)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, todayResponse{Date: date, Overdue: overdue, Today: todays, UpcomingReminders: reminders})
}

func (s *Server) listReminders(w http.ResponseWriter, r *http.Request) {
	taskID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	reminders, err := s.store.ListReminders(r.Context(), identity(r).User.ID, taskID)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, reminders)
}

func (s *Server) createReminder(w http.ResponseWriter, r *http.Request) {
	taskID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	var req struct {
		RemindAt string `json:"remind_at"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	user := identity(r).User
	remindAt, err := timeutil.ParseLocalDateTime(timeutil.Location(user.Timezone), strings.TrimSpace(req.RemindAt))
	if err != nil {
		badRequest(w, "Укажите дату и время напоминания")
		return
	}
	now := s.now()
	if !remindAt.After(now) {
		badRequest(w, "Нельзя поставить напоминание в прошлом")
		return
	}
	reminder, err := s.store.CreateReminder(r.Context(), user.ID, taskID, remindAt, now)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, reminder)
}

func (s *Server) deleteReminder(w http.ResponseWriter, r *http.Request) {
	reminderID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	if err := s.store.DeleteReminder(r.Context(), identity(r).User.ID, reminderID); err != nil {
		s.storeError(w, r, err)
		return
	}
	noContent(w)
}

func validAssigneeFilter(v string) bool {
	if v == store.AssigneeAll || v == store.AssigneeMe || v == store.AssigneeNone {
		return true
	}
	id, err := strconv.ParseInt(v, 10, 64)
	return err == nil && id > 0
}
