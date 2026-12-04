package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
	"github.com/remembermewho/personal-task-tracker/backend/internal/testdb"
)

func newUser(t *testing.T, st *store.Store, login string) store.User {
	t.Helper()
	u, err := st.CreateUser(context.Background(), store.NewUser{
		Login: login, Name: login, PasswordHash: "x", Role: store.RoleUser, Timezone: "Asia/Bishkek",
	})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestOneTimeCodes(t *testing.T) {
	ctx := context.Background()
	st := store.New(testdb.New(t))
	u := newUser(t, st, "alice")
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	if err := st.CreateCode(ctx, u.ID, "hash-1", store.CodeTelegramLink, now, now.Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}

	t.Run("wrong kind", func(t *testing.T) {
		_, err := st.ConsumeCode(ctx, "hash-1", store.CodePasswordReset, now)
		if !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("got %v, want ErrNotFound", err)
		}
	})

	t.Run("expired", func(t *testing.T) {
		_, err := st.ConsumeCode(ctx, "hash-1", store.CodeTelegramLink, now.Add(15*time.Minute))
		if !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("got %v, want ErrNotFound", err)
		}
	})

	t.Run("used once", func(t *testing.T) {
		userID, err := st.ConsumeCode(ctx, "hash-1", store.CodeTelegramLink, now.Add(time.Minute))
		if err != nil || userID != u.ID {
			t.Fatalf("first use: %v %d", err, userID)
		}
		_, err = st.ConsumeCode(ctx, "hash-1", store.CodeTelegramLink, now.Add(2*time.Minute))
		if !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("reuse: got %v, want ErrNotFound", err)
		}
	})

	t.Run("new code cancels previous unused", func(t *testing.T) {
		if err := st.CreateCode(ctx, u.ID, "hash-2", store.CodeTelegramLink, now, now.Add(15*time.Minute)); err != nil {
			t.Fatal(err)
		}
		if err := st.CreateCode(ctx, u.ID, "hash-3", store.CodeTelegramLink, now, now.Add(15*time.Minute)); err != nil {
			t.Fatal(err)
		}
		if _, err := st.ConsumeCode(ctx, "hash-2", store.CodeTelegramLink, now); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("old code: got %v, want ErrNotFound", err)
		}
		if _, err := st.ConsumeCode(ctx, "hash-3", store.CodeTelegramLink, now); err != nil {
			t.Fatalf("new code: %v", err)
		}
	})
}

func TestLinkTelegramWithCode(t *testing.T) {
	ctx := context.Background()
	st := store.New(testdb.New(t))
	alice := newUser(t, st, "alice")
	bob := newUser(t, st, "bob")
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	username := "alice_tg"

	if err := st.CreateCode(ctx, alice.ID, "a-code", store.CodeTelegramLink, now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	linked, err := st.LinkTelegramWithCode(ctx, "a-code", 1001, &username, now)
	if err != nil || linked.ID != alice.ID {
		t.Fatalf("link alice: %v", err)
	}

	if err := st.CreateCode(ctx, bob.ID, "b-code", store.CodeTelegramLink, now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LinkTelegramWithCode(ctx, "b-code", 1001, nil, now); !errors.Is(err, store.ErrChatLinkedElsewhere) {
		t.Fatalf("got %v, want ErrChatLinkedElsewhere", err)
	}
	if _, err := st.LinkTelegramWithCode(ctx, "b-code", 2002, nil, now); err != nil {
		t.Fatalf("bob code must stay usable after refusal: %v", err)
	}

	u, err := st.UserByChatID(ctx, 1001)
	if err != nil || u.ID != alice.ID {
		t.Fatalf("user by chat: %v", err)
	}
}
