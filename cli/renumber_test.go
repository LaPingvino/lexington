package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/rules"
)

const renumberScript = "INT. A - DAY #1#\n\nAy.\n\nINT. B - DAY #1A#\n\nBee.\n\n" +
	".OMITTED #4#\n\n/* Omitted 4\nINT. D - DAY #4#\n\nDee.\n*/\n\n" +
	"INT. F - DAY #6#\n\nEff.\n\n/* Production\nscene numbers: locked, 10A\nnumbered before the lock: 6\n*/\n"

// -renumber numbers the scenes again by a strategy, the rest of the text
// as it was; -dryrun says what would change and writes nothing.
func TestRenumberFlag(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "s.fountain")
	if err := os.WriteFile(in, []byte(renumberScript), 0o644); err != nil {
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
	got := run(0, "-renumber", "clean", in, out)
	want := "INT. A - DAY #1#\n\nAy.\n\nINT. B - DAY #2#\n\nBee.\n\n/* Omitted scene\nINT. D - DAY\n\nDee.\n*/\n\n" +
		"INT. F - DAY #3#\n\nEff.\n\n/* Production\nscene numbers: locked, 10A\nnumbered before the lock: none\n*/\n"
	if got != want {
		t.Errorf("-renumber clean:\n%s", got)
	}
	got = run(0, "-renumber", "keep 6 letters omitted keep", in, out)
	if !strings.Contains(got, "INT. B - DAY #1A#") || !strings.Contains(got, ".OMITTED #4#") ||
		!strings.Contains(got, "INT. F - DAY #6#") || !strings.Contains(got, "numbered before the lock: 6") {
		t.Errorf("-renumber keep 6 letters omitted keep:\n%s", got)
	}
	got = run(0, "-renumber", "from 1A", in, out)
	if !strings.Contains(got, "INT. A - DAY #1#") || !strings.Contains(got, "INT. B - DAY #2#") ||
		!strings.Contains(got, "INT. F - DAY #3#") {
		t.Errorf("-renumber from 1A:\n%s", got)
	}
	got = run(0, "-renumber", "only 1A", in, out)
	if !strings.Contains(got, "INT. B - DAY #2#") || !strings.Contains(got, "INT. F - DAY #6#") {
		t.Errorf("-renumber only 1A:\n%s", got)
	}
	run(1, "-renumber", "shuffle", in, out)
	run(1, "-renumber", "from 6 to 1", in, out)
	run(1, "-renumber", "from 99", in, out)
	run(1, "-renumber", "clean", in, in) // a copy, never over the input
	if dry := run(0, "-renumber", "clean", "-dryrun", in, out); dry != "" {
		t.Errorf("-dryrun wrote %q", dry)
	}
	if b, err := os.ReadFile(in); err != nil || string(b) != renumberScript {
		t.Error("the input changed")
	}
}

func TestRenumberDryRun(t *testing.T) {
	var buf bytes.Buffer
	o := Options{From: internal.FormatFountain, Input: "s.fountain", Renumber: "clean", DryRun: true,
		SceneIn: "en", fixOut: &buf}
	_, done, err := renumberInput(o, rules.DefaultConf(), strings.NewReader(renumberScript))
	if err != nil || !done {
		t.Fatal(done, err)
	}
	for _, want := range []string{"1A → 2", "4 → gone", "6 → 3", "production block: numbered before the lock: none",
		"3 of 4 headings changed; 1 OMITTED"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("no %q in\n%s", want, buf.String())
		}
	}
}
