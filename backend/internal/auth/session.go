package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
)

const (
	CookieName    = "session"
	SessionTTL    = 30 * 24 * time.Hour
	touchInterval = 10 * time.Minute
)

type Identity struct {
	SessionID int64
	User      store.User
}

type contextKey struct{}

func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, contextKey{}, id)
}

func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(contextKey{}).(Identity)
	return id, ok
}

type Sessions struct {
	store  *store.Store
	hasher Hasher
	secure bool
	now    func() time.Time
	log    *slog.Logger
}

func NewSessions(st *store.Store, hasher Hasher, secure bool, now func() time.Time, log *slog.Logger) *Sessions {
	return &Sessions{store: st, hasher: hasher, secure: secure, now: now, log: log}
}

func (m *Sessions) Start(ctx context.Context, w http.ResponseWriter, userID int64, userAgent, ip string) (int64, error) {
	token, err := NewToken()
	if err != nil {
		return 0, err
	}
	now := m.now()
	expires := now.Add(SessionTTL)
	id, err := m.store.CreateSession(ctx, userID, m.hasher.Hash(token), truncate(userAgent, 512), ip, now, expires)
	if err != nil {
		return 0, err
	}
	m.setCookie(w, token, expires)
	return id, nil
}

func (m *Sessions) Clear(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (m *Sessions) setCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(expires.Sub(m.now()).Seconds()),
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (m *Sessions) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(CookieName)
		if err != nil || cookie.Value == "" {
			next.ServeHTTP(w, r)
			return
		}
		now := m.now()
		sess, user, err := m.store.SessionWithUser(r.Context(), m.hasher.Hash(cookie.Value), now)
		if err != nil {
			if !errors.Is(err, store.ErrNotFound) {
				m.log.Error("load session", "err", err)
			}
			next.ServeHTTP(w, r)
			return
		}
		if user.IsBlocked {
			next.ServeHTTP(w, r)
			return
		}
		if now.Sub(sess.LastSeenAt) >= touchInterval {
			expires := now.Add(SessionTTL)
			if err := m.store.TouchSession(r.Context(), sess.ID, now, expires); err != nil {
				m.log.Error("touch session", "err", err)
			} else {
				m.setCookie(w, cookie.Value, expires)
			}
		}
		ctx := WithIdentity(r.Context(), Identity{SessionID: sess.ID, User: user})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}
