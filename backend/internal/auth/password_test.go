package auth

import (
	"strings"
	"testing"
	"time"
)

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(hash, "correct horse") {
		t.Fatal("expected password to match")
	}
	if CheckPassword(hash, "wrong horse") {
		t.Fatal("expected wrong password to fail")
	}
}

func TestValidatePassword(t *testing.T) {
	if err := ValidatePassword("short"); err != ErrPasswordTooShort {
		t.Fatalf("got %v, want ErrPasswordTooShort", err)
	}
	if err := ValidatePassword("пароль12"); err != nil {
		t.Fatalf("8 cyrillic characters should be valid, got %v", err)
	}
	if err := ValidatePassword(strings.Repeat("a", 73)); err != ErrPasswordTooLong {
		t.Fatalf("got %v, want ErrPasswordTooLong", err)
	}
}

func TestGenerateTempPassword(t *testing.T) {
	seen := map[string]bool{}
	for range 50 {
		p, err := GenerateTempPassword()
		if err != nil {
			t.Fatal(err)
		}
		if len(p) != 12 {
			t.Fatalf("length %d, want 12", len(p))
		}
		if strings.ContainsAny(p, "0O1lI") {
			t.Fatalf("password %q contains ambiguous characters", p)
		}
		seen[p] = true
	}
	if len(seen) < 50 {
		t.Fatal("temporary passwords repeat")
	}
}

func TestLockoutAfterFiveFailures(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	count := 0
	var lockedUntil *time.Time
	for i := 1; i <= 4; i++ {
		count, lockedUntil = RegisterFailure(count, now)
		if lockedUntil != nil {
			t.Fatalf("locked after %d failures", i)
		}
		if count != i {
			t.Fatalf("count %d, want %d", count, i)
		}
	}
	count, lockedUntil = RegisterFailure(count, now)
	if lockedUntil == nil {
		t.Fatal("expected lock on 5th failure")
	}
	if count != 0 {
		t.Fatalf("counter should reset after lock, got %d", count)
	}
	if !lockedUntil.Equal(now.Add(5 * time.Minute)) {
		t.Fatalf("locked until %v", lockedUntil)
	}

	if locked, remaining := IsLocked(lockedUntil, now.Add(4*time.Minute)); !locked || remaining != time.Minute {
		t.Fatalf("expected lock with 1m remaining, got %v %v", locked, remaining)
	}
	if locked, _ := IsLocked(lockedUntil, now.Add(5*time.Minute)); locked {
		t.Fatal("lock should expire after 5 minutes")
	}
	if locked, _ := IsLocked(nil, now); locked {
		t.Fatal("nil lock must not be locked")
	}
}

func TestTokenAndHasher(t *testing.T) {
	a, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewToken()
	if a == b || len(a) != 43 {
		t.Fatalf("unexpected tokens %q %q", a, b)
	}
	h1 := NewHasher([]byte("secret-one-secret-one-secret-one!"))
	h2 := NewHasher([]byte("secret-two-secret-two-secret-two!"))
	if h1.Hash(a) != h1.Hash(a) {
		t.Fatal("hash is not deterministic")
	}
	if h1.Hash(a) == h2.Hash(a) {
		t.Fatal("hash must depend on the secret")
	}
	if h1.Hash(a) == a {
		t.Fatal("hash must not equal the token")
	}
}

func TestIPLimiter(t *testing.T) {
	l := NewIPLimiter(3, time.Minute)
	now := time.Now()
	for i := range 3 {
		if !l.Allow("1.1.1.1", now) {
			t.Fatalf("attempt %d should pass", i+1)
		}
	}
	if l.Allow("1.1.1.1", now) {
		t.Fatal("4th attempt should be limited")
	}
	if !l.Allow("2.2.2.2", now) {
		t.Fatal("other IP should pass")
	}
	if !l.Allow("1.1.1.1", now.Add(time.Minute)) {
		t.Fatal("window should reset")
	}
}
