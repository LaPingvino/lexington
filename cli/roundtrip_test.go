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
// script Fountain reads: Fountain → F → lex as Fountain → lex. Only where
// a note goes may differ, in the formats that keep a paragraph's notes in
// one place (OSF's, Trelby's): its notes the same, in order.
func TestRoundTripScript(t *testing.T) {
	src, err := filepath.Abs("../testdata/input/roundtrip.fountain")
	if err != nil {
		t.Fatal(err)
	}
	want, err := ReadScreenplay(context.Background(), src, Options{})
	if err != nil {
		t.Fatal(err)
	}
	// the note on a paragraph a line of notes beside it
	notesMove := map[string]bool{formatFadeIn: true, formatOSF: true, formatTrelby: true}
	dir := t.TempDir()
	for _, format := range []string{"fountain", "lex", formatFadeIn, formatOSF, "kitsp", "fdx", formatCeltx, formatTrelby} {
		got, err := roundTrip(t, dir, src, format, writer.Roundtrip)
		if err != nil {
			t.Fatal(err)
		}
		w, g := roundTripRows(want, notesMove[format]), roundTripRows(got, notesMove[format])
		if !slices.Equal(w, g) {
			t.Errorf("%s: the script read back is not Fountain's:\n%s", format, rowDiff(w, g))
		}
		if wn, gn := allNotes(want), allNotes(got); !slices.Equal(wn, gn) {
			t.Errorf("%s: notes %q, want %q", format, gn, wn)
		}
	}
}

// roundTripRows are a script's rows as "type: contents"; without its
// notes and its lines of notes (and the blank rows they leave) when
// notes move.
func roundTripRows(s lex.Screenplay, notesMove bool) []string {
	var out []string
	for _, l := range s {
		c := l.Contents
		if notesMove {
			if l.Type == lex.TypeNote {
				continue
			}
			c = strings.TrimSpace(lex.StripNotes(c))
			if l.Type == lex.TypeEmpty && afterBlank(out) {
				continue
			}
		}
		out = append(out, string(l.Type)+": "+c)
	}
	for len(out) > 0 && out[len(out)-1] == "empty: " { // (the blank line at the end, Fountain's, prints nothing)
		out = out[:len(out)-1]
	}
	return out
}

// afterBlank tells whether rows end in a blank one, dual dialogue's end
// after it.
func afterBlank(rows []string) bool {
	for i := len(rows) - 1; i >= 0; i-- {
		switch {
		case strings.HasPrefix(rows[i], "empty:"):
			return true
		case !strings.HasPrefix(rows[i], string(lex.TypeDualClose)+":"):
			return false
		}
	}
	return false
}

// allNotes are a script's notes, in order.
func allNotes(s lex.Screenplay) []string {
	var out []string
	for _, l := range s {
		if l.Type != lex.TypeBoneyard {
			out = append(out, lex.Notes(l.Contents)...)
		}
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
