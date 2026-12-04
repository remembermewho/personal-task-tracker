package bot

import (
	"math"
	"testing"
)

func TestCallbackRoundTrip(t *testing.T) {
	cases := []Callback{
		{Action: ActTodayDone, ID: 123},
		{Action: ActTodayMove, ID: 123, Arg: MoveTomorrow},
		{Action: ActTodayMove, ID: 5, Arg: "2026-12-31"},
		{Action: ActCardCalendar, ID: 42, Arg: "2027-01"},
		{Action: ActCardRemindMins, ID: 42, Arg: "06"},
		{Action: ActCardRemindSet, ID: 42, Arg: "1945"},
		{Action: ActNewRemind, ID: 0, Arg: MoveNone},
		{Action: ActNewRemind, ID: 0, Arg: "0900"},
		{Action: ActReminderTomorrow, ID: 9, Arg: "2330"},
		{Action: ActDigestTime, ID: 0, Arg: "0600"},
		{Action: ActCancel, ID: 0},
	}
	for _, want := range cases {
		data := want.Encode()
		got, err := ParseCallback(data)
		if err != nil {
			t.Fatalf("%q: %v", data, err)
		}
		if got != want {
			t.Fatalf("%q: got %+v want %+v", data, got, want)
		}
	}
}

func TestCallbackRejectsGarbage(t *testing.T) {
	bad := []string{
		"",
		"td",
		"td:",
		"td:abc",
		"td:-1",
		"zz:1",
		"td:1:extra",
		"tp:1",
		"tp:1:yesterday",
		"tp:1:2026-1-1",
		"cc:1:2026-12-01",
		"ci:1:24",
		"cs:1:2460",
		"cs:1:9:00",
		"nr:0:later",
		"td:1" + string(make([]byte, 70)),
	}
	for _, data := range bad {
		if _, err := ParseCallback(data); err == nil {
			t.Errorf("%q should be rejected", data)
		}
	}
}

func TestAllCallbacksFitTelegramLimit(t *testing.T) {
	maxID := int64(math.MaxInt64)
	longestArg := map[argKind]string{
		argNone:   "",
		argMove:   "2026-12-31",
		argMonth:  "2026-12",
		argHour:   "23",
		argClock:  "2359",
		argRemind: "2359",
	}
	for action, kind := range actions {
		data := Callback{Action: action, ID: maxID, Arg: longestArg[kind]}.Encode()
		if len(data) > MaxCallbackBytes {
			t.Errorf("%s: %d bytes > %d", action, len(data), MaxCallbackBytes)
		}
		if _, err := ParseCallback(data); err != nil {
			t.Errorf("%s: %q does not parse: %v", action, data, err)
		}
	}
}

func TestClockArg(t *testing.T) {
	h, m := clockArg("0745")
	if h != 7 || m != 45 {
		t.Fatalf("got %d:%d", h, m)
	}
}
