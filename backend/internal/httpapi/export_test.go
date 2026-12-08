package httpapi_test

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/remembermewho/personal-task-tracker/backend/internal/export"
)

type download struct {
	status      int
	contentType string
	filename    string
	file        *excelize.File
	body        []byte
}

func (c *client) download(t *testing.T, path string) download {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, c.h.server.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	d := download{status: resp.StatusCode, contentType: resp.Header.Get("Content-Type"), body: body}
	disposition := resp.Header.Get("Content-Disposition")
	if i := strings.Index(disposition, "filename*=UTF-8''"); i >= 0 {
		d.filename, _ = url.PathUnescape(disposition[i+len("filename*=UTF-8''"):])
	}
	if resp.StatusCode == http.StatusOK {
		f, err := excelize.OpenReader(bytes.NewReader(body))
		if err != nil {
			t.Fatalf("open xlsx: %v", err)
		}
		t.Cleanup(func() { _ = f.Close() })
		d.file = f
	}
	return d
}

func rowsOf(t *testing.T, f *excelize.File, sheet string) [][]string {
	t.Helper()
	rows, err := f.GetRows(sheet)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func cell(t *testing.T, f *excelize.File, sheet, ref string, raw bool) string {
	t.Helper()
	v, err := f.GetCellValue(sheet, ref, excelize.Options{RawCellValue: raw})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestExport(t *testing.T) {
	tm := newTeam(t)
	game := createProject(t, tm.alice, "Игра", true)
	addMember(t, tm.alice, game.ID, "bob")
	personal := createProject(t, tm.alice, "Личное: [план]", false)
	old := createProject(t, tm.alice, "Старое", false)
	twin := createProject(t, tm.alice, "игра", false)

	createTask(t, tm.alice, game.ID, map[string]any{"title": "Меню", "status": "in_progress", "due_date": "2026-11-28", "assignee_id": tm.id("bob"), "description": "Первая строка\nвторая строка"})
	createTask(t, tm.alice, game.ID, map[string]any{"title": "Готовая", "status": "done", "due_date": "2026-11-20"})
	createTask(t, tm.alice, game.ID, map[string]any{"title": "=1+1", "description": "@SUM(A1:A2)"})
	createTask(t, tm.bob, game.ID, map[string]any{"title": "От Боба", "due_date": "2026-12-03"})
	createTask(t, tm.alice, personal.ID, map[string]any{"title": "Личная", "due_date": "2026-11-30"})
	createTask(t, tm.alice, old.ID, map[string]any{"title": "Из архива"})
	createTask(t, tm.alice, twin.ID, map[string]any{"title": "Двойник"})
	expectStatus(t, tm.alice.do(http.MethodPatch, "/api/projects/"+itoa(old.ID), map[string]any{"archived": true}), http.StatusOK)

	expectStatus(t, tm.carol.do(http.MethodGet, "/api/export/projects/"+itoa(game.ID), nil), http.StatusNotFound)
	expectStatus(t, tm.carol.do(http.MethodGet, "/api/export/projects/"+itoa(personal.ID), nil), http.StatusNotFound)
	expectStatus(t, tm.bob.do(http.MethodGet, "/api/export/projects/"+itoa(personal.ID), nil), http.StatusNotFound)

	d := tm.bob.download(t, "/api/export/projects/"+itoa(game.ID))
	if d.status != http.StatusOK || d.contentType != export.ContentType {
		t.Fatalf("project export: %d %s %s", d.status, d.contentType, d.body)
	}
	if d.filename != "tasks-Игра-2026-12-01.xlsx" {
		t.Fatalf("filename %q", d.filename)
	}
	f := d.file
	if got := f.GetSheetList(); !reflect.DeepEqual(got, []string{"Игра"}) {
		t.Fatalf("sheets %v", got)
	}
	rows := rowsOf(t, f, "Игра")
	if !reflect.DeepEqual(rows[0], export.Columns) {
		t.Fatalf("header %v", rows[0])
	}
	var titles []string
	for _, r := range rows[1:] {
		titles = append(titles, r[1])
	}
	if strings.Join(titles, "|") != "Меню|От Боба|=1+1|Готовая" {
		t.Fatalf("order %v", titles)
	}
	if rows[1][3] != "В работе" || rows[1][4] != "Средний" || rows[1][6] != "bob" || rows[1][7] != "alice" || rows[2][7] != "bob" {
		t.Fatalf("row values %v / %v", rows[1], rows[2])
	}

	for _, ref := range []string{"B4", "C4"} {
		formula, err := f.GetCellFormula("Игра", ref)
		if err != nil || formula != "" {
			t.Fatalf("%s must not be a formula: %q %v", ref, formula, err)
		}
		typ, err := f.GetCellType("Игра", ref)
		if err != nil || (typ != excelize.CellTypeSharedString && typ != excelize.CellTypeInlineString) {
			t.Fatalf("%s must be a string cell: %v %v", ref, typ, err)
		}
	}
	if cell(t, f, "Игра", "B4", false) != "=1+1" || cell(t, f, "Игра", "C4", false) != "@SUM(A1:A2)" {
		t.Fatal("formula-like text must stay as text")
	}

	if got := cell(t, f, "Игра", "I2", false); got != "01.12.2026 16:00" {
		t.Fatalf("created cell in user timezone: %q", got)
	}
	if raw := cell(t, f, "Игра", "I2", true); !strings.HasPrefix(raw, "46357.66") {
		t.Fatalf("created must be a real date serial, got %q", raw)
	}
	if got := cell(t, f, "Игра", "F2", false); got != "28.11.2026" {
		t.Fatalf("due cell %q", got)
	}
	if _, err := strconv.ParseFloat(cell(t, f, "Игра", "F2", true), 64); err != nil {
		t.Fatalf("due must be a date serial: %v", err)
	}
	if got := cell(t, f, "Игра", "J5", false); got != "01.12.2026 16:00" {
		t.Fatalf("completed cell %q", got)
	}

	style := func(ref string) *excelize.Style {
		id, err := f.GetCellStyle("Игра", ref)
		if err != nil {
			t.Fatal(err)
		}
		s, err := f.GetStyle(id)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if s := style("F2"); s.Font == nil || s.Font.Color != "C00000" {
		t.Fatal("overdue open task must have a red due date")
	}
	if s := style("F5"); s.Font != nil && s.Font.Color == "C00000" {
		t.Fatal("done task must not be red")
	}
	if s := style("F3"); s.Font != nil && s.Font.Color == "C00000" {
		t.Fatal("future due date must not be red")
	}
	if s := style("A1"); s.Font == nil || !s.Font.Bold || len(s.Fill.Color) == 0 {
		t.Fatal("header must be bold with a fill")
	}
	if s := style("C2"); s.Alignment == nil || !s.Alignment.WrapText {
		t.Fatal("description must wrap")
	}
	panes, err := f.GetPanes("Игра")
	if err != nil || !panes.Freeze || panes.YSplit != 1 {
		t.Fatalf("header must be frozen: %+v %v", panes, err)
	}
	if width, err := f.GetColWidth("Игра", "C"); err != nil || width > 60 {
		t.Fatalf("column width %v %v", width, err)
	}

	open := tm.alice.download(t, "/api/export/projects/"+itoa(game.ID)+"?include_done=0")
	if n := len(rowsOf(t, open.file, "Игра")); n != 4 {
		t.Fatalf("include_done=0 must drop done tasks: %d rows", n)
	}

	all := tm.alice.download(t, "/api/export/all")
	if all.filename != "tasks-all-2026-12-01.xlsx" {
		t.Fatalf("all filename %q", all.filename)
	}
	want := []string{export.AllSheet, "Входящие", "Личное план", "игра", "Игра (2)"}
	if got := all.file.GetSheetList(); !reflect.DeepEqual(got, want) {
		t.Fatalf("all sheets %v, want %v", got, want)
	}
	if rows := rowsOf(t, all.file, "Входящие"); len(rows) != 2 || rows[1][0] != export.EmptyRow {
		t.Fatalf("empty project sheet %v", rows)
	}
	if n := len(rowsOf(t, all.file, export.AllSheet)); n != 7 {
		t.Fatalf("all tasks sheet rows: %d", n)
	}
	if rows := rowsOf(t, all.file, "Личное план"); rows[1][6] != "" || rows[1][7] != "" {
		t.Fatalf("personal projects must not show assignee or author: %v", rows[1])
	}

	archived := tm.alice.download(t, "/api/export/all?include_archived=1&include_done=0")
	if got := archived.file.GetSheetList(); !reflect.DeepEqual(got, []string{export.AllSheet, "Входящие", "Личное план", "Старое", "игра", "Игра (2)"}) {
		t.Fatalf("archived sheets %v", got)
	}
	if n := len(rowsOf(t, archived.file, export.AllSheet)); n != 7 {
		t.Fatalf("archived + no done rows: %d", n)
	}

	bobAll := tm.bob.download(t, "/api/export/all")
	if got := bobAll.file.GetSheetList(); !reflect.DeepEqual(got, []string{export.AllSheet, "Входящие", "Игра"}) {
		t.Fatalf("bob sees only his projects: %v", got)
	}
}

func TestExportRateLimit(t *testing.T) {
	tm := newTeam(t)
	for range 10 {
		expectStatus(t, tm.carol.do(http.MethodGet, "/api/export/all", nil), http.StatusOK)
	}
	expectStatus(t, tm.carol.do(http.MethodGet, "/api/export/all", nil), http.StatusTooManyRequests)
	expectStatus(t, tm.bob.do(http.MethodGet, "/api/export/all", nil), http.StatusOK)
}
