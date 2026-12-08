package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/remembermewho/personal-task-tracker/backend/internal/auth"
	"github.com/remembermewho/personal-task-tracker/backend/internal/notify"
	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
)

type Notifier interface {
	SendPasswordReset(ctx context.Context, chatID int64, url string) error
}

type Options struct {
	Store           *store.Store
	Sessions        *auth.Sessions
	Hasher          auth.Hasher
	Notifier        Notifier
	Collab          *notify.Notifier
	AppURL          string
	BotUsername     string
	DefaultTimezone string
	Log             *slog.Logger
	Now             func() time.Time
}

type Server struct {
	store           *store.Store
	sessions        *auth.Sessions
	hasher          auth.Hasher
	notifier        Notifier
	collab          *notify.Notifier
	appURL          string
	botUsername     string
	defaultTimezone string
	log             *slog.Logger
	now             func() time.Time
	ipLimiter       *auth.IPLimiter
	memberLimiter   *auth.IPLimiter
	exportLimiter   *auth.IPLimiter
	background      chan struct{}
}

func New(o Options) *Server {
	clock := o.Now
	if clock == nil {
		clock = time.Now
	}
	now := func() time.Time { return clock().UTC() }
	return &Server{
		store:           o.Store,
		sessions:        o.Sessions,
		hasher:          o.Hasher,
		notifier:        o.Notifier,
		collab:          o.Collab,
		appURL:          o.AppURL,
		botUsername:     o.BotUsername,
		defaultTimezone: o.DefaultTimezone,
		log:             o.Log,
		now:             now,
		ipLimiter:       auth.NewIPLimiter(20, time.Minute),
		memberLimiter:   auth.NewIPLimiter(20, time.Minute),
		exportLimiter:   auth.NewIPLimiter(10, time.Minute),
		background:      make(chan struct{}, 8),
	}
}

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(recoverer(s.log), requestLogger(s.log))
	r.Get("/healthz", s.health)

	r.Route("/api", func(r chi.Router) {
		r.Use(csrfGuard, s.sessions.Middleware)

		r.Post("/auth/login", s.login)
		r.Post("/auth/logout", s.logout)
		r.Post("/auth/forgot-password", s.forgotPassword)
		r.Post("/auth/reset-password", s.resetPassword)

		r.Group(func(r chi.Router) {
			r.Use(requireUser)
			r.Get("/auth/me", s.me)
			r.Post("/auth/change-password", s.changePassword)

			r.Group(func(r chi.Router) {
				r.Use(requirePasswordChanged)

				r.Post("/auth/logout-all", s.logoutAll)
				r.Patch("/profile", s.updateProfile)
				r.Post("/telegram/link", s.createTelegramLink)
				r.Delete("/telegram/link", s.deleteTelegramLink)

				r.Get("/plans", s.listPlans)
				r.Get("/export/all", s.exportAll)
				r.Get("/export/projects/{id}", s.exportProject)
				r.Get("/projects", s.listProjects)
				r.Post("/projects", s.createProject)
				r.Patch("/projects/{id}", s.updateProject)
				r.Delete("/projects/{id}", s.deleteProject)
				r.Get("/projects/{id}/tasks", s.listProjectTasks)
				r.Post("/projects/{id}/tasks", s.createTask)
				r.Get("/projects/{id}/members", s.listMembers)
				r.Post("/projects/{id}/members", s.addMember)
				r.Delete("/projects/{id}/members/{userID}", s.removeMember)
				r.Post("/projects/{id}/leave", s.leaveProject)
				r.Get("/projects/{id}/invite", s.getInvite)
				r.Post("/projects/{id}/invite", s.createInvite)
				r.Delete("/projects/{id}/invite", s.revokeInvite)
				r.Get("/invites/{token}", s.inviteInfo)
				r.Post("/invites/{token}/accept", s.acceptInvite)

				r.Get("/tasks/today", s.today)
				r.Get("/tasks/{id}", s.getTask)
				r.Patch("/tasks/{id}", s.updateTask)
				r.Delete("/tasks/{id}", s.deleteTask)
				r.Get("/tasks/{id}/reminders", s.listReminders)
				r.Post("/tasks/{id}/reminders", s.createReminder)
				r.Delete("/reminders/{id}", s.deleteReminder)

				r.Group(func(r chi.Router) {
					r.Use(requireAdmin)
					r.Get("/admin/users", s.adminListUsers)
					r.Post("/admin/users", s.adminCreateUser)
					r.Post("/admin/users/{id}/reset-password", s.adminResetPassword)
					r.Post("/admin/users/{id}/block", s.adminBlock)
					r.Post("/admin/users/{id}/unblock", s.adminUnblock)
					r.Patch("/admin/users/{id}/plan", s.adminSetPlan)
				})
			})
		})

		r.NotFound(func(w http.ResponseWriter, r *http.Request) { notFoundError(w) })
		r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Метод не поддерживается")
		})
	})
	return r
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) runBackground(fn func(ctx context.Context)) {
	select {
	case s.background <- struct{}{}:
	default:
		s.log.Warn("background queue is full, task dropped")
		return
	}
	go func() {
		defer func() { <-s.background }()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		fn(ctx)
	}()
}
