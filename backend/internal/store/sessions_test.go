package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
	"github.com/remembermewho/personal-task-tracker/backend/internal/testdb"
)

func exists(t *testing.T, pool *pgxpool.Pool, table, hash string) bool {
	t.Helper()
	column := map[string]string{"sessions": "token_hash", "one_time_codes": "code_hash"}[table]
	var found bool
	err := pool.QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM `+table+` WHERE `+column+` = $1)`, hash).Scan(&found)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestDeleteExpired(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	st := store.New(pool)
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	alice := newUser(t, st, "alice")
	bob := newUser(t, st, "bob")
	carol := newUser(t, st, "carol")

	sessions := []struct {
		hash    string
		expires time.Time
		keep    bool
	}{
		{"expired-long-ago", now.Add(-30 * 24 * time.Hour), false},
		{"expired-just-now", now.Add(-time.Second), false},
		{"expires-exactly-now", now, false},
		{"alive-second", now.Add(time.Second), true},
		{"alive-month", now.Add(30 * 24 * time.Hour), true},
	}
	for _, s := range sessions {
		if _, err := st.CreateSession(ctx, alice.ID, s.hash, "test", "127.0.0.1", now.Add(-time.Hour), s.expires); err != nil {
			t.Fatal(err)
		}
	}

	codes := []struct {
		user    int64
		kind    string
		hash    string
		expires time.Time
		keep    bool
	}{
		{alice.ID, store.CodeTelegramLink, "code-expired-two-days", now.Add(-48 * time.Hour), false},
		{alice.ID, store.CodePasswordReset, "code-expired-exactly-a-day", now.Add(-24 * time.Hour), false},
		{bob.ID, store.CodeTelegramLink, "code-expired-an-hour", now.Add(-time.Hour), true},
		{carol.ID, store.CodePasswordReset, "code-alive", now.Add(15 * time.Minute), true},
	}
	for _, c := range codes {
		if err := st.CreateCode(ctx, c.user, c.hash, c.kind, now.Add(-72*time.Hour), c.expires); err != nil {
			t.Fatal(err)
		}
	}

	if err := st.DeleteExpired(ctx, now); err != nil {
		t.Fatalf("delete expired: %v", err)
	}

	for _, s := range sessions {
		if got := exists(t, pool, "sessions", s.hash); got != s.keep {
			t.Errorf("session %s: exists=%v, want %v", s.hash, got, s.keep)
		}
	}
	for _, c := range codes {
		if got := exists(t, pool, "one_time_codes", c.hash); got != c.keep {
			t.Errorf("code %s: exists=%v, want %v", c.hash, got, c.keep)
		}
	}

	if _, _, err := st.SessionWithUser(ctx, "alive-month", now); err != nil {
		t.Fatalf("live session must still work: %v", err)
	}
	if err := st.DeleteExpired(ctx, now); err != nil {
		t.Fatalf("second run must be a no-op: %v", err)
	}
}
