package httpapi_test

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
)

func TestLoginErrorsAreIndistinguishable(t *testing.T) {
	h := newHarness(t)
	h.createUser("alice", "password-1", store.RoleUser, false)
	c := h.client()

	unknown := c.login("nobody", "password-1")
	wrong := c.login("alice", "wrong-password")
	expectStatus(t, unknown, http.StatusUnauthorized)
	expectStatus(t, wrong, http.StatusUnauthorized)
	if unknown.message(t) != "Неверный логин или пароль" || wrong.message(t) != unknown.message(t) {
		t.Fatalf("messages differ: %q vs %q", unknown.message(t), wrong.message(t))
	}
}

func TestLoginLockoutAndUnlock(t *testing.T) {
	h := newHarness(t)
	h.createUser("alice", "password-1", store.RoleUser, false)
	c := h.client()

	for i := 1; i <= 4; i++ {
		expectStatus(t, c.login("alice", "bad"), http.StatusUnauthorized)
	}
	fifth := c.login("alice", "bad")
	expectStatus(t, fifth, http.StatusTooManyRequests)
	if !strings.Contains(fifth.message(t), "5 мин") {
		t.Fatalf("unexpected message %q", fifth.message(t))
	}

	h.clock.Advance(2 * time.Minute)
	locked := c.login("alice", "password-1")
	expectStatus(t, locked, http.StatusTooManyRequests)
	if !strings.Contains(locked.message(t), "3 мин") {
		t.Fatalf("unexpected message %q", locked.message(t))
	}

	h.clock.Advance(3*time.Minute + time.Second)
	expectStatus(t, c.login("alice", "password-1"), http.StatusOK)

	u, err := h.store.UserByLogin(context.Background(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	if u.FailedLoginCount != 0 || u.LockedUntil != nil {
		t.Fatalf("counter not reset: %d %v", u.FailedLoginCount, u.LockedUntil)
	}
}

func TestSuccessfulLoginResetsCounter(t *testing.T) {
	h := newHarness(t)
	h.createUser("alice", "password-1", store.RoleUser, false)
	c := h.client()
	for range 4 {
		c.login("alice", "bad")
	}
	c.mustLogin("alice", "password-1")
	for range 4 {
		expectStatus(t, c.login("alice", "bad"), http.StatusUnauthorized)
	}
}

func TestSessionLifecycle(t *testing.T) {
	h := newHarness(t)
	h.createUser("alice", "password-1", store.RoleUser, false)
	c := h.client()

	expectStatus(t, c.do(http.MethodGet, "/api/auth/me", nil), http.StatusUnauthorized)
	c.mustLogin("alice", "password-1")
	expectStatus(t, c.do(http.MethodGet, "/api/auth/me", nil), http.StatusOK)

	h.clock.Advance(20 * 24 * time.Hour)
	expectStatus(t, c.do(http.MethodGet, "/api/auth/me", nil), http.StatusOK)
	h.clock.Advance(20 * 24 * time.Hour)
	expectStatus(t, c.do(http.MethodGet, "/api/auth/me", nil), http.StatusOK)

	h.clock.Advance(31 * 24 * time.Hour)
	expectStatus(t, c.do(http.MethodGet, "/api/auth/me", nil), http.StatusUnauthorized)
}

func TestLogout(t *testing.T) {
	h := newHarness(t)
	h.createUser("alice", "password-1", store.RoleUser, false)
	c := h.client()
	c.mustLogin("alice", "password-1")
	expectStatus(t, c.do(http.MethodPost, "/api/auth/logout", nil), http.StatusNoContent)
	expectStatus(t, c.do(http.MethodGet, "/api/auth/me", nil), http.StatusUnauthorized)
}

func TestLogoutAllKeepsCurrentSession(t *testing.T) {
	h := newHarness(t)
	h.createUser("alice", "password-1", store.RoleUser, false)
	laptop, phone, tablet := h.client(), h.client(), h.client()
	laptop.mustLogin("alice", "password-1")
	phone.mustLogin("alice", "password-1")
	tablet.mustLogin("alice", "password-1")

	expectStatus(t, laptop.do(http.MethodPost, "/api/auth/logout-all", nil), http.StatusNoContent)
	expectStatus(t, laptop.do(http.MethodGet, "/api/auth/me", nil), http.StatusOK)
	expectStatus(t, phone.do(http.MethodGet, "/api/auth/me", nil), http.StatusUnauthorized)
	expectStatus(t, tablet.do(http.MethodGet, "/api/auth/me", nil), http.StatusUnauthorized)
}

func TestCSRFHeaderRequired(t *testing.T) {
	h := newHarness(t)
	h.createUser("alice", "password-1", store.RoleUser, false)

	req, _ := http.NewRequest(http.MethodPost, h.server.URL+"/api/auth/login", strings.NewReader(`{"login":"alice","password":"password-1"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("missing X-Requested-With: status %d", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodPost, h.server.URL+"/api/auth/login", strings.NewReader(`login=alice`))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Requested-With", "fetch")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("form content type: status %d", resp.StatusCode)
	}
}

func TestMustChangePasswordBlocksOtherEndpoints(t *testing.T) {
	h := newHarness(t)
	h.createUser("admin", "admin-password", store.RoleAdmin, false)
	admin := h.client()
	admin.mustLogin("admin", "admin-password")

	created := admin.do(http.MethodPost, "/api/admin/users", map[string]string{"login": "Bob", "name": "Боб"})
	expectStatus(t, created, http.StatusCreated)
	var out struct {
		User     struct{ Login string } `json:"user"`
		Password string                 `json:"password"`
	}
	created.json(t, &out)
	if out.User.Login != "bob" || len(out.Password) != 12 {
		t.Fatalf("unexpected create response %s", created.body)
	}

	bob := h.client()
	bob.mustLogin("bob", out.Password)

	for _, path := range []string{"/api/projects", "/api/tasks/today"} {
		r := bob.do(http.MethodGet, path, nil)
		expectStatus(t, r, http.StatusForbidden)
		if r.errorCode(t) != "must_change_password" {
			t.Fatalf("%s: error %q", path, r.errorCode(t))
		}
	}
	expectStatus(t, bob.do(http.MethodPatch, "/api/profile", map[string]string{"name": "x"}), http.StatusForbidden)
	expectStatus(t, bob.do(http.MethodPost, "/api/auth/logout-all", nil), http.StatusForbidden)

	var me struct {
		MustChangePassword bool `json:"must_change_password"`
	}
	r := bob.do(http.MethodGet, "/api/auth/me", nil)
	expectStatus(t, r, http.StatusOK)
	r.json(t, &me)
	if !me.MustChangePassword {
		t.Fatal("me must report must_change_password")
	}

	expectStatus(t, bob.do(http.MethodPost, "/api/auth/change-password", map[string]string{"new_password": "short"}), http.StatusBadRequest)
	expectStatus(t, bob.do(http.MethodPost, "/api/auth/change-password", map[string]string{"new_password": "brand-new-password"}), http.StatusOK)
	expectStatus(t, bob.do(http.MethodGet, "/api/projects", nil), http.StatusOK)

	fresh := h.client()
	expectStatus(t, fresh.login("bob", out.Password), http.StatusUnauthorized)
	fresh.mustLogin("bob", "brand-new-password")
}

func TestChangePasswordRequiresCurrentAndDropsOtherSessions(t *testing.T) {
	h := newHarness(t)
	h.createUser("alice", "password-1", store.RoleUser, false)
	main, other := h.client(), h.client()
	main.mustLogin("alice", "password-1")
	other.mustLogin("alice", "password-1")

	r := main.do(http.MethodPost, "/api/auth/change-password", map[string]string{"current_password": "wrong", "new_password": "password-2"})
	expectStatus(t, r, http.StatusBadRequest)
	expectStatus(t, main.do(http.MethodPost, "/api/auth/change-password", map[string]string{"current_password": "password-1", "new_password": "password-2"}), http.StatusOK)

	expectStatus(t, main.do(http.MethodGet, "/api/auth/me", nil), http.StatusOK)
	expectStatus(t, other.do(http.MethodGet, "/api/auth/me", nil), http.StatusUnauthorized)
}

func TestAdminEndpointsRequireAdmin(t *testing.T) {
	h := newHarness(t)
	h.createUser("admin", "admin-password", store.RoleAdmin, false)
	alice := h.createUser("alice", "password-1", store.RoleUser, false)
	c := h.client()
	c.mustLogin("alice", "password-1")

	checks := []struct{ method, path string }{
		{http.MethodGet, "/api/admin/users"},
		{http.MethodPost, "/api/admin/users"},
		{http.MethodPost, "/api/admin/users/1/reset-password"},
		{http.MethodPost, "/api/admin/users/1/block"},
		{http.MethodPost, "/api/admin/users/1/unblock"},
	}
	for _, ch := range checks {
		r := c.do(ch.method, ch.path, map[string]string{"login": "eve"})
		if r.status != http.StatusForbidden {
			t.Errorf("%s %s: status %d", ch.method, ch.path, r.status)
		}
	}
	if _, err := h.store.UserByLogin(context.Background(), "eve"); err == nil {
		t.Fatal("user must not be created by non-admin")
	}
	_ = alice

	anon := h.client()
	expectStatus(t, anon.do(http.MethodGet, "/api/admin/users", nil), http.StatusUnauthorized)
}

func TestAdminUserManagement(t *testing.T) {
	h := newHarness(t)
	admin := h.createUser("admin", "admin-password", store.RoleAdmin, false)
	alice := h.createUser("alice", "password-1", store.RoleUser, false)
	ac := h.client()
	ac.mustLogin("admin", "admin-password")
	userClient := h.client()
	userClient.mustLogin("alice", "password-1")

	r := ac.do(http.MethodGet, "/api/admin/users", nil)
	expectStatus(t, r, http.StatusOK)
	var users []store.AdminUser
	r.json(t, &users)
	if len(users) != 2 {
		t.Fatalf("got %d users", len(users))
	}

	expectStatus(t, ac.do(http.MethodPost, "/api/admin/users", map[string]string{"login": "alice"}), http.StatusConflict)
	expectStatus(t, ac.do(http.MethodPost, "/api/admin/users", map[string]string{"login": "a b"}), http.StatusBadRequest)
	expectStatus(t, ac.do(http.MethodPost, "/api/admin/users/"+itoa(admin.ID)+"/block", nil), http.StatusBadRequest)

	expectStatus(t, ac.do(http.MethodPost, "/api/admin/users/"+itoa(alice.ID)+"/block", nil), http.StatusNoContent)
	expectStatus(t, userClient.do(http.MethodGet, "/api/auth/me", nil), http.StatusUnauthorized)
	blocked := h.client().login("alice", "password-1")
	expectStatus(t, blocked, http.StatusForbidden)
	if blocked.errorCode(t) != "account_blocked" {
		t.Fatalf("error %q", blocked.errorCode(t))
	}

	expectStatus(t, ac.do(http.MethodPost, "/api/admin/users/"+itoa(alice.ID)+"/unblock", nil), http.StatusNoContent)
	userClient.mustLogin("alice", "password-1")

	reset := ac.do(http.MethodPost, "/api/admin/users/"+itoa(alice.ID)+"/reset-password", nil)
	expectStatus(t, reset, http.StatusOK)
	var pw struct{ Password string }
	reset.json(t, &pw)
	expectStatus(t, userClient.do(http.MethodGet, "/api/auth/me", nil), http.StatusUnauthorized)
	c := h.client()
	expectStatus(t, c.login("alice", "password-1"), http.StatusUnauthorized)
	c.mustLogin("alice", pw.Password)
	expectStatus(t, c.do(http.MethodGet, "/api/projects", nil), http.StatusForbidden)

	expectStatus(t, ac.do(http.MethodPost, "/api/admin/users/999999/block", nil), http.StatusNotFound)
}

func TestNewUserGetsInbox(t *testing.T) {
	h := newHarness(t)
	h.createUser("alice", "password-1", store.RoleUser, false)
	c := h.client()
	c.mustLogin("alice", "password-1")
	var projects []store.Project
	r := c.do(http.MethodGet, "/api/projects", nil)
	expectStatus(t, r, http.StatusOK)
	r.json(t, &projects)
	if len(projects) != 1 {
		t.Fatalf("unexpected projects %s", r.body)
	}
	inbox := projects[0]
	if !inbox.IsInbox || inbox.Name != "Входящие" {
		t.Fatalf("unexpected inbox %+v", inbox)
	}
	expectStatus(t, c.do(http.MethodDelete, "/api/projects/"+itoa(inbox.ID), nil), http.StatusBadRequest)
}

func TestProfileUpdate(t *testing.T) {
	h := newHarness(t)
	h.createUser("alice", "password-1", store.RoleUser, false)
	c := h.client()
	c.mustLogin("alice", "password-1")

	expectStatus(t, c.do(http.MethodPatch, "/api/profile", map[string]string{"timezone": "Mars/Base"}), http.StatusBadRequest)
	expectStatus(t, c.do(http.MethodPatch, "/api/profile", map[string]string{"digest_time": "25:00"}), http.StatusBadRequest)
	r := c.do(http.MethodPatch, "/api/profile", map[string]any{"name": " Алиса ", "timezone": "Europe/Moscow", "digest_enabled": false, "digest_time": "9:30"})
	expectStatus(t, r, http.StatusOK)
	var me struct {
		Name          string `json:"name"`
		Timezone      string `json:"timezone"`
		DigestEnabled bool   `json:"digest_enabled"`
		DigestTime    string `json:"digest_time"`
	}
	r.json(t, &me)
	if me.Name != "Алиса" || me.Timezone != "Europe/Moscow" || me.DigestEnabled || me.DigestTime != "09:30" {
		t.Fatalf("unexpected profile %+v", me)
	}
}

func TestAppearance(t *testing.T) {
	h := newHarness(t)
	h.createUser("alice", "password-1", store.RoleUser, false)
	h.createUser("bob", "password-1", store.RoleUser, false)
	alice, bob := h.client(), h.client()
	alice.mustLogin("alice", "password-1")
	bob.mustLogin("bob", "password-1")

	appearance := func(c *client) map[string]string {
		t.Helper()
		r := c.do(http.MethodGet, "/api/auth/me", nil)
		expectStatus(t, r, http.StatusOK)
		var me struct {
			Theme    string `json:"theme"`
			Accent   string `json:"accent"`
			Font     string `json:"font"`
			TextSize string `json:"text_size"`
		}
		r.json(t, &me)
		return map[string]string{"theme": me.Theme, "accent": me.Accent, "font": me.Font, "text_size": me.TextSize}
	}
	defaults := map[string]string{"theme": "dark", "accent": "amber", "font": "inter", "text_size": "normal"}
	if got := appearance(alice); !maps.Equal(got, defaults) {
		t.Fatalf("defaults: %v", got)
	}

	want := maps.Clone(defaults)
	for field, values := range map[string][]string{
		"theme":     {"graphite", "board", "light", "dark"},
		"accent":    {"mint", "blue", "pink", "lime", "mono", "amber"},
		"font":      {"golos", "plex", "inter"},
		"text_size": {"large", "normal"},
	} {
		for _, value := range values {
			expectStatus(t, alice.do(http.MethodPatch, "/api/profile", map[string]string{field: value}), http.StatusOK)
			want[field] = value
			if got := appearance(alice); !maps.Equal(got, want) {
				t.Fatalf("%s=%s: got %v want %v", field, value, got, want)
			}
		}
		for _, value := range []string{"", "purple"} {
			r := alice.do(http.MethodPatch, "/api/profile", map[string]string{field: value})
			expectStatus(t, r, http.StatusBadRequest)
			if !strings.HasPrefix(r.message(t), "Неизвестн") {
				t.Fatalf("%s: unexpected message %q", field, r.message(t))
			}
		}
	}

	expectStatus(t, alice.do(http.MethodPatch, "/api/profile", map[string]string{"theme": "light", "accent": "mono"}), http.StatusOK)
	expectStatus(t, alice.do(http.MethodPatch, "/api/profile", map[string]string{"theme": "board", "font": "comic"}), http.StatusBadRequest)
	if got := appearance(alice); got["theme"] != "light" || got["accent"] != "mono" {
		t.Fatalf("rejected request must not change anything: %v", got)
	}
	if got := appearance(bob); !maps.Equal(got, defaults) {
		t.Fatalf("other user changed: %v", got)
	}
}

func TestForgotAndResetPassword(t *testing.T) {
	h := newHarness(t)
	alice := h.createUser("alice", "password-1", store.RoleUser, false)
	h.createUser("bob", "password-1", store.RoleUser, false)
	ctx := context.Background()

	linkCode := "link-code"
	if err := h.store.CreateCode(ctx, alice.ID, hashForTest(linkCode), store.CodeTelegramLink, h.clock.Now(), h.clock.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.LinkTelegramWithCode(ctx, hashForTest(linkCode), 555, nil, h.clock.Now()); err != nil {
		t.Fatal(err)
	}

	c := h.client()
	for _, login := range []string{"alice", "bob", "nobody"} {
		r := c.do(http.MethodPost, "/api/auth/forgot-password", map[string]string{"login": login})
		expectStatus(t, r, http.StatusOK)
		if !strings.Contains(r.message(t), "Если аккаунт существует") {
			t.Fatalf("unexpected message %s", r.body)
		}
	}

	var sent sentReset
	select {
	case sent = <-h.notifier.sent:
	case <-time.After(5 * time.Second):
		t.Fatal("reset link was not sent")
	}
	if sent.chatID != 555 || !strings.HasPrefix(sent.url, "https://task.example.com/reset-password?code=") {
		t.Fatalf("unexpected notification %+v", sent)
	}
	select {
	case extra := <-h.notifier.sent:
		t.Fatalf("unexpected extra notification %+v", extra)
	case <-time.After(300 * time.Millisecond):
	}

	parsed, _ := url.Parse(sent.url)
	code := parsed.Query().Get("code")

	session := h.client()
	session.mustLogin("alice", "password-1")

	expectStatus(t, c.do(http.MethodPost, "/api/auth/reset-password", map[string]string{"code": "bogus", "new_password": "password-2"}), http.StatusBadRequest)
	expectStatus(t, c.do(http.MethodPost, "/api/auth/reset-password", map[string]string{"code": code, "new_password": "short"}), http.StatusBadRequest)
	expectStatus(t, c.do(http.MethodPost, "/api/auth/reset-password", map[string]string{"code": code, "new_password": "password-2"}), http.StatusNoContent)
	expectStatus(t, c.do(http.MethodPost, "/api/auth/reset-password", map[string]string{"code": code, "new_password": "password-3"}), http.StatusBadRequest)

	expectStatus(t, session.do(http.MethodGet, "/api/auth/me", nil), http.StatusUnauthorized)
	c.mustLogin("alice", "password-2")
}

func TestTelegramLinkEndpoint(t *testing.T) {
	h := newHarness(t)
	h.createUser("alice", "password-1", store.RoleUser, false)
	c := h.client()
	c.mustLogin("alice", "password-1")

	r := c.do(http.MethodPost, "/api/telegram/link", nil)
	expectStatus(t, r, http.StatusOK)
	var out struct {
		URL       string    `json:"url"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	r.json(t, &out)
	if !strings.HasPrefix(out.URL, "https://t.me/test_bot?start=") {
		t.Fatalf("unexpected url %q", out.URL)
	}
	if !out.ExpiresAt.Equal(h.clock.Now().Add(15 * time.Minute)) {
		t.Fatalf("unexpected expiry %v", out.ExpiresAt)
	}
	code := strings.TrimPrefix(out.URL, "https://t.me/test_bot?start=")
	if len(code) > 64 {
		t.Fatalf("start payload too long: %d", len(code))
	}
	expectStatus(t, c.do(http.MethodDelete, "/api/telegram/link", nil), http.StatusNoContent)
}
