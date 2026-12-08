package httpapi

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/remembermewho/personal-task-tracker/backend/internal/auth"
	"github.com/remembermewho/personal-task-tracker/backend/internal/plans"
	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
	"github.com/remembermewho/personal-task-tracker/backend/internal/timeutil"
)

var loginPattern = regexp.MustCompile(`^[a-z0-9_.-]{3,32}$`)

func ValidLogin(login string) bool {
	return loginPattern.MatchString(login)
}

func (s *Server) adminListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	for i := range users {
		users[i].PlanUntil = planUntil(users[i].PlanExpiresAt, users[i].Timezone)
	}
	writeJSON(w, http.StatusOK, users)
}

func (s *Server) listPlans(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, plans.All())
}

func (s *Server) adminSetPlan(w http.ResponseWriter, r *http.Request) {
	userID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	var req struct {
		Plan      string  `json:"plan"`
		ExpiresAt *string `json:"expires_at"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if !plans.Valid(req.Plan) {
		badRequest(w, "Неизвестный уровень")
		return
	}
	target, err := s.store.UserByID(r.Context(), userID)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	if target.IsAdmin() {
		badRequest(w, "У администратора всегда уровень «Без ограничений»")
		return
	}
	loc := timeutil.Location(target.Timezone)
	var expires *time.Time
	if req.ExpiresAt != nil {
		date := strings.TrimSpace(*req.ExpiresAt)
		if !timeutil.ValidDate(date) {
			badRequest(w, "Срок должен быть в формате ГГГГ-ММ-ДД")
			return
		}
		if date < timeutil.Today(loc, s.now()) {
			badRequest(w, "Срок не может быть в прошлом")
			return
		}
		at, err := plans.ExpiryFromDate(date, loc)
		if err != nil {
			badRequest(w, "Срок должен быть в формате ГГГГ-ММ-ДД")
			return
		}
		expires = &at
	}
	updated, err := s.store.SetPlan(r.Context(), userID, req.Plan, expires)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	until := planUntil(updated.PlanExpiresAt, updated.Timezone)
	s.notifyAsync(func(ctx context.Context) { s.collab.PlanChanged(ctx, updated.ID, updated.Plan, until) })
	writeJSON(w, http.StatusOK, map[string]any{
		"plan":            updated.Plan,
		"plan_expires_at": updated.PlanExpiresAt,
		"plan_until":      until,
	})
}

func (s *Server) adminCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Login string `json:"login"`
		Name  string `json:"name"`
		Plan  string `json:"plan"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	login := strings.ToLower(strings.TrimSpace(req.Login))
	name := strings.TrimSpace(req.Name)
	if !ValidLogin(login) {
		badRequest(w, "Логин: 3–32 символа, латинские буквы, цифры и символы _ . -")
		return
	}
	if name == "" {
		name = login
	}
	if runeLen(name) > 100 {
		badRequest(w, "Имя не длиннее 100 символов")
		return
	}
	if req.Plan == "" {
		req.Plan = plans.Basic
	}
	if !plans.Valid(req.Plan) {
		badRequest(w, "Неизвестный уровень")
		return
	}
	password, err := auth.GenerateTempPassword()
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	user, err := s.store.CreateUser(r.Context(), store.NewUser{
		Login:              login,
		Name:               name,
		PasswordHash:       hash,
		Role:               store.RoleUser,
		MustChangePassword: true,
		Timezone:           s.defaultTimezone,
		Plan:               req.Plan,
	})
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"user": store.AdminUser{
			ID:        user.ID,
			Login:     user.Login,
			Name:      user.Name,
			Role:      user.Role,
			CreatedAt: user.CreatedAt,
			Plan:      user.EffectivePlan(),
			Limits:    plans.For(user.EffectivePlan()),
		},
		"password": password,
	})
}

func (s *Server) adminResetPassword(w http.ResponseWriter, r *http.Request) {
	userID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	password, err := auth.GenerateTempPassword()
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	if err := s.store.ResetPasswordByAdmin(r.Context(), userID, hash); err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"password": password})
}

func (s *Server) adminBlock(w http.ResponseWriter, r *http.Request) {
	s.adminSetBlocked(w, r, true)
}

func (s *Server) adminUnblock(w http.ResponseWriter, r *http.Request) {
	s.adminSetBlocked(w, r, false)
}

func (s *Server) adminSetBlocked(w http.ResponseWriter, r *http.Request, blocked bool) {
	userID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	if blocked && userID == identity(r).User.ID {
		badRequest(w, "Нельзя заблокировать самого себя")
		return
	}
	if err := s.store.SetBlocked(r.Context(), userID, blocked); err != nil {
		s.storeError(w, r, err)
		return
	}
	noContent(w)
}
