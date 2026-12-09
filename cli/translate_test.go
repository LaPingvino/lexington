package cli

import (
	"bytes"
	"context"
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/rules"
)

const translateScript = "Title: Rain\n\nINT. KITCHEN - DAY\n\nAnna cooks.\n\nANNA\nHello.\n\n" +
	"EXT. GARDEN - NIGHT\n\nRain.\n\nINT. KITCHEN - LATER\n\nShe sits.\n"

// -translate writes the headings in another language's words, the rest
// as it is; -words changes a proposal or keeps a word; -dryrun lists the
// proposals and writes nothing.
func TestTranslateFlag(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "s.fountain")
	if err := os.WriteFile(in, []byte(translateScript), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.fountain")
	run := func(want int, args ...string) string {
		t.Helper()
		if err := os.Remove(out); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		args = append([]string{"-config", filepath.Join(dir, "none.toml")}, args...)
		if got := Main(context.Background(), args); got != want {
			t.Fatalf("%q: exit %d, want %d", args, got, want)
		}
		b, err := os.ReadFile(out)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return string(b)
	}
	want := strings.NewReplacer("INT. KITCHEN", "EN. KITCHEN", "EXT. GARDEN", "EKST. GARDEN").Replace(translateScript)
	if got := run(0, "-translate", "eo", in, out); got != want {
		t.Errorf("-translate eo:\n%s", got)
	}
	got := run(0, "-translate", "eo", "-words", "ext=,int.=ENE.", in, out)
	if !strings.Contains(got, "\nENE. KITCHEN - DAY\n") || !strings.Contains(got, "\n.EXT. GARDEN - NIGHT\n") {
		t.Errorf("-words: EXT kept (forced: no heading in Esperanto), INT as ENE.:\n%s", got)
	}
	if dry := run(0, "-translate", "eo", "-dryrun", in, out); dry != "" {
		t.Errorf("-dryrun wrote %q", dry)
	}
	run(1, "-translate", "xx-nonesuch", in, out)
	run(1, "-translate", "eo", "-words", "INT", in, out)
	run(1, "-translate", "eo", in, in) // a copy, never over the input
	if b, err := os.ReadFile(in); err != nil || string(b) != translateScript {
		t.Error("the input changed")
	}
	// converted on, the text is read in the new language: its headings are scenes
	got = run(0, "-translate", "eo", "-report", "scenes", "-o", out, "-i", in)
	if rows, err := csv.NewReader(strings.NewReader(got)).ReadAll(); err != nil || len(rows) != 4 ||
		rows[1][2] != "EN. KITCHEN - DAY" {
		t.Errorf("the report of the translated script: %v\n%s", err, got)
	}
}

// -translate -dryrun lists each scene word, how often it starts a
// heading and what it becomes.
func TestTranslateDryRun(t *testing.T) {
	var b bytes.Buffer
	o := Options{Input: "s.fountain", From: "fountain", SceneIn: "en", SceneOut: "en", Translate: "eo",
		Words: "EXT=", DryRun: true, fixOut: &b}
	_, done, err := translateInput(&o, rules.DefaultConf(), strings.NewReader(translateScript))
	if err != nil || !done {
		t.Fatal(done, err)
	}
	for _, w := range []string{"INT", "2×", "→ EN.", "EXT", "(kept)", "Changed 3 scene headings (1 kept"} {
		if !strings.Contains(b.String(), w) {
			t.Errorf("no %q in\n%s", w, b.String())
		}
	}
	if o.SceneIn != "en" {
		t.Error("-dryrun changed the language read in")
	}
}

func TestParseWords(t *testing.T) {
	words := map[string]string{"INT": "EN."}
	if err := parseWords(" int. = ENE. , I/E=EN/EKST,EXT=,", words); err != nil {
		t.Fatal(err)
	}
	if words["INT"] != "ENE." || words["I/E"] != "EN/EKST" || words["EXT"] != "" || len(words) != 3 {
		t.Errorf("%v", words)
	}
	if parseWords("INT", words) == nil {
		t.Error("no = read")
	}
}

func TestListLanguages(t *testing.T) {
	var b bytes.Buffer
	listLanguages(&b, rules.DefaultConf())
	for _, w := range []string{"\neo ", "EKST.", "\nhe ", "right to left", "headings: "} {
		if !strings.Contains(b.String(), w) {
			t.Errorf("no %q in the languages", w)
		}
	}
	var o bytes.Buffer
	listOCRLanguages(&o)
	if o.Len() == 0 {
		t.Error("no OCR languages, not even the built-in English")
	}
}

// -translate into a bundle puts the translated text in it; -dryrun
// writes no bundle.
func TestTranslateIntoBundle(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "s.fountain")
	if err := os.WriteFile(in, []byte(translateScript), 0o644); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(dir, "none.toml")
	dry := filepath.Join(dir, "dry.highland")
	if code := Main(context.Background(), []string{"-config", conf, "-translate", "eo", "-dryrun", in, dry}); code != 0 {
		t.Fatal(code)
	}
	if _, err := os.Stat(dry); !os.IsNotExist(err) {
		t.Errorf("-dryrun wrote the bundle: %v", err)
	}
	out := filepath.Join(dir, "out.highland")
	back := filepath.Join(dir, "back.fountain")
	if code := Main(context.Background(), []string{"-config", conf, "-translate", "eo", in, out}); code != 0 {
		t.Fatal(code)
	}
	args := []string{"-config", conf, "-scenein", "eo", "-sceneout", "eo", out, back}
	if code := Main(context.Background(), args); code != 0 {
		t.Fatal(code)
	}
	if b, err := os.ReadFile(back); err != nil || !strings.Contains(string(b), "\nEN. KITCHEN - DAY\n") {
		t.Errorf("the bundle's text: %v\n%s", err, b)
	}
}
