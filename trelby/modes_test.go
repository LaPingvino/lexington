// SPDX-License-Identifier: MIT

package trelby

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/internal/formattest"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/writer"
)

// texts are a Trelby file's elements' texts, a line each.
func texts(data string) []string {
	_, script, _ := strings.Cut(data, "#Start-Script \n")
	var out []string
	for _, l := range strings.Split(strings.TrimSuffix(script, "\n"), "\n") {
		if len(l) >= 2 {
			out = append(out, l[2:])
		}
	}
	return out
}

func writeMode(t *testing.T, s lex.Screenplay, mode writer.Mode) string {
	t.Helper()
	var b bytes.Buffer
	if err := (&TrelbyWriter{Mode: mode}).Write(&b, s); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// modeScripts are the synthetic scripts and Trelby's own file, read.
func modeScripts(t *testing.T) map[string]lex.Screenplay {
	out := map[string]lex.Screenplay{}
	for name, src := range formattest.Inputs(t) {
		out[name] = formattest.Read(src)
	}
	data, err := os.ReadFile("testdata/lexington-check.trelby")
	if err != nil {
		t.Fatal(err)
	}
	out["lexington-check.trelby"] = parse(t, string(data))
	return out
}

// TestModes: roundtrip loses nothing Trelby has a place for, nor what it
// keeps as Fountain's markers, which it has in the text; clean has none
// of them, and its script is what Trelby shows: the text without its
// emphasis, the second speaker without a caret, the outline as notes.
func TestModes(t *testing.T) {
	for name, s := range modeScripts(t) {
		t.Run(name, func(t *testing.T) {
			round := writeMode(t, s, writer.Roundtrip)
			if round != write(t, s) {
				t.Error("roundtrip is not the default")
			}
			again := parse(t, round)
			formattest.Same(t, "roundtrip read back", formattest.Rows(parse(t, writeMode(t, again, writer.Roundtrip)), nil),
				formattest.Rows(again, nil))
			clean := writeMode(t, s, writer.Clean)
			checkLoadable(t, clean)
			formattest.NoMarkers(t, "clean", texts(clean), false)
			back := parse(t, clean)
			for _, l := range back {
				switch l.Type {
				case lex.TypeDualOpen:
					t.Error("clean: dual dialogue")
				case lex.TypeSynopsis:
					t.Errorf("clean: a synopsis %q", l.Contents)
				case lex.TypeSection:
					if !strings.HasPrefix(l.Contents, "# ") {
						t.Errorf("clean: a deeper section %q", l.Contents)
					}
				}
			}
		})
	}
	// the synthetic script has what roundtrip marks: clean differs
	s := formattest.Read(formattest.Script)
	if !formattest.HasMarkers(texts(writeMode(t, s, writer.Roundtrip)), false) {
		t.Error("roundtrip: no markers in the synthetic script")
	}
	if !strings.Contains(writeMode(t, s, writer.Clean), "\n..John walks in, slowly, and stops.\n") {
		t.Errorf("clean: no unstyled dialogue:\n%s", writeMode(t, s, writer.Clean))
	}
}

// A centred line too wide to pad is plain action when clean.
func TestCleanWideCentre(t *testing.T) {
	line := strings.Repeat("WIDE ", 12)
	if got := centre(strings.TrimSpace(line), defaultActionWidth, true); got != strings.TrimSpace(line) {
		t.Errorf("clean: %q", got)
	}
	if got := centre(strings.TrimSpace(line), defaultActionWidth, false); !strings.HasPrefix(got, "> ") {
		t.Errorf("roundtrip: %q", got)
	}
}
