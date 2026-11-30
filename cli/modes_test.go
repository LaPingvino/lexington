// SPDX-License-Identifier: MIT

package cli

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/internal/formattest"
)

// modeFixtures are the other programs' own files among the tests, and
// the synthetic script, by name.
func modeFixtures(t *testing.T) []string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "script.fountain")
	if err := os.WriteFile(src, []byte(formattest.Script), 0o644); err != nil {
		t.Fatal(err)
	}
	out := []string{src, "../testdata/input/roundtrip.fountain"} // (a boneyard: Final Draft's mode is for it)
	for _, g := range []string{"../trelby/testdata/*.trelby", "../celtx/testdata/*.celtx",
		"../kitsp/testdata/real-kit/*.kitsp", "../osf/testdata/*.fadein"} {
		files, err := filepath.Glob(g)
		if err != nil || len(files) == 0 {
			t.Fatalf("no %s: %v", g, err)
		}
		out = append(out, files...)
	}
	return out
}

// TestModes: lexington -mode clean IN OUT writes a format with modes
// otherwise than the default (roundtrip) for a script with what it has
// no place for, and the same as -mode roundtrip; a format without modes
// the same either way, its output having no markers to leave out;
// -mode full as roundtrip for a script without Accolade's end blocks
// (TestRoundTripFull has them); and an unknown mode is refused.
func TestModes(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	for _, f := range Formats {
		readable := false
		for _, in := range Inputs {
			readable = readable || in.Key == f.Key
		}
		if !readable || f.Needs != "" || f.Key == internal.FormatPDF {
			continue
		}
		differs := false
		for i, in := range modeFixtures(t) {
			written := map[string][]byte{}
			for _, mode := range []string{"", "roundtrip", "clean", "full"} {
				out := filepath.Join(dir, f.Key+"-"+mode+"-"+string(rune('a'+i))+"."+f.Extension())
				args := []string{in, out}
				if mode != "" {
					args = append([]string{flagMode, mode}, args...)
				}
				if code := Main(ctx, args); code != 0 {
					t.Fatalf("%s %s %s: exit %d", f.Key, mode, in, code)
				}
				data, err := os.ReadFile(out)
				if err != nil {
					t.Fatal(err)
				}
				written[mode] = data
			}
			// (a Celtx project has the time it is saved in it)
			if f.Key != keyCeltx && !sameWritten(t, f.Key, written[""], written["roundtrip"]) {
				t.Errorf("%s, %s: -mode roundtrip is not the default", f.Key, in)
			}
			// (none of the files has Accolade's end blocks, which full keeps)
			if f.Key != keyCeltx && !sameWritten(t, f.Key, written["full"], written["roundtrip"]) {
				t.Errorf("%s, %s: -mode full is not roundtrip without end blocks", f.Key, in)
			}
			same := sameWritten(t, f.Key, written["roundtrip"], written["clean"])
			if !f.Modes && !same {
				t.Errorf("%s, %s: no modes, but clean differs", f.Key, in)
			}
			differs = differs || !same
		}
		if f.Modes && !differs {
			t.Errorf("%s: clean is roundtrip for every test file", f.Key)
		}
		if !f.Modes && len(f.Clean) > 0 {
			t.Errorf("%s: no modes, but what clean drops", f.Key)
		}
	}
	src := modeFixtures(t)[0]
	if code := Main(ctx, []string{flagMode, "tidy", src, filepath.Join(dir, "x.trelby")}); code == 0 {
		t.Error("an unknown mode is taken")
	}
}

// sameWritten tells whether two files written as format are the same: a
// Fade In file by what its zip holds, as each entry has the time it was
// written (to two seconds, so that two writes may differ by it).
func sameWritten(t *testing.T, format string, a, b []byte) bool {
	t.Helper()
	if format != formatFadeIn {
		return bytes.Equal(a, b)
	}
	return bytes.Equal(zipContents(t, a), zipContents(t, b))
}

// zipContents are a zip's entries, names and contents, one after another.
func zipContents(t *testing.T, data []byte) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		out.WriteString(f.Name + "\x00")
		if _, err = io.Copy(&out, rc); err != nil {
			t.Fatal(err)
		}
		rc.Close()
		out.WriteString("\x00")
	}
	return out.Bytes()
}
