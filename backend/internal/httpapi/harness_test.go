package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/remembermewho/personal-task-tracker/backend/internal/auth"
	"github.com/remembermewho/personal-task-tracker/backend/internal/httpapi"
	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
	"github.com/remembermewho/personal-task-tracker/backend/internal/testdb"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func (c *fakeClock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

type sentReset struct {
	chatID int64
	url    string
}

type fakeNotifier struct {
	sent chan sentReset
}

func (n *fakeNotifier) SendPasswordReset(_ context.Context, chatID int64, url string) error {
	n.sent <- sentReset{chatID: chatID, url: url}
	return nil
}

type harness struct {
	t        *testing.T
	store    *store.Store
	clock    *fakeClock
	server   *httptest.Server
	notifier *fakeNotifier
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	st := store.New(testdb.New(t))
	clock := &fakeClock{now: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	hasher := auth.NewHasher([]byte("test-secret-test-secret-test-secret"))
	notifier := &fakeNotifier{sent: make(chan sentReset, 4)}
	api := httpapi.New(httpapi.Options{
		Store:           st,
		Sessions:        auth.NewSessions(st, hasher, false, clock.Now, log),
		Hasher:          hasher,
		Notifier:        notifier,
		AppURL:          "https://task.example.com",
		BotUsername:     "test_bot",
		DefaultTimezone: "Asia/Bishkek",
		Log:             log,
		Now:             clock.Now,
	})
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)
	return &harness{t: t, store: st, clock: clock, server: srv, notifier: notifier}
}

func (h *harness) createUser(login, password, role string, mustChange bool) store.User {
	h.t.Helper()
	hash, err := auth.HashPassword(password)
	if err != nil {
		h.t.Fatal(err)
	}
	u, err := h.store.CreateUser(context.Background(), store.NewUser{
		Login: login, Name: login, PasswordHash: hash, Role: role, MustChangePassword: mustChange, Timezone: "Asia/Bishkek",
	})
	if err != nil {
		h.t.Fatal(err)
	}
	return u
}

func (h *harness) setPlan(userID int64, plan string) {
	h.t.Helper()
	if _, err := h.store.SetPlan(context.Background(), userID, plan, nil); err != nil {
		h.t.Fatal(err)
	}
}

type client struct {
	h    *harness
	http *http.Client
}

func (h *harness) client() *client {
	jar, _ := cookiejar.New(nil)
	return &client{h: h, http: &http.Client{Jar: jar}}
}

type response struct {
	status int
	body   []byte
}

func (r response) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.body, v); err != nil {
		t.Fatalf("decode %s: %v", r.body, err)
	}
}

func (r response) errorCode(t *testing.T) string {
	t.Helper()
	var e struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	r.json(t, &e)
	return e.Error
}

func (r response) message(t *testing.T) string {
	t.Helper()
	var e struct {
		Message string `json:"message"`
	}
	r.json(t, &e)
	return e.Message
}

func (c *client) do(method, path string, body any) response {
	c.h.t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			c.h.t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	} else if method != http.MethodGet {
		reader = bytes.NewReader([]byte("{}"))
	}
	req, err := http.NewRequest(method, c.h.server.URL+path, reader)
	if err != nil {
		c.h.t.Fatal(err)
	}
	req.Header.Set("X-Requested-With", "fetch")
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		c.h.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return response{status: resp.StatusCode, body: data}
}

func (c *client) login(login, password string) response {
	c.h.t.Helper()
	return c.do(http.MethodPost, "/api/auth/login", map[string]string{"login": login, "password": password})
}

func (c *client) mustLogin(login, password string) {
	c.h.t.Helper()
	if r := c.login(login, password); r.status != http.StatusOK {
		c.h.t.Fatalf("login %s: %d %s", login, r.status, r.body)
	}
}

func expectStatus(t *testing.T, r response, want int) {
	t.Helper()
	if r.status != want {
		t.Fatalf("status %d, want %d: %s", r.status, want, r.body)
	}
}

func itoa(id int64) string {
	return strconv.FormatInt(id, 10)
}

func hashForTest(code string) string {
	return auth.NewHasher([]byte("test-secret-test-secret-test-secret")).Hash(code)
}
