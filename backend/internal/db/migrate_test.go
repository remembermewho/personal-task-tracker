package db_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/remembermewho/personal-task-tracker/backend/internal/db"
	"github.com/remembermewho/personal-task-tracker/backend/migrations"
)

func TestPlansMigration(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	schema := "test_" + hex.EncodeToString(suffix)
	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	separator := "?"
	if strings.Contains(url, "?") {
		separator = "&"
	}
	pool, err := db.Connect(ctx, url+separator+"search_path="+schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		_ = admin.Close(context.Background())
	})

	sqlDB := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { _ = sqlDB.Close() })
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 4); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO users (login, password_hash, role, plan) VALUES
			('boss', 'x', 'admin', 'free'),
			('friend', 'x', 'user', 'free'),
			('other', 'x', 'user', 'free')`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 5); err != nil {
		t.Fatal(err)
	}

	rows, err := pool.Query(ctx, `SELECT login, plan, plan_expires_at IS NULL, plan_warned_at IS NULL FROM users ORDER BY login`)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		login, plan         string
		noExpiry, notWarned bool
	}
	got, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var v row
		err := r.Scan(&v.login, &v.plan, &v.noExpiry, &v.notWarned)
		return v, err
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"boss": "unlimited", "friend": "plus", "other": "plus"}
	for _, r := range got {
		if r.plan != want[r.login] || !r.noExpiry || !r.notWarned {
			t.Errorf("%s: plan %s, no expiry %v, not warned %v", r.login, r.plan, r.noExpiry, r.notWarned)
		}
	}

	var fresh string
	if err := pool.QueryRow(ctx, `INSERT INTO users (login, password_hash) VALUES ('newbie', 'x') RETURNING plan`).Scan(&fresh); err != nil {
		t.Fatal(err)
	}
	if fresh != "basic" {
		t.Fatalf("new users must default to basic, got %s", fresh)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET plan = 'free' WHERE login = 'newbie'`); err == nil {
		t.Fatal("unknown plan must be rejected")
	}

	if _, err := provider.DownTo(ctx, 4); err != nil {
		t.Fatalf("down migration: %v", err)
	}
}
