package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/remembermewho/personal-task-tracker/backend/internal/plans"
	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
)

const maxBodyBytes = 1 << 20

type errorBody struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{Error: code, Message: message})
}

func noContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

func badRequest(w http.ResponseWriter, message string) {
	writeError(w, http.StatusBadRequest, "validation_error", message)
}

func notFoundError(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "not_found", "Не найдено")
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			badRequest(w, "Пустое тело запроса")
			return false
		}
		badRequest(w, "Некорректный JSON")
		return false
	}
	return true
}

func pathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

type limitBody struct {
	Error   string `json:"error"`
	Limit   string `json:"limit"`
	Max     int    `json:"max"`
	Used    int    `json:"used"`
	Plan    string `json:"plan"`
	Message string `json:"message"`
}

func writeLimit(w http.ResponseWriter, e *store.LimitError, joining bool) {
	writeJSON(w, http.StatusForbidden, limitBody{
		Error:   "plan_limit",
		Limit:   e.Limit,
		Max:     e.Max,
		Used:    e.Used,
		Plan:    e.Plan,
		Message: plans.Message(e.Limit, e.Plan, e.Max, joining),
	})
}

func (s *Server) storeError(w http.ResponseWriter, r *http.Request, err error) {
	var limit *store.LimitError
	if errors.As(err, &limit) {
		writeLimit(w, limit, false)
		return
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		notFoundError(w)
	case errors.Is(err, store.ErrInboxProtected):
		writeError(w, http.StatusBadRequest, "inbox_protected", "Проект «Входящие» нельзя удалить или архивировать")
	case errors.Is(err, store.ErrLoginTaken):
		writeError(w, http.StatusConflict, "login_taken", "Такой логин уже занят")
	case errors.Is(err, store.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "Это может сделать только владелец проекта")
	case errors.Is(err, store.ErrInboxPersonal):
		writeError(w, http.StatusBadRequest, "inbox_personal", "«Входящие» не могут быть общим проектом")
	case errors.Is(err, store.ErrNotShared):
		writeError(w, http.StatusBadRequest, "not_shared", "Это доступно только в общем проекте")
	case errors.Is(err, store.ErrHasMembers):
		writeError(w, http.StatusBadRequest, "has_members", "Сначала удалите участников")
	case errors.Is(err, store.ErrUserNotFound):
		writeError(w, http.StatusBadRequest, "user_not_found", "Пользователь с таким логином не найден")
	case errors.Is(err, store.ErrAlreadyMember):
		writeError(w, http.StatusBadRequest, "already_member", "Он уже в проекте")
	case errors.Is(err, store.ErrSelf):
		writeError(w, http.StatusBadRequest, "self", "Это вы")
	case errors.Is(err, store.ErrOwnerCannotLeave):
		writeError(w, http.StatusBadRequest, "owner_cannot_leave", "Владелец не может покинуть свой проект")
	case errors.Is(err, store.ErrInviteInvalid):
		writeError(w, http.StatusNotFound, "invite_invalid", "Ссылка недействительна, попросите новую у владельца проекта")
	case errors.Is(err, store.ErrAssigneeNotMember):
		writeError(w, http.StatusBadRequest, "assignee_not_member", "Исполнителем можно назначить только участника проекта")
	default:
		s.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Внутренняя ошибка сервера")
	}
}

func trimmed(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	return &v
}

func runeLen(s string) int {
	return len([]rune(s))
}
