package bot

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

const MaxCallbackBytes = 64

const (
	ActNoop = "no"

	ActTodayDone     = "td"
	ActTodayMoveMenu = "tm"
	ActTodayMove     = "tp"
	ActTodayCalendar = "tc"
	ActTodayRefresh  = "tr"

	ActProjects     = "pl"
	ActProjectTasks = "pt"

	ActCardView        = "cv"
	ActCardDone        = "cd"
	ActCardMoveMenu    = "cm"
	ActCardMove        = "cp"
	ActCardCalendar    = "cc"
	ActCardRemindMenu  = "cr"
	ActCardRemindHours = "ch"
	ActCardRemindMins  = "ci"
	ActCardRemindSet   = "cs"

	ActNewConfirm  = "nc"
	ActNewProject  = "np"
	ActNewDueMenu  = "nb"
	ActNewDue      = "nd"
	ActNewCalendar = "nk"
	ActNewRemind   = "nr"
	ActNewHours    = "nh"
	ActNewMinutes  = "ni"
	ActCancel      = "x"

	ActReminderDone     = "rd"
	ActReminderHour     = "r1"
	ActReminderTomorrow = "rt"

	ActDigestToggle = "sd"
	ActDigestTime   = "st"

	ActAssignedStart = "aw"
	ActNewAssignee   = "ne"
)

type argKind int

const (
	argNone argKind = iota
	argMove
	argMonth
	argHour
	argClock
	argRemind
)

var actions = map[string]argKind{
	ActNoop: argNone,

	ActTodayDone:     argNone,
	ActTodayMoveMenu: argNone,
	ActTodayMove:     argMove,
	ActTodayCalendar: argMonth,
	ActTodayRefresh:  argNone,

	ActProjects:     argNone,
	ActProjectTasks: argNone,

	ActCardView:        argNone,
	ActCardDone:        argNone,
	ActCardMoveMenu:    argNone,
	ActCardMove:        argMove,
	ActCardCalendar:    argMonth,
	ActCardRemindMenu:  argNone,
	ActCardRemindHours: argNone,
	ActCardRemindMins:  argHour,
	ActCardRemindSet:   argClock,

	ActNewConfirm:  argNone,
	ActNewProject:  argNone,
	ActNewDueMenu:  argNone,
	ActNewDue:      argMove,
	ActNewCalendar: argMonth,
	ActNewRemind:   argRemind,
	ActNewHours:    argNone,
	ActNewMinutes:  argHour,
	ActCancel:      argNone,

	ActReminderDone:     argNone,
	ActReminderHour:     argNone,
	ActReminderTomorrow: argClock,

	ActDigestToggle: argNone,
	ActDigestTime:   argClock,

	ActAssignedStart: argNone,
	ActNewAssignee:   argNone,
}

const (
	MoveNone     = "n"
	MoveToday    = "0"
	MoveTomorrow = "t"
	MoveWeek     = "w"
)

var (
	datePattern  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	monthPattern = regexp.MustCompile(`^\d{4}-\d{2}$`)
	hourPattern  = regexp.MustCompile(`^([01]\d|2[0-3])$`)
	clockPattern = regexp.MustCompile(`^([01]\d|2[0-3])[0-5]\d$`)
)

var ErrBadCallback = errors.New("bad callback data")

type Callback struct {
	Action string
	ID     int64
	Arg    string
}

func (c Callback) Encode() string {
	var b strings.Builder
	b.WriteString(c.Action)
	b.WriteByte(':')
	b.WriteString(strconv.FormatInt(c.ID, 10))
	if c.Arg != "" {
		b.WriteByte(':')
		b.WriteString(c.Arg)
	}
	return b.String()
}

func cb(action string, id int64, arg ...string) string {
	c := Callback{Action: action, ID: id}
	if len(arg) > 0 {
		c.Arg = arg[0]
	}
	return c.Encode()
}

func ParseCallback(data string) (Callback, error) {
	if data == "" || len(data) > MaxCallbackBytes {
		return Callback{}, ErrBadCallback
	}
	parts := strings.SplitN(data, ":", 3)
	if len(parts) < 2 {
		return Callback{}, ErrBadCallback
	}
	kind, ok := actions[parts[0]]
	if !ok {
		return Callback{}, ErrBadCallback
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || id < 0 {
		return Callback{}, ErrBadCallback
	}
	c := Callback{Action: parts[0], ID: id}
	if len(parts) == 3 {
		c.Arg = parts[2]
	}
	if !validArg(kind, c.Arg) {
		return Callback{}, ErrBadCallback
	}
	return c, nil
}

func validArg(kind argKind, arg string) bool {
	switch kind {
	case argNone:
		return arg == ""
	case argMove:
		return arg == MoveNone || arg == MoveToday || arg == MoveTomorrow || arg == MoveWeek || datePattern.MatchString(arg)
	case argMonth:
		return monthPattern.MatchString(arg)
	case argHour:
		return hourPattern.MatchString(arg)
	case argClock:
		return clockPattern.MatchString(arg)
	case argRemind:
		return arg == MoveNone || clockPattern.MatchString(arg)
	}
	return false
}

func clockArg(arg string) (hour, minute int) {
	hour, _ = strconv.Atoi(arg[:2])
	minute, _ = strconv.Atoi(arg[2:])
	return hour, minute
}
