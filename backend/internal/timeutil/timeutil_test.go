package timeutil

import (
	"testing"
	"time"
)

func TestTodayAcrossTimezones(t *testing.T) {
	now := time.Date(2026, 12, 1, 19, 30, 0, 0, time.UTC)
	if got := Today(Location("Asia/Bishkek"), now); got != "2026-12-02" {
		t.Fatalf("Bishkek: %s", got)
	}
	if got := Today(time.UTC, now); got != "2026-12-01" {
		t.Fatalf("UTC: %s", got)
	}
	if got := Today(Location("America/New_York"), time.Date(2026, 12, 2, 3, 0, 0, 0, time.UTC)); got != "2026-12-01" {
		t.Fatalf("New York: %s", got)
	}
}

func TestReminderTime(t *testing.T) {
	loc := Location("Asia/Bishkek")
	now := time.Date(2026, 12, 1, 4, 0, 0, 0, time.UTC)
	date := func(s string) *string { return &s }

	cases := []struct {
		name string
		due  *string
		h, m int
		want time.Time
	}{
		{"no due, later today", nil, 19, 0, time.Date(2026, 12, 1, 13, 0, 0, 0, time.UTC)},
		{"no due, time passed", nil, 9, 0, time.Date(2026, 12, 2, 3, 0, 0, 0, time.UTC)},
		{"future due", date("2026-12-05"), 9, 0, time.Date(2026, 12, 5, 3, 0, 0, 0, time.UTC)},
		{"overdue uses today", date("2026-11-20"), 13, 0, time.Date(2026, 12, 1, 7, 0, 0, 0, time.UTC)},
		{"due today time passed", date("2026-12-01"), 9, 0, time.Date(2026, 12, 2, 3, 0, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		got := ReminderTime(loc, now, c.due, c.h, c.m)
		if !got.Equal(c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestParseLocalDateTime(t *testing.T) {
	loc := Location("Asia/Bishkek")
	got, err := ParseLocalDateTime(loc, "2026-12-02T09:30")
	if err != nil || !got.Equal(time.Date(2026, 12, 2, 3, 30, 0, 0, time.UTC)) {
		t.Fatalf("local: %v %v", got, err)
	}
	got, err = ParseLocalDateTime(loc, "2026-12-02T09:30:00Z")
	if err != nil || !got.Equal(time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC)) {
		t.Fatalf("rfc3339: %v %v", got, err)
	}
	if _, err := ParseLocalDateTime(loc, "2026-13-02T09:30"); err == nil {
		t.Fatal("expected error")
	}
}

func TestHelpers(t *testing.T) {
	if AddDays("2026-12-31", 1) != "2027-01-01" {
		t.Fatal("AddDays across year")
	}
	if !ValidTimezone("Europe/Moscow") || ValidTimezone("Mars/Base") || ValidTimezone("") || ValidTimezone("Local") {
		t.Fatal("ValidTimezone")
	}
	if h, m, err := ParseClock("7:05"); err != nil || h != 7 || m != 5 {
		t.Fatalf("ParseClock: %d %d %v", h, m, err)
	}
	if ValidClock("24:00") {
		t.Fatal("24:00 must be invalid")
	}
}
