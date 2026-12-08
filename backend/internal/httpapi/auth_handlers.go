package httpapi

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/remembermewho/personal-task-tracker/backend/internal/auth"
	"github.com/remembermewho/personal-task-tracker/backend/internal/plans"
	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
	"github.com/remembermewho/personal-task-tracker/backend/internal/timeutil"
)

const (
	codeTTL               = 15 * time.Minute
	invalidCredentialsMsg = "Неверный логин или пароль"
	forgotPasswordMsg     = "Если аккаунт существует и к нему подключён Telegram, ссылка отправлена в бот"
)

type telegramStatus struct {
	Linked    bool    `json:"linked"`
	Username  *string `json:"username"`
	Available bool    `json:"available"`
}

type meResponse struct {
	store.User
	Telegram      telegramStatus `json:"telegram"`
	Plan          string         `json:"plan"`
	PlanExpiresAt *time.Time     `json:"plan_expires_at"`
	PlanUntil     *string        `json:"plan_until"`
	Limits        plans.Limits   `json:"limits"`
	Usage         store.Usage    `json:"usage"`
}

func planUntil(expires *time.Time, timezone string) *string {
	if expires == nil {
		return nil
	}
	until := plans.UntilDate(*expires, timeutil.Location(timezone))
	return &until
}

func (s *Server) meFor(ctx context.Context, user store.User) (meResponse, error) {
	resp := meResponse{User: user, Telegram: telegramStatus{Available: s.botUsername != ""}}
	resp.Plan = user.EffectivePlan()
	if !user.IsAdmin() {
		resp.PlanExpiresAt = user.PlanExpiresAt
		resp.PlanUntil = planUntil(user.PlanExpiresAt, user.Timezone)
	}
	resp.Limits = plans.For(resp.Plan)
	usage, err := s.store.Usage(ctx, user.ID)
	if err != nil {
		return meResponse{}, err
	}
	resp.Usage = usage
	link, err := s.store.TelegramLinkByUser(ctx, user.ID)
	switch {
	case err == nil:
		resp.Telegram.Linked = true
		resp.Telegram.Username = link.Username
	case !errors.Is(err, store.ErrNotFound):
		return meResponse{}, err
	}
	return resp, nil
}

func lockedMessage(remaining time.Duration) string {
	minutes := int(math.Ceil(remaining.Minutes()))
	if minutes < 1 {
		minutes = 1
	}
	return fmt.Sprintf("Слишком много попыток, попробуйте через %d мин", minutes)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	now := s.now()
	if !s.ipLimiter.Allow(clientIP(r), now) {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", lockedMessage(time.Minute))
		return
	}

	login := strings.ToLower(strings.TrimSpace(req.Login))
	user, err := s.store.UserByLogin(r.Context(), login)
	if errors.Is(err, store.ErrNotFound) {
		auth.SimulatePasswordCheck(req.Password)
		writeError(w, http.StatusUnauthorized, "invalid_credentials", invalidCredentialsMsg)
		return
	}
	if err != nil {
		s.storeError(w, r, err)
		return
	}

	if locked, remaining := auth.IsLocked(user.LockedUntil, now); locked {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", lockedMessage(remaining))
		return
	}

	if !auth.CheckPassword(user.PasswordHash, req.Password) {
		count, lockedUntil := auth.RegisterFailure(user.FailedLoginCount, now)
		if err := s.store.SetLoginFailure(r.Context(), user.ID, count, lockedUntil); err != nil {
			s.storeError(w, r, err)
			return
		}
		if lockedUntil != nil {
			writeError(w, http.StatusTooManyRequests, "too_many_attempts", lockedMessage(auth.LockDuration))
			return
		}
		writeError(w, http.StatusUnauthorized, "invalid_credentials", invalidCredentialsMsg)
		return
	}

	if user.IsBlocked {
		writeError(w, http.StatusForbidden, "account_blocked", "Аккаунт заблокирован")
		return
	}

	if err := s.store.SetLoginSuccess(r.Context(), user.ID, now); err != nil {
		s.storeError(w, r, err)
		return
	}
	if _, err := s.sessions.Start(r.Context(), w, user.ID, r.UserAgent(), clientIP(r)); err != nil {
		s.storeError(w, r, err)
		return
	}
	user.LastLoginAt = &now
	resp, err := s.meFor(r.Context(), user)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if id, ok := auth.FromContext(r.Context()); ok {
		if err := s.store.DeleteSession(r.Context(), id.SessionID); err != nil {
			s.storeError(w, r, err)
			return
		}
	}
	s.sessions.Clear(w)
	noContent(w)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	resp, err := s.meFor(r.Context(), identity(r).User)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func passwordError(err error) string {
	if errors.Is(err, auth.ErrPasswordTooLong) {
		return "Пароль слишком длинный"
	}
	return fmt.Sprintf("Пароль должен быть не короче %d символов", auth.MinPasswordLength)
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	id := identity(r)
	if !id.User.MustChangePassword && !auth.CheckPassword(id.User.PasswordHash, req.CurrentPassword) {
		writeError(w, http.StatusBadRequest, "invalid_password", "Текущий пароль указан неверно")
		return
	}
	if err := auth.ValidatePassword(req.NewPassword); err != nil {
		badRequest(w, passwordError(err))
		return
	}
	if auth.CheckPassword(id.User.PasswordHash, req.NewPassword) {
		badRequest(w, "Новый пароль должен отличаться от текущего")
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	if err := s.store.UpdatePassword(r.Context(), id.User.ID, hash, false); err != nil {
		s.storeError(w, r, err)
		return
	}
	if err := s.store.DeleteOtherSessions(r.Context(), id.User.ID, id.SessionID); err != nil {
		s.storeError(w, r, err)
		return
	}
	user, err := s.store.UserByID(r.Context(), id.User.ID)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	resp, err := s.meFor(r.Context(), user)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) logoutAll(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if err := s.store.DeleteOtherSessions(r.Context(), id.User.ID, id.SessionID); err != nil {
		s.storeError(w, r, err)
		return
	}
	noContent(w)
}

func (s *Server) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Login string `json:"login"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	login := strings.ToLower(strings.TrimSpace(req.Login))
	if login != "" && s.notifier != nil && s.ipLimiter.Allow("forgot:"+clientIP(r), s.now()) {
		s.runBackground(func(ctx context.Context) {
			s.sendPasswordReset(ctx, login)
		})
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": forgotPasswordMsg})
}

func (s *Server) sendPasswordReset(ctx context.Context, login string) {
	user, err := s.store.UserByLogin(ctx, login)
	if err != nil || user.IsBlocked {
		return
	}
	link, err := s.store.TelegramLinkByUser(ctx, user.ID)
	if err != nil {
		return
	}
	code, err := auth.NewToken()
	if err != nil {
		s.log.Error("generate reset code", "err", err)
		return
	}
	now := s.now()
	if err := s.store.CreateCode(ctx, user.ID, s.hasher.Hash(code), store.CodePasswordReset, now, now.Add(codeTTL)); err != nil {
		s.log.Error("store reset code", "err", err)
		return
	}
	resetURL := s.appURL + "/reset-password?code=" + url.QueryEscape(code)
	if err := s.notifier.SendPasswordReset(ctx, link.ChatID, resetURL); err != nil {
		s.log.Error("send password reset", "user_id", user.ID, "err", err)
	}
}

func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code        string `json:"code"`
		NewPassword string `json:"new_password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := auth.ValidatePassword(req.NewPassword); err != nil {
		badRequest(w, passwordError(err))
		return
	}
	code := strings.TrimSpace(req.Code)
	if code == "" {
		writeError(w, http.StatusBadRequest, "invalid_code", "Ссылка недействительна или устарела")
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	_, err = s.store.ResetPasswordWithCode(r.Context(), s.hasher.Hash(code), hash, s.now())
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusBadRequest, "invalid_code", "Ссылка недействительна или устарела")
		return
	}
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	s.sessions.Clear(w)
	noContent(w)
}

