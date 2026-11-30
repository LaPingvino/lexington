package cli

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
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

// endBlocks are Accolade's end blocks, as a script of its ends with them.
const endBlocks = "\n/* Characters\nMARA: the harbour master\nJONAS: at sea\n*/\n\n/* Source\nA story told in a harbour.\n\nIts *second* paragraph.\n*/\n\n/* Notes\nThe writer's notepad.\n*/\n"

// TestRoundTripFull: -mode full keeps Accolade's end blocks as well, as
// notes, so that the whole script comes back through each format with
// modes as Fountain reads it; roundtrip leaves them out, and clean the
// boneyard too (what the writer cut is not handed on): neither is in the
// file written.
func TestRoundTripFull(t *testing.T) {
	data, err := os.ReadFile("../testdata/input/roundtrip.fountain")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "full.fountain")
	if err = os.WriteFile(src, append(data, endBlocks...), 0o644); err != nil {
		t.Fatal(err)
	}
	want, err := ReadScreenplay(context.Background(), src, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range Formats {
		if !f.Modes {
			continue
		}
		for _, mode := range []writer.Mode{writer.Full, writer.Roundtrip, writer.Clean} {
			sub := filepath.Join(dir, string(mode))
			if err := os.MkdirAll(sub, 0o755); err != nil {
				t.Fatal(err)
			}
			got, err := roundTrip(t, sub, src, f.Key, mode)
			if err != nil {
				t.Fatal(err)
			}
			if mode == writer.Full {
				if w, g := roundTripRows(want), roundTripRows(got); !slices.Equal(w, g) {
					t.Errorf("%s full: the script read back is not Fountain's:\n%s", f.Key, rowDiff(w, g))
				}
				continue
			}
			written := writtenFile(t, sub, f)
			for _, gone := range []string{"harbour master", "writer's notepad"} {
				if strings.Contains(written, gone) {
					t.Errorf("%s %s: an end block (%q) written", f.Key, mode, gone)
				}
			}
			cut := strings.Contains(written, "A cut moment")
			bones := slices.ContainsFunc(got, func(l lex.Line) bool { return l.Type == lex.TypeBoneyard })
			if mode == writer.Clean && (cut || bones) {
				t.Errorf("%s clean: the boneyard handed on (in the file %v, read back %v)", f.Key, cut, bones)
			}
			if mode == writer.Roundtrip && (!cut || !bones) {
				t.Errorf("%s roundtrip: the boneyard not kept (in the file %v, read back %v)", f.Key, cut, bones)
			}
		}
	}
}

// writtenFile is the file roundTrip wrote of full.fountain as format f,
// as text (a zip's files, unpacked and joined).
func writtenFile(t *testing.T, dir string, f Format) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "full."+f.Extension()))
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return string(data)
	}
	var b strings.Builder
	for _, zf := range z.File {
		r, err := zf.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, _ := io.ReadAll(r)
		r.Close()
		b.Write(content)
	}
	return b.String()
}
