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
