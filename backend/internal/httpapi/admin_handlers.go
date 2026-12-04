package httpapi

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/remembermewho/personal-task-tracker/backend/internal/auth"
	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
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
	writeJSON(w, http.StatusOK, users)
}

func (s *Server) adminCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Login string `json:"login"`
		Name  string `json:"name"`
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
