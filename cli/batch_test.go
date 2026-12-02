package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const batchFDX = `<?xml version="1.0" encoding="UTF-8" standalone="no" ?>
<FinalDraft DocumentType="Script" Template="No" Version="1"><Content>
<Paragraph Type="Scene Heading"><Text>INT. LIGHTHOUSE - NIGHT</Text></Paragraph>
<Paragraph Type="Action"><Text>The lamp turns.</Text></Paragraph>
</Content></FinalDraft>
`

// batchDir is an archive: Fountain, FDX, Final Draft 5–7, one file of
// nothing Lexington reads, one FDX that is not, and a subfolder.
func batchDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "archive")
	fdrData, err := os.ReadFile("../fdr/testdata/lighthouse.fdr")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		"one.fountain":      []byte("INT. HOUSE - DAY\n\nRain on the window.\n"),
		"two.fdx":           []byte(batchFDX),
		"three.fdr":         fdrData,
		"junk.bin":          {0x00, 0x01, 0x02, 0xFF, 'x', 'y'},
		"broken.fdx":        []byte("<FinalDraft><Content><Paragraph"),
		".hidden.fountain":  []byte("INT. NOWHERE - DAY\n"),
		"sub/four.fountain": []byte("EXT. BEACH - DAY\n\nWaves.\n"),
	}
	for name, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runBatch(t *testing.T, args ...string) (*Summary, string) {
	t.Helper()
	args = append([]string{"-config", filepath.Join(t.TempDir(), "none.toml")}, args...)
	o, ok, err := parseFlags(args)
	if err != nil || !ok {
		t.Fatalf("parseFlags(%q): %v", args, err)
	}
	if !isBatch(o) {
		t.Fatalf("%q is not a batch", args)
	}
	sum, err := RunBatch(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	sum.Print(&b)
	return sum, b.String()
}

func inputs(rs []BatchResult) []string {
	var names []string
	for _, r := range rs {
		names = append(names, filepath.Base(r.Input))
	}
	return names
}

func mustHave(t *testing.T, p string, wants ...string) {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Error(err)
		return
	}
	for _, w := range wants {
		if !strings.Contains(string(data), w) {
			t.Errorf("%s lacks %q:\n%s", p, w, data)
		}
	}
}

