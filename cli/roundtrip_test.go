package cli

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/writer"
)

// TestRoundTripScript: testdata/input/roundtrip.fountain (a tester's
// script: a title page with a Draft date and a two-line Contact, numbered
// scenes, a two-line speech, dual dialogue, a boneyard, a note, a
// three-line montage in one paragraph) written as each format Lexington
// both reads and writes and read back is, row for row, blank rows too, the
// script Fountain reads: Fountain → F → lex as Fountain → lex.
func TestRoundTripScript(t *testing.T) {
	src, err := filepath.Abs("../testdata/input/roundtrip.fountain")
	if err != nil {
		t.Fatal(err)
	}
	want, err := ReadScreenplay(context.Background(), src, Options{})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, format := range []string{"fountain", "lex", formatFadeIn, formatOSF, "kitsp", "fdx", formatCeltx, formatTrelby} {
		got, err := roundTrip(t, dir, src, format, writer.Roundtrip)
		if err != nil {
			t.Fatal(err)
		}
		if w, g := roundTripRows(want), roundTripRows(got); !slices.Equal(w, g) {
			t.Errorf("%s: the script read back is not Fountain's:\n%s", format, rowDiff(w, g))
		}
	}
}

// roundTripRows are a script's rows as "type: contents".
func roundTripRows(s lex.Screenplay) []string {
	var out []string
	for _, l := range s {
		out = append(out, string(l.Type)+": "+l.Contents)
	}
	return out
}

// rowDiff is where two lists of rows part, and what follows.
func rowDiff(want, got []string) string {
	i := 0
	for i < len(want) && i < len(got) && want[i] == got[i] {
		i++
	}
	var b strings.Builder
	for k := i; k < i+6; k++ {
		var w, g string
		if k < len(want) {
			w = want[k]
		}
		if k < len(got) {
			g = got[k]
		}
		b.WriteString("  want " + w + "\n  got  " + g + "\n")
	}
	return b.String()
}
