package export

import (
	"bytes"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"

	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
	"github.com/remembermewho/personal-task-tracker/backend/internal/timeutil"
)

const (
	ContentType  = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	AllSheet     = "Все задачи"
	EmptyRow     = "Задач нет"
	maxSheetName = 31
	maxWidth     = 60
	minWidth     = 8
)

var Columns = []string{"Проект", "Задача", "Описание", "Статус", "Приоритет", "Срок", "Исполнитель", "Создал", "Создана", "Выполнена"}

var (
	statusNames   = map[string]string{store.StatusTodo: "Сделать", store.StatusInProgress: "В работе", store.StatusDone: "Готово"}
	priorityNames = map[string]string{store.PriorityLow: "Низкий", store.PriorityMedium: "Средний", store.PriorityHigh: "Высокий"}
)

type styles struct {
	header, text, wrap, date, overdue, stamp int
}

func newStyles(f *excelize.File) (styles, error) {
	var s styles
	var err error
	dateFmt, stampFmt := "dd.mm.yyyy", "dd.mm.yyyy hh:mm"
	top := &excelize.Alignment{Vertical: "top"}
	defs := []struct {
		dst   *int
		style *excelize.Style
	}{
		{&s.header, &excelize.Style{
			Font:      &excelize.Font{Bold: true},
			Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"D9D9D9"}},
			Alignment: &excelize.Alignment{Vertical: "center"},
		}},
		{&s.text, &excelize.Style{Alignment: top}},
		{&s.wrap, &excelize.Style{Alignment: &excelize.Alignment{Vertical: "top", WrapText: true}}},
		{&s.date, &excelize.Style{CustomNumFmt: &dateFmt, Alignment: top}},
		{&s.overdue, &excelize.Style{CustomNumFmt: &dateFmt, Alignment: top, Font: &excelize.Font{Color: "C00000"}}},
		{&s.stamp, &excelize.Style{CustomNumFmt: &stampFmt, Alignment: top}},
	}
	for _, d := range defs {
		if *d.dst, err = f.NewStyle(d.style); err != nil {
			return s, err
		}
	}
	return s, nil
}

func wallClock(t time.Time, loc *time.Location) time.Time {
	l := t.In(loc)
	return time.Date(l.Year(), l.Month(), l.Day(), l.Hour(), l.Minute(), 0, 0, time.UTC)
}

func Build(sheets []store.ProjectTasks, withAll bool, timezone string, now time.Time) (*bytes.Buffer, error) {
	f := excelize.NewFile()
	defer f.Close()
	st, err := newStyles(f)
	if err != nil {
		return nil, err
	}
	loc := timeutil.Location(timezone)
	today := timeutil.Today(loc, now)
	names := newNamer()

	first := true
	add := func(title string, tasks []store.Task) error {
		name := names.unique(title)
		if first {
			if err := f.SetSheetName("Sheet1", name); err != nil {
				return err
			}
			first = false
		} else if _, err := f.NewSheet(name); err != nil {
			return err
		}
		return writeSheet(f, name, tasks, st, loc, today)
	}

	if withAll {
		var all []store.Task
		for _, s := range sheets {
			all = append(all, s.Tasks...)
		}
		if err := add(AllSheet, all); err != nil {
			return nil, err
		}
	}
	for _, s := range sheets {
		if err := add(s.Project.Name, s.Tasks); err != nil {
			return nil, err
		}
	}
	f.SetActiveSheet(0)
	return f.WriteToBuffer()
}