func TestBatchFolder(t *testing.T) {
	in := batchDir(t)
	out := filepath.Join(filepath.Dir(in), "out", "new") // made, parents too
	sum, text := runBatch(t, "-i", in, "-o", out, "-to", "fountain")
	if got := strings.Join(inputs(sum.Converted), " "); got != "one.fountain three.fdr two.fdx" {
		t.Errorf("converted %s", got)
	}
	if got := strings.Join(inputs(sum.Unknown), " "); got != "junk.bin" {
		t.Errorf("unknown %s", got)
	}
	if got := strings.Join(inputs(sum.Failed), " "); got != "broken.fdx" {
		t.Errorf("failed %s", got)
	}
	mustHave(t, filepath.Join(out, "one.fountain"), "INT. HOUSE - DAY", "Rain on the window.")
	mustHave(t, filepath.Join(out, "two.fountain"), "INT. LIGHTHOUSE - NIGHT", "The lamp turns.")
	mustHave(t, filepath.Join(out, "three.fountain"), "LIGHTHOUSE")
	for _, gone := range []string{"broken.fountain", "junk.fountain", ".hidden.fountain", "sub"} {
		if _, err := os.Stat(filepath.Join(out, gone)); err == nil {
			t.Errorf("%s written", gone)
		}
	}
	for _, w := range []string{
		"converted  " + filepath.Join(in, "three.fdr") + " -> " + filepath.Join(out, "three.fountain") + " (Mac Roman)",
		"skipped    " + filepath.Join(in, "junk.bin") + ": not a format Lexington reads",
		"failed     " + filepath.Join(in, "broken.fdx") + ": could not read FDX input",
		"3 converted, 1 skipped (1 not a format Lexington reads, 0 there already), 1 failed\n",
	} {
		if !strings.Contains(text, w) {
			t.Errorf("summary lacks %q:\n%s", w, text)
		}
	}

	// again: what is there is kept, unless -force; -r takes sub/ too
	if err := os.WriteFile(filepath.Join(out, "one.fountain"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum, text = runBatch(t, "-i", in, "-o", out, "-to", "fountain", "-r")
	if len(sum.Exists) != 3 || len(sum.Converted) != 1 || !strings.Contains(text, "3 there already") {
		t.Errorf("second run:\n%s", text)
	}
	mustHave(t, filepath.Join(out, "one.fountain"), "mine")
	mustHave(t, filepath.Join(out, "sub", "four.fountain"), "EXT. BEACH - DAY")
	sum, _ = runBatch(t, "-i", in, "-o", out, "-to", "fountain", "-force")
	if len(sum.Exists) != 0 || len(sum.Converted) != 3 {
		t.Errorf("-force: %+v", sum)
	}
	mustHave(t, filepath.Join(out, "one.fountain"), "Rain on the window.")
}

func TestBatchExitCode(t *testing.T) {
	in := batchDir(t)
	cfg := filepath.Join(t.TempDir(), "none.toml")
	out := filepath.Join(t.TempDir(), "out")
	if code := Main(context.Background(), []string{"-config", cfg, "-i", in, "-o", out, "-to", "fdx"}); code != 1 {
		t.Errorf("with a broken file: exit %d", code)
	}
	if err := os.Remove(filepath.Join(in, "broken.fdx")); err != nil {
		t.Fatal(err)
	}
	if code := Main(context.Background(), []string{"-config", cfg, "-i", in, "-o", out, "-to", "fdx", "-f"}); code != 0 {
		t.Errorf("without: exit %d", code)
	}
	mustHave(t, filepath.Join(out, "three.fdx"), `<Paragraph Type="Scene Heading"`)
	if code := Main(context.Background(), []string{"-config", cfg, "-i", in, "-o", out}); code != 2 {
		t.Errorf("a folder output without -to: exit %d", code)
	}
	if code := Main(context.Background(), []string{"-config", cfg, "-i", in, "-o", "%q/%t.fdx"}); code != 2 {
		t.Errorf("a bad escape: exit %d", code)
	}
}

func TestBatchGlob(t *testing.T) {
	in := batchDir(t)
	out := filepath.Join(t.TempDir(), "out")
	sum, text := runBatch(t, "-i", filepath.Join(in, "*.fountain"), "-o", out, "-to", "lex")
	if got := strings.Join(inputs(sum.Converted), " "); got != "one.fountain" || sum.Total() != 1 {
		t.Errorf("*.fountain: %s", text)
	}
	out = filepath.Join(t.TempDir(), "out")
	sum, text = runBatch(t, "-i", filepath.Join(in, "**", "*.fountain"), "-o", out, "-to", "lex")
	if got := strings.Join(inputs(sum.Converted), " "); got != "one.fountain four.fountain" {
		t.Errorf("**/*.fountain: %s", text)
	}
	if _, err := os.Stat(filepath.Join(out, "sub", "four.lex")); err != nil {
		t.Error("** does not mirror the subfolder:", err)
	}
	// several -i, and IN... OUT
	out = filepath.Join(t.TempDir(), "out")
	sum, _ = runBatch(t, "-i", filepath.Join(in, "one.fountain"), "-i", filepath.Join(in, "*.fdx"), "-o", out, "-to", "fountain")
	if got := strings.Join(inputs(sum.Converted), " "); got != "one.fountain two.fdx" || len(sum.Failed) != 1 {
		t.Errorf("-i twice: %+v", sum)
	}
	out = filepath.Join(t.TempDir(), "out")
	sum, _ = runBatch(t, filepath.Join(in, "one.fountain"), filepath.Join(in, "two.fdx"), out, "-to", "html")
	if got := strings.Join(inputs(sum.Converted), " "); got != "one.fountain two.fdx" {
		t.Errorf("IN IN OUT: %+v", sum)
	}
	mustHave(t, filepath.Join(out, "two.html"), "LIGHTHOUSE")
	// no match
	sum, text = runBatch(t, "-i", filepath.Join(in, "*.celtx"), "-o", out, "-to", "html")
	if len(sum.Failed) != 1 || !strings.Contains(text, "no file matches") {
		t.Errorf("no match: %s", text)
	}
}

func TestBatchPattern(t *testing.T) {
	for pattern, want := range map[string]string{
		"out/%t.fountain": "out/film.fountain",
		"%d/%t.fdx":       "old/scripts/film.fdx",
		"x/%f.%e.txt":     "x/film.fdr.fdr.txt",
		"100%%/%t.pdf":    "100%/film.pdf",
	} {
		got, err := expandPattern(pattern, "old/scripts/film.fdr")
		if err != nil || got != filepath.FromSlash(want) {
			t.Errorf("%s: %q, %v; want %s", pattern, got, err, want)
		}
	}
	if _, err := expandPattern("%x.pdf", "a.fdr"); err == nil {
		t.Error("an unknown escape read")
	}
	in := batchDir(t)
	// beside the inputs, the format by the pattern's extension
	sum, text := runBatch(t, "-i", filepath.Join(in, "*.fountain"), "-o", "%d/%t.fdx")
	if len(sum.Converted) != 1 {
		t.Fatalf("%%d/%%t.fdx: %s", text)
	}
	mustHave(t, filepath.Join(in, "one.fdx"), `<FinalDraft`)
	// one input with a pattern is a batch too
	_, text = runBatch(t, "-i", filepath.Join(in, "two.fdx"), "-o", filepath.Join(in, "%t-copy.%e"))
	mustHave(t, filepath.Join(in, "two-copy.fdx"), "LIGHTHOUSE")
	if !strings.Contains(text, "1 converted") {
		t.Error(text)
	}
}

// -report in a batch: a CSV each; one file into a folder is a batch too.
func TestBatchReportAndOne(t *testing.T) {
	in := batchDir(t)
	out := filepath.Join(t.TempDir(), "out")
	sum, text := runBatch(t, "-i", filepath.Join(in, "*.fountain"), "-o", out, "-report", "scenes")
	if len(sum.Converted) != 1 {
		t.Fatalf("-report:\n%s", text)
	}
	mustHave(t, filepath.Join(out, "one.csv"), "INT. HOUSE - DAY")
	sum, text = runBatch(t, filepath.Join(in, "two.fdx"), out, "-to", "fountain")
	if len(sum.Converted) != 1 {
		t.Fatalf("one file into a folder:\n%s", text)
	}
	mustHave(t, filepath.Join(out, "two.fountain"), "INT. LIGHTHOUSE - NIGHT")
}

// Two inputs onto one name: into a folder, those two keep their
// extension in it (the others not); with a pattern, the user's names,
// both fail and neither is written, each naming the other.
func TestBatchCollision(t *testing.T) {
	in := batchDir(t)
	if err := os.WriteFile(filepath.Join(in, "two.fountain"), []byte("INT. TWO - DAY\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out")
	sum, text := runBatch(t, "-i", in, "-o", out, "-to", "html")
	if len(sum.Converted) != 4 || len(sum.Failed) != 1 { // broken.fdx
		t.Fatalf("collision into a folder:\n%s", text)
	}
	mustHave(t, filepath.Join(out, "two.fdx.html"), "LIGHTHOUSE")
	mustHave(t, filepath.Join(out, "two.fountain.html"), "INT. TWO - DAY")
	mustHave(t, filepath.Join(out, "one.html"), "INT. HOUSE - DAY")
	if _, err := os.Stat(filepath.Join(out, "two.html")); err == nil {
		t.Error("two.html written")
	}
	for _, w := range []string{
		filepath.Join(out, "two.fdx.html") + "; named with its extension: another input has its name\n",
		"converted  " + filepath.Join(in, "one.fountain") + " -> " + filepath.Join(out, "one.html") + "\n",
	} {
		if !strings.Contains(text, w) {
			t.Errorf("summary lacks %q:\n%s", w, text)
		}
	}

	out = filepath.Join(t.TempDir(), "out")
	sum, text = runBatch(t, "-i", filepath.Join(in, "two.*"), "-o", filepath.Join(out, "%t.html"))
	if len(sum.Failed) != 2 || len(sum.Converted) != 0 {
		t.Fatalf("collision by a pattern:\n%s", text)
	}
	want := filepath.Join(out, "two.html") + " would be the output of " + filepath.Join(in, "two.fountain") + " too"
	if !strings.Contains(text, want) {
		t.Errorf("summary lacks %q:\n%s", want, text)
	}
	if _, err := os.Stat(filepath.Join(out, "two.html")); err == nil {
		t.Error("two.html written")
	}
	// an output that is its input
	sum, text = runBatch(t, "-i", filepath.Join(in, "one.fountain"), "-o", "%d/%f", "-f")
	if len(sum.Failed) != 1 || !strings.Contains(text, "is the input itself") {
		t.Errorf("onto itself:\n%s", text)
	}
	mustHave(t, filepath.Join(in, "one.fountain"), "Rain on the window.")
}

// What was one file stays one file.
func TestNotBatch(t *testing.T) {
	in := batchDir(t)
	for _, args := range [][]string{
		{"-i", filepath.Join(in, "one.fountain"), "-o", "x.pdf"},
		{"-i", filepath.Join(in, "one.fountain"), "-o", "100%.pdf"},
		{filepath.Join(in, "one.fountain"), "x.pdf"},
		{"-i", in, "-o", "x.pdf"}, // a folder bundle's text, as before
		{"-i", filepath.Join(in, "one.fountain")},
	} {
		o, ok, err := parseFlags(args)
		if err != nil || !ok {
			t.Fatal(args, err)
		}
		if isBatch(o) {
			t.Errorf("%q is a batch", args)
		}
	}
}
