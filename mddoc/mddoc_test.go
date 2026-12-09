// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package mddoc

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Pandoc's arguments: as before for a document citing nothing; with
// --citeproc, the library, the style and Pandoc's own Markdown for one
// that cites.
func TestPandocArgs(t *testing.T) {
	d := t.TempDir()
	src, out := filepath.Join(d, "document.md"), filepath.Join(d, "out.docx")
	plain := PandocArgs("docx", "T", src, out, d, CiteExport{})
	want := []string{"-f", "gfm", "-t", "docx", "--standalone", "--metadata", "title=T", "-o", out, src}
	if !slices.Equal(plain, want) {
		t.Errorf("plain: %v", plain)
	}
	c := CiteExport{BibName: "library.bib", Bib: []byte("x"), CSLName: "style.csl", CSL: []byte("y"),
		Nocite: []string{"a"}}
	got := strings.Join(PandocArgs("docx", "T", src, out, d, c), " ")
	wantArgs := "-f " + citeReader + " -t docx --standalone --metadata title=T --citeproc --bibliography " +
		filepath.Join(d, "library.bib") + " --csl " + filepath.Join(d, "style.csl") +
		" --metadata-file " + filepath.Join(d, "nocite.yaml") + " -o " + out + " " + src
	if got != wantArgs {
		t.Errorf("citing:\n%s\nwantArgs\n%s", got, wantArgs)
	}
	c.CSL = nil
	c.CSLName = "apa"
	if got := strings.Join(PandocArgs("odt", "T", "s", "o", d, c), " "); !strings.Contains(got, "--csl apa ") {
		t.Errorf("a style Pandoc finds itself: %s", got)
	}
}

// A document's body leaves out its front matter and Accolade's end
// blocks: the character list, then the notes.
func TestBodyOf(t *testing.T) {
	text := "---\ntitle: T\n---\n# One\n\nText.\n\n<!-- Characters\nANNA\n-->\n\n<!-- Notes\nA note.\n-->\n"
	if got := BodyOf(text); strings.TrimSpace(got) != "# One\n\nText." {
		t.Errorf("body: %q", got)
	}
	if got := BodyOf("# One\n\n<!-- Notes\nn\n-->\n"); strings.TrimSpace(got) != "# One" {
		t.Errorf("notes only: %q", got)
	}
	if got := BodyOf("# One\n\nText.\n"); got != "# One\n\nText.\n" {
		t.Errorf("none: %q", got)
	}
}