func writeSheet(f *excelize.File, sheet string, tasks []store.Task, st styles, loc *time.Location, today string) error {
	widths := make([]int, len(Columns))
	for i, title := range Columns {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		if err := f.SetCellStr(sheet, cell, title); err != nil {
			return err
		}
		widths[i] = utf8.RuneCountInString(title) + 4
	}
	last, _ := excelize.CoordinatesToCellName(len(Columns), 1)
	if err := f.SetCellStyle(sheet, "A1", last, st.header); err != nil {
		return err
	}

	text := func(col, row int, value string, style int) error {
		cell, _ := excelize.CoordinatesToCellName(col, row)
		if err := f.SetCellStr(sheet, cell, value); err != nil {
			return err
		}
		longest := 0
		for _, line := range strings.Split(value, "\n") {
			longest = max(longest, utf8.RuneCountInString(line))
		}
		widths[col-1] = max(widths[col-1], longest+2)
		return f.SetCellStyle(sheet, cell, cell, style)
	}
	stamp := func(col, row int, value time.Time, style int, width int) error {
		cell, _ := excelize.CoordinatesToCellName(col, row)
		if err := f.SetCellValue(sheet, cell, value); err != nil {
			return err
		}
		widths[col-1] = max(widths[col-1], width)
		return f.SetCellStyle(sheet, cell, cell, style)
	}

	if len(tasks) == 0 {
		if err := text(1, 2, EmptyRow, st.text); err != nil {
			return err
		}
	}
	for i, t := range tasks {
		row := i + 2
		values := []string{t.ProjectName, t.Title, t.Description, statusNames[t.Status], priorityNames[t.Priority]}
		for col, v := range values {
			style := st.text
			if col == 2 {
				style = st.wrap
			}
			if err := text(col+1, row, v, style); err != nil {
				return err
			}
		}
		if t.DueDate != nil {
			if due, err := time.Parse(time.DateOnly, *t.DueDate); err == nil {
				style := st.date
				if t.Status != store.StatusDone && *t.DueDate < today {
					style = st.overdue
				}
				if err := stamp(6, row, due, style, 12); err != nil {
					return err
				}
			}
		}
		if t.ProjectShared {
			if t.AssigneeName != nil {
				if err := text(7, row, *t.AssigneeName, st.text); err != nil {
					return err
				}
			}
			if t.CreatedByName != nil {
				if err := text(8, row, *t.CreatedByName, st.text); err != nil {
					return err
				}
			}
		}
		if err := stamp(9, row, wallClock(t.CreatedAt, loc), st.stamp, 18); err != nil {
			return err
		}
		if t.CompletedAt != nil {
			if err := stamp(10, row, wallClock(*t.CompletedAt, loc), st.stamp, 18); err != nil {
				return err
			}
		}
	}

	for i, w := range widths {
		col, _ := excelize.ColumnNumberToName(i + 1)
		if err := f.SetColWidth(sheet, col, col, float64(min(max(w, minWidth), maxWidth))); err != nil {
			return err
		}
	}
	rows := max(len(tasks), 1) + 1
	end, _ := excelize.CoordinatesToCellName(len(Columns), rows)
	if err := f.AutoFilter(sheet, "A1:"+end, nil); err != nil {
		return err
	}
	return f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
}

type namer struct {
	used map[string]bool
}

func newNamer() *namer {
	return &namer{used: map[string]bool{}}
}

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n]))
}

func SanitizeSheetName(name string) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]:*?/\`, r) || unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	name = strings.Trim(strings.Join(strings.Fields(name), " "), "'")
	name = cut(strings.TrimSpace(name), maxSheetName)
	if name == "" {
		return "Проект"
	}
	return name
}

func (n *namer) unique(title string) string {
	base := SanitizeSheetName(title)
	name := base
	for i := 2; n.used[strings.ToLower(name)]; i++ {
		suffix := fmt.Sprintf(" (%d)", i)
		name = cut(base, maxSheetName-utf8.RuneCountInString(suffix)) + suffix
	}
	n.used[strings.ToLower(name)] = true
	return name
}

var translit = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e", 'ж': "zh", 'з': "z", 'и': "i", 'й': "y",
	'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ф': "f",
	'х': "h", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "sch", 'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",
	'ң': "n", 'ө': "o", 'ү': "u",
}

func cleanFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, r) || unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	name = strings.Join(strings.Fields(name), " ")
	name = cut(name, 60)
	if name == "" {
		return "project"
	}
	return name
}

func asciiName(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.'):
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		default:
			if t, ok := translit[r]; ok {
				b.WriteString(t)
			} else if r >= utf8.RuneSelf {
				b.WriteRune('_')
			}
		}
	}
	out := strings.Trim(b.String(), "-_.")
	if out == "" {
		return "project"
	}
	return out
}

func FileNames(projectName string, all bool, date string) (utf8Name, ascii string) {
	if all {
		name := "tasks-all-" + date + ".xlsx"
		return name, name
	}
	clean := cleanFileName(projectName)
	return "tasks-" + clean + "-" + date + ".xlsx", "tasks-" + asciiName(clean) + "-" + date + ".xlsx"
}

func encodeRFC5987(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if c < utf8.RuneSelf && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("!#$&+-.^_`|~", c) >= 0) {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func ContentDisposition(utf8Name, ascii string) string {
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, ascii, encodeRFC5987(utf8Name))
}
