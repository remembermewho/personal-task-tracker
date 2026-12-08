package export

import (
	"net/url"
	"strings"
	"testing"
)

func TestSheetNames(t *testing.T) {
	n := newNamer()
	got := []string{
		n.unique("Игра: [альфа]/бета*?\\"),
		n.unique("Игра альфабета"),
		n.unique("игра альфабета"),
		n.unique(strings.Repeat("Очень длинное название ", 4)),
		n.unique(strings.Repeat("Очень длинное название ", 4)),
		n.unique("[]:*?/\\"),
		n.unique("'Кавычки'"),
	}
	want := []string{
		"Игра альфабета",
		"Игра альфабета (2)",
		"игра альфабета (3)",
		"Очень длинное название Очень дл",
		"Очень длинное название Очен (2)",
		"Проект",
		"Кавычки",
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("sheet %d: %q, want %q", i, got[i], want[i])
		}
		if len([]rune(got[i])) > 31 {
			t.Errorf("sheet %q is longer than 31", got[i])
		}
	}
}

func TestFileNames(t *testing.T) {
	utf, ascii := FileNames("Игра для Steam: v2/демо", false, "2026-12-08")
	if utf != "tasks-Игра для Steam v2демо-2026-12-08.xlsx" {
		t.Fatalf("utf8 name %q", utf)
	}
	if ascii != "tasks-igra-dlya-steam-v2demo-2026-12-08.xlsx" {
		t.Fatalf("ascii name %q", ascii)
	}
	all, allASCII := FileNames("", true, "2026-12-08")
	if all != "tasks-all-2026-12-08.xlsx" || allASCII != all {
		t.Fatalf("all names %q %q", all, allASCII)
	}
	header := ContentDisposition(utf, ascii)
	if !strings.HasPrefix(header, `attachment; filename="tasks-igra-dlya-steam-v2demo-2026-12-08.xlsx"; filename*=UTF-8''`) {
		t.Fatalf("header %q", header)
	}
	encoded := header[strings.Index(header, "UTF-8''")+len("UTF-8''"):]
	if strings.ContainsAny(encoded, " \"") {
		t.Fatalf("encoded name must not contain spaces or quotes: %q", encoded)
	}
	if decoded, err := url.PathUnescape(encoded); err != nil || decoded != utf {
		t.Fatalf("decoded %q %v", decoded, err)
	}
}
