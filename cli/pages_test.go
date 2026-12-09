package cli

import (
	"context"
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// -pages lists a script's pages: a Fountain script's as Lexington's PDF
// prints them, a PDF's as it prints them itself; the two agree.
func TestPagesFlag(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "s.fountain")
	var b strings.Builder
	b.WriteString("Title: Long\n\n")
	for i := range 40 {
		b.WriteString("INT. ROOM " + string(rune('A'+i%26)) + " - DAY\n\n")
		b.WriteString("Something happens here, at length, line after line.\n\n")
	}
	if err := os.WriteFile(in, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(dir, "none.toml")
	pages := func(args ...string) [][]string {
		t.Helper()
		out := filepath.Join(dir, "pages.csv")
		if code := Main(context.Background(), append([]string{"-config", conf, "-pages"}, append(args, out)...)); code != 0 {
			t.Fatalf("%v: exit %d", args, code)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := csv.NewReader(strings.NewReader(string(data))).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	own := pages(in)
	if len(own) < 3 || own[0][0] != "page" || own[2][1] != "2" {
		t.Fatalf("the Fountain script's pages: %v", own)
	}
	pdf := filepath.Join(dir, "s.pdf")
	if code := Main(context.Background(), []string{"-config", conf, in, pdf}); code != 0 {
		t.Fatal("no PDF")
	}
	printed := pages(pdf)
	if printed[0][5] != "first line" || printed[1][3] != "title" {
		t.Fatalf("the PDF's pages: %v", printed)
	}
	if len(printed) != len(own)+1 { // and its title page
		t.Errorf("the PDF has %d pages, Lexington printed %d and a title page", len(printed)-1, len(own)-1)
	}
	if last := printed[len(printed)-1]; last[1] != own[len(own)-1][1] || !strings.HasPrefix(printed[2][5], "INT. ROOM A") {
		t.Errorf("the PDF's pages read back: %v", printed)
	}
}

// -report with -to html is a page to print.
func TestReportHTML(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "s.fountain")
	if err := os.WriteFile(in, []byte(translateScript), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "scenes.html")
	args := []string{"-config", filepath.Join(dir, "none.toml"), "-report", "scenes", in, out}
	if code := Main(context.Background(), args); code != 0 {
		t.Fatal(code)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "<!doctype html>") || !strings.Contains(string(data), "Scenes: s.fountain") ||
		!strings.Contains(string(data), "GARDEN") {
		t.Errorf("%.300s", data)
	}
}
