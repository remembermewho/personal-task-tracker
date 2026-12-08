package plans

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	Basic     = "basic"
	Plus      = "plus"
	Unlimited = "unlimited"

	LimitProjects       = "projects"
	LimitSharedProjects = "shared_projects"
	LimitMembers        = "members"
	LimitOpenTasks      = "open_tasks"

	WarnBefore = 3 * 24 * time.Hour
)

type Limits struct {
	Projects       int
	SharedProjects int
	Members        int
	OpenTasks      int
}

var table = map[string]Limits{
	Basic:     {Projects: 5, SharedProjects: 1, Members: 3, OpenTasks: 200},
	Plus:      {Projects: 30, SharedProjects: 5, Members: 10, OpenTasks: 3000},
	Unlimited: {Members: 20},
}

var order = []string{Basic, Plus, Unlimited}

var names = map[string]string{
	Basic:     "Базовый",
	Plus:      "Плюс",
	Unlimited: "Без ограничений",
}

func Valid(plan string) bool {
	_, ok := table[plan]
	return ok
}

func Name(plan string) string {
	if name, ok := names[plan]; ok {
		return name
	}
	return names[Basic]
}

func Effective(plan string, admin bool) string {
	if admin {
		return Unlimited
	}
	if !Valid(plan) {
		return Basic
	}
	return plan
}

func For(plan string) Limits {
	if l, ok := table[plan]; ok {
		return l
	}
	return table[Basic]
}

func (l Limits) Max(kind string) int {
	switch kind {
	case LimitProjects:
		return l.Projects
	case LimitSharedProjects:
		return l.SharedProjects
	case LimitMembers:
		return l.Members
	case LimitOpenTasks:
		return l.OpenTasks
	}
	return 0
}

func (l Limits) Allows(kind string, used int) bool {
	max := l.Max(kind)
	return max == 0 || used < max
}

func optional(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}

func (l Limits) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]*int{
		LimitProjects:       optional(l.Projects),
		LimitSharedProjects: optional(l.SharedProjects),
		LimitMembers:        optional(l.Members),
		LimitOpenTasks:      optional(l.OpenTasks),
	})
}

type Info struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Limits Limits `json:"limits"`
}

func All() []Info {
	out := make([]Info, 0, len(order))
	for _, id := range order {
		out = append(out, Info{ID: id, Name: names[id], Limits: table[id]})
	}
	return out
}

func plural(n int, one, few, many string) string {
	mod10, mod100 := n%10, n%100
	switch {
	case mod10 == 1 && mod100 != 11:
		return one
	case mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14):
		return few
	default:
		return many
	}
}

func Number(n int) string {
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteRune(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func Message(kind, plan string, max int, joining bool) string {
	n := Number(max)
	head := fmt.Sprintf("Достигнут лимит уровня «%s»: ", Name(plan))
	switch kind {
	case LimitProjects:
		return head + n + " " + plural(max, "активный проект", "активных проекта", "активных проектов") + ". Заархивируйте ненужные или напишите администратору"
	case LimitSharedProjects:
		return head + n + " " + plural(max, "общий проект", "общих проекта", "общих проектов") + ". Заархивируйте ненужные или напишите администратору"
	case LimitOpenTasks:
		return head + n + " " + plural(max, "открытая задача", "открытые задачи", "открытых задач") + ". Завершите или удалите часть задач или напишите администратору"
	case LimitMembers:
		if joining {
			return "В проекте нет свободных мест, обратитесь к владельцу"
		}
		return "В проекте уже " + n + " " + plural(max, "участник", "участника", "участников") + " — это лимит уровня владельца"
	}
	return head + n
}

func ExpiryFromDate(date string, loc *time.Location) (time.Time, error) {
	day, err := time.ParseInLocation(time.DateOnly, date, loc)
	if err != nil {
		return time.Time{}, err
	}
	return time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, loc).UTC(), nil
}

func UntilDate(expires time.Time, loc *time.Location) string {
	return expires.Add(-time.Nanosecond).In(loc).Format(time.DateOnly)
}

func HumanDate(date string) string {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	return d.Format("02.01.2006")
}
