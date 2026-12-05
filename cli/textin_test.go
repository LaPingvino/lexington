package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A script archive's page and a typescript's .txt are read by their
// layout; a .txt in Fountain stays Fountain, and a Celtx script's HTML
// Celtx's.
func TestTextInputs(t *testing.T) {
	speech := strings.Repeat("\t\t\t\tANNA\n\t\tJust one left.\n\n\t\t\t\tBRAM\n\t\tNot for long.\n\n", 8)
	page := "<!-- saved -->\n<html><head><style>p{}</style></head><body>\n<pre>\tINT. OFFICE KITCHEN - DAY\n\n" +
		"\tA biscuit tin on the counter.\n\n" + strings.ReplaceAll(speech, "Not", "<u>Not</u>") + "</pre></body></html>\n"
	typescript := "\tINT. OFFICE KITCHEN - DAY\n\n\tA biscuit tin.\n\n" + speech
	typescript = strings.ReplaceAll(strings.ReplaceAll(typescript, "\t\t", "          "), "\t", "     ")
	plain := "INT. OFFICE KITCHEN - DAY\n\nA biscuit tin.\n\nANNA\nJust one left.\n"
	dir := t.TempDir()
	for name, c := range map[string]struct{ in, want, not string }{
		"archive.html": {page, "ANNA\nJust one left.\n\nBRAM\n_Not_ for long.", "<"},
		"typed.txt":    {typescript, "ANNA\nJust one left.\n\nBRAM\nNot for long.", "          "},
		"plain.txt":    {plain, "ANNA\nJust one left.", "\t"},
	} {
		in, out := filepath.Join(dir, name), filepath.Join(dir, name+".fountain")
		if err := os.WriteFile(in, []byte(c.in), 0o644); err != nil {
			t.Fatal(err)
		}
		if code := Main(context.Background(), []string{in, out}); code != 0 {
			t.Fatalf("%s: exit %d", name, code)
		}
		got, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(got), c.want) || strings.Contains(string(got), c.not) {
			t.Errorf("%s read as:\n%s", name, got)
		}
	}
	if f, ok := InputFor("script.htm"); !ok || f.Key != formatText {
		t.Errorf("InputFor(.htm) = %v, %v", f, ok)
	}
}

// A batch over a folder takes a web page or a .txt only when it holds a
// script to read (a script archive's page, a typescript), not any page
// or text, nor the HTML Lexington exported there (with its generator, or
// from before it named one); one such export named alone still reads.
func TestBatchTextInputs(t *testing.T) {
	speech := strings.Repeat("\t\t\t\tANNA\n\t\tJust one left.\n\n\t\t\t\tBRAM\n\t\tNot for long.\n\n", 8)
	scene := "\tINT. OFFICE KITCHEN - DAY\n\n\tA biscuit tin on the counter.\n\n" + speech
	typed := strings.ReplaceAll(strings.ReplaceAll(scene, "\t\t", "          "), "\t", "     ")
	dir := filepath.Join(t.TempDir(), "in")
	files := map[string]string{
		"archive.html": "<html><body><pre>" + scene + "</pre></body></html>",
		"typed.txt":    typed,
		"index.html":   "<html><body><p>Scripts</p><pre>ls -l\nREADME</pre></body></html>",
		"notes.txt":    "Things to do:\n\n  buy biscuits\n  hide the tin\n",
		"one.fountain": "INT. HOUSE - DAY\n\nRain.\n\nANNA\nAgain?\n",
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Lexington's own exports in the folder: one with its generator, one
	// as it wrote them before
	export := filepath.Join(dir, "export.html")
	if code := Main(context.Background(), []string{filepath.Join(dir, "one.fountain"), export}); code != 0 {
		t.Fatalf("export: exit %d", code)
	}
	data, err := os.ReadFile(export)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `<meta name="generator" content="Lexington">`) {
		t.Error("the export does not name its generator")
	}
	old := strings.Replace(string(data), `<meta name="generator" content="Lexington">`, "", 1)
	if err := os.WriteFile(filepath.Join(dir, "old-export.html"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(filepath.Dir(dir), "out")
	sum, text := runBatch(t, "-i", dir, "-o", out, "-to", "fountain")
	if got := strings.Join(inputs(sum.Converted), " "); got != "archive.html one.fountain typed.txt" {
		t.Errorf("converted %s:\n%s", got, text)
	}
	if got := strings.Join(inputs(sum.Unknown), " "); got != "export.html index.html notes.txt old-export.html" {
		t.Errorf("skipped %s:\n%s", got, text)
	}
	mustHave(t, filepath.Join(out, "archive.fountain"), "ANNA\nJust one left.")
	// named alone, an export reads
	back := filepath.Join(out, "export-back.fountain")
	if code := Main(context.Background(), []string{export, back}); code != 0 {
		t.Fatalf("export read alone: exit %d", code)
	}
	mustHave(t, back, "INT. HOUSE - DAY", "ANNA\nAgain?")
}