var (
	themes    = []string{"dark", "graphite", "board", "light"}
	accents   = []string{"amber", "mint", "blue", "pink", "lime", "mono"}
	fonts     = []string{"inter", "golos", "plex"}
	textSizes = []string{"normal", "large"}
)

func (s *Server) updateProfile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name          *string `json:"name"`
		Timezone      *string `json:"timezone"`
		DigestEnabled *bool   `json:"digest_enabled"`
		DigestTime    *string `json:"digest_time"`
		Theme         *string `json:"theme"`
		Accent        *string `json:"accent"`
		Font          *string `json:"font"`
		TextSize      *string `json:"text_size"`

		NotifyAssigned *bool `json:"notify_assigned"`
		NotifyDone     *bool `json:"notify_done"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Name = trimmed(req.Name)
	req.Timezone = trimmed(req.Timezone)
	req.DigestTime = trimmed(req.DigestTime)
	if req.Name != nil && runeLen(*req.Name) > 100 {
		badRequest(w, "Имя не длиннее 100 символов")
		return
	}
	if req.Timezone != nil && !timeutil.ValidTimezone(*req.Timezone) {
		badRequest(w, "Неизвестный часовой пояс")
		return
	}
	if req.DigestTime != nil {
		h, m, err := timeutil.ParseClock(*req.DigestTime)
		if err != nil {
			badRequest(w, "Время дайджеста должно быть в формате ЧЧ:ММ")
			return
		}
		normalized := fmt.Sprintf("%02d:%02d", h, m)
		req.DigestTime = &normalized
	}
	for _, choice := range []struct {
		value   *string
		allowed []string
		message string
	}{
		{req.Theme, themes, "Неизвестная тема"},
		{req.Accent, accents, "Неизвестный акцентный цвет"},
		{req.Font, fonts, "Неизвестный шрифт"},
		{req.TextSize, textSizes, "Неизвестный размер текста"},
	} {
		if choice.value != nil && !slices.Contains(choice.allowed, *choice.value) {
			badRequest(w, choice.message)
			return
		}
	}
	id := identity(r)
	user, err := s.store.UpdateProfile(r.Context(), id.User.ID, store.ProfileUpdate{
		Name:          req.Name,
		Timezone:      req.Timezone,
		DigestEnabled: req.DigestEnabled,
		DigestTime:    req.DigestTime,
		Theme:         req.Theme,
		Accent:        req.Accent,
		Font:          req.Font,
		TextSize:      req.TextSize,

		NotifyAssigned: req.NotifyAssigned,
		NotifyDone:     req.NotifyDone,
	})
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	resp, err := s.meFor(r.Context(), user)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) createTelegramLink(w http.ResponseWriter, r *http.Request) {
	if s.botUsername == "" {
		writeError(w, http.StatusServiceUnavailable, "telegram_disabled", "Telegram-бот не настроен")
		return
	}
	code, err := auth.NewToken()
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	now := s.now()
	expires := now.Add(codeTTL)
	if err := s.store.CreateCode(r.Context(), identity(r).User.ID, s.hasher.Hash(code), store.CodeTelegramLink, now, expires); err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"url":        "https://t.me/" + s.botUsername + "?start=" + code,
		"expires_at": expires.UTC(),
	})
}

func (s *Server) deleteTelegramLink(w http.ResponseWriter, r *http.Request) {
	if err := s.store.UnlinkTelegram(r.Context(), identity(r).User.ID); err != nil {
		s.storeError(w, r, err)
		return
	}
	noContent(w)
}
