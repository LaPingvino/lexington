package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixScript = "Title: The Kite\n\nScene 3 - int. kitchen, morning\n\nPia waits by the\n\nwindow.\n\n12.\n\n" +
	"THE GUARD(quietly)\nWho goes there?\n\n" +
	"> _CUT TO:_\n\nScene 4 - ext. yard\n\nRain.\n\n/* Fix-Up\nheading: Scene <number> - <text> → <text> #<number>#\n*/\n"

// flagConfig is the settings file's flag; hiddenFile a hidden file
// batchDir has, which a batch leaves alone.
const flagConfig, hiddenFile = "-config", ".hidden.fountain"

// fixRun runs the command line on args (the settings file none), its
// -dryrun report in the string.
func fixRun(t *testing.T, args ...string) (string, error) {
	t.Helper()
	args = append([]string{flagConfig, filepath.Join(t.TempDir(), "none.toml")}, args...)
	o, ok, err := parseFlags(args)
	if err != nil || !ok {
		t.Fatalf("parseFlags(%q): %v", args, err)
	}
	var report bytes.Buffer
	o.fixOut = &report
	err = convertAtomic(context.Background(), o)
	return report.String(), err
}

func writeTemp(t *testing.T, name, text string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// A Fountain script corrected in place, as sed -i: the lines the
// corrections change, and no other.
func TestFixInPlace(t *testing.T) {
	p := writeTemp(t, "kite.fountain", fixScript)
	if _, err := fixRun(t, "-fix", "split-glued-cues,drop-page-numbers,join-blank,remove-underlines",
		flagIn, p, flagOut, p); err != nil {
		t.Fatal(err)
	}
	got := readFile(t, p)
	want := strings.NewReplacer("Pia waits by the\n\nwindow.\n\n12.\n\n", "Pia waits by the window.\n\n",
		"THE GUARD(quietly)\n", "THE GUARD\n(quietly)\n", "> _CUT TO:_", "CUT TO:").Replace(fixScript)
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// -dryrun writes nothing and says what each correction would do.
func TestFixDryRun(t *testing.T) {
	p := writeTemp(t, "kite.fountain", fixScript)
	out := filepath.Join(filepath.Dir(p), "out.fountain")
	report, err := fixRun(t, "-fix", "drop-page-numbers,split-glued-cues,drop-more-contd", "-dryrun",
		flagIn, p, flagOut, out)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a dry run wrote its output")
	}
	if got := readFile(t, p); got != fixScript {
		t.Error("a dry run changed its input")
	}
	for _, want := range []string{"== " + p + "\n", "drop-page-numbers  1 line matches, 1 change\n",
		"drop-more-contd    0 lines match, 0 changes\n",
		"@@ -9,2 +9,0 @@ drop-page-numbers\n-12.\n-\n",
		"@@ -9,1 +9,2 @@ split-glued-cues\n-THE GUARD(quietly)\n+THE GUARD\n+(quietly)\n"} {
		if !strings.Contains(report, want) {
			t.Errorf("no %q in\n%s", want, report)
		}
	}
}

// -fix script: the script's own corrections, an old one-line rule too.
func TestFixScriptsOwn(t *testing.T) {
	p := writeTemp(t, "kite.fountain", fixScript)
	report, err := fixRun(t, "-fix", "script", "-dryrun", flagIn, p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(report, "script:1  2 lines match, 2 changes") ||
		!strings.Contains(report, "+INT. KITCHEN, MORNING #3#\n") {
		t.Errorf("%s", report)
	}
	fdx := writeTemp(t, "two.fdx", batchFDX)
	if _, err := fixRun(t, "-fix", "script", flagIn, fdx, flagOut, filepath.Join(t.TempDir(), "x.fountain")); err == nil {
		t.Error("an FDX's own corrections")
	}
	if _, err := fixRun(t, "-fix", "no-such-thing", flagIn, p,
		flagOut, filepath.Join(t.TempDir(), "x.fountain")); err == nil ||
		!strings.Contains(err.Error(), "-corrections") {
		t.Errorf("an unknown correction: %v", err)
	}
}

// -fixes: a file of one's own, in its order; with -fix, the ones it names.
func TestFixesFile(t *testing.T) {
	fixes := writeTemp(t, "fixes.toml", `
[Corrections.headings]
Pattern = "Scene <number> - <text>"
Result = "<text> #<number>#"
Case = "upper"
Element = "heading"

[Corrections.rain]
On = ["action"]
Pattern = "Rain."
Result = "Rain falls."
`)
	p := writeTemp(t, "kite.fountain", fixScript)
	report, err := fixRun(t, "-fixes", fixes, "-dryrun", flagIn, p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(report, "headings  2 lines match, 2 changes\nrain      1 line matches, 1 change\n") {
		t.Errorf("%s", report)
	}
	report, err = fixRun(t, "-fixes", fixes, "-fix", "rain,collapse-spaces", "-dryrun", flagIn, p)
	if err != nil || strings.Contains(report, "headings") || !strings.Contains(report, "collapse-spaces") {
		t.Errorf("%v\n%s", err, report)
	}
	bad := writeTemp(t, "bad.toml", "[Corrections.x]\nPatern = \"x\"\nDrop = true\n")
	if _, err := fixRun(t, "-fixes", bad, "-dryrun", flagIn, p); err == nil {
		t.Error("a misspelt field")
	}
}

// Another format than Fountain is corrected as rows: an FDX's underlined
// transitions, written as Fountain.
func TestFixRows(t *testing.T) {
	fdx := writeTemp(t, "u.fdx", `<?xml version="1.0" encoding="UTF-8" standalone="no" ?>
<FinalDraft DocumentType="Script" Template="No" Version="1"><Content>
<Paragraph Type="Scene Heading"><Text>INT. LIGHTHOUSE - NIGHT</Text></Paragraph>
<Paragraph Type="Action"><Text>The lamp turns.</Text></Paragraph>
<Paragraph Type="Transition"><Text Style="Underline">CUT TO:</Text></Paragraph>
<Paragraph Type="Scene Heading"><Text Style="Underline">EXT. ROCKS - DAWN</Text></Paragraph>
</Content></FinalDraft>
`)
	report, err := fixRun(t, "-fix", "remove-underlines", "-dryrun", flagIn, fdx)
	if err != nil ||
		!strings.Contains(report, "remove-underlines  2 lines match, 2 changes") ||
		!strings.Contains(report, "-trans: _CUT TO:_\n+trans: CUT TO:\n") {
		t.Fatalf("%v\n%s", err, report)
	}
	out := filepath.Join(t.TempDir(), "u.fountain")
	if _, err := fixRun(t, "-fix", "remove-underlines", flagIn, fdx, flagOut, out); err != nil {
		t.Fatal(err)
	}
	got := readFile(t, out)
	if strings.Contains(got, "_") || !strings.Contains(got, "CUT TO:") {
		t.Errorf("%s", got)
	}
}

// A dry run over many files: each one's report, nothing written, no -o.
func TestFixDryRunBatch(t *testing.T) {
	dir := batchDir(t)
	o, ok, err := parseFlags([]string{flagConfig, filepath.Join(t.TempDir(), "none.toml"),
		"-fix", "headings-capitals", "-dryrun", flagIn, dir})
	if err != nil || !ok || !isBatch(o) {
		t.Fatalf("%v %v", ok, err)
	}
	var report bytes.Buffer
	o.fixOut = &report
	sum, err := RunBatch(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.Converted) != 3 ||
		!strings.Contains(report.String(), "one.fountain\nheadings-capitals  1 line matches, 0 changes") {
		t.Errorf("%+v\n%s", sum, report.String())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") && e.Name() != hiddenFile {
			t.Errorf("left %s", e.Name())
		}
	}
}

// -fix into a bundle corrects the text that goes in; -dryrun writes no
// bundle; -dryrun alone is said to be for corrections.
func TestFixBundle(t *testing.T) {
	p := writeTemp(t, "kite.fountain", fixScript)
	out := filepath.Join(filepath.Dir(p), "kite.textbundle")
	if _, err := fixRun(t, "-fix", "split-glued-cues", "-dryrun", flagIn, p, flagOut, out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a dry run wrote the bundle")
	}
	if _, err := fixRun(t, "-fix", "split-glued-cues", flagIn, p, flagOut, out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "text.fountain"))
	if err != nil || !strings.Contains(string(data), "THE GUARD\n(quietly)\n") {
		t.Errorf("%v\n%s", err, data)
	}
	if _, err := fixRun(t, "-dryrun", flagIn, p, flagOut, filepath.Join(t.TempDir(), "x.fountain")); err == nil {
		t.Error("-dryrun without -fix")
	}
}

// An import note's choice made a rule for all like it (fix.FromDoubt),
// kept in the script's Fix-Up block: -fix script finds it again after a
// re-import, on the Fountain text and on rows (.lex), counted.
func TestFixFromDoubt(t *testing.T) {
	note := `[[import name-variant: a name a letter off FUHRMANN, which has 3 speeches — "FURHMANN" → "FUHRMANN"]]`
	body := "INT. HALL - DAY\n\nFUHRMANN\nOne.\n\nFURHMANN " + note + " (V.O.)\nTwo.\n\nFURHMANN\nThree.\n\n" +
		"FURHMANNS\nFour.\n\nYOUNG FURHMANN\nFive.\n\nAnna sees FURHMANN.\n"
	block := "\n/* Fix-Up\n[Corrections.1]\nName = \"FURHMANN → FUHRMANN\"\nOn = [\"speaker\"]\n" +
		"Text = \"FURHMANN\"\nResult = \"FUHRMANN\"\n*/\n"
	p := writeTemp(t, "names.fountain", body+block)
	report, err := fixRun(t, "-fix", "script", "-dryrun", flagIn, p)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"script:1  2 lines match, 2 changes\n",
		"-FURHMANN " + note + " (V.O.)\n+FUHRMANN (V.O.)\n"} {
		if !strings.Contains(report, want) {
			t.Errorf("no %q in\n%s", want, report)
		}
	}
	if _, err = fixRun(t, "-fix", "script", flagIn, p, flagOut, p); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, p); strings.Count(got, "FUHRMANN\n") != 2 || !strings.Contains(got, "FUHRMANN (V.O.)\n") ||
		!strings.Contains(got, "FURHMANNS\n") || !strings.Contains(got, "YOUNG FURHMANN\n") ||
		!strings.Contains(got, "Anna sees FURHMANN.") {
		t.Errorf("corrected:\n%s", got)
	}
	// as rows, from a .lex the same correction in a file of one's own
	lexIn := writeTemp(t, "names.lex", "scene: INT. HALL - DAY\nempty: \nspeaker: FURHMANN "+note+
		" (V.O.)\ndialog: Two.\nempty: \nspeaker: FURHMANNS\ndialog: Four.\n")
	fixes := writeTemp(t, "fixes.toml", strings.TrimSuffix(strings.TrimPrefix(block, "\n/* Fix-Up\n"), "*/\n"))
	report, err = fixRun(t, "-fixes", fixes, "-dryrun", flagIn, lexIn)
	if err != nil || !strings.Contains(report, "1  1 line matches, 1 change\n") ||
		!strings.Contains(report, "+speaker: FUHRMANN (V.O.)\n") {
		t.Errorf("%v\n%s", err, report)
	}
}
