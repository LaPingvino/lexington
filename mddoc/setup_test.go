// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package mddoc

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/cite"
	"github.com/LaPingvino/inquire/formats"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/typeset"
)

// Word and OpenDocument have the page setup too: the title page first,
// the text on the next page, a picture's caption a paragraph of its own
// under it (its alt text with AltCaptions), the bibliography with a
// hanging indent.
func TestWriteOfficeSetup(t *testing.T) {
	lib, err := cite.Parse("lib.bib", []byte("@book{knuth84, author = {Donald E. Knuth}, title = {The TeXbook}, "+
		"publisher = {Addison-Wesley}, year = {1984}}\n"))
	if err != nil {
		t.Fatal(err)
	}
	text := "---\nauthor: A. Writer\n---\n# Lights\n\nAs [@knuth84] says.\n\n![A lamp](lamp.png)\n\n## References\n"
	p := Setup{TitlePage: true, AltCaptions: true, Lib: lib}
	for _, f := range []string{"docx", "odt"} {
		data, err := p.Write(f, text, "Lights", p.TitlePageOf(text, "lights.md"), typeset.PDFFonts{})
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		format, _ := formats.Lookup(f)
		b, err := format.Read(bytes.NewReader(data), int64(len(data)), formats.Options{})
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		var lines, styles []string
		for _, bl := range b.Doc.Blocks {
			lines = append(lines, model.PlainText(bl.Inlines))
			styles = append(styles, bl.Attr.Style())
		}
		got := strings.Join(lines, "|")
		if !strings.HasPrefix(got, "Lights|A. Writer|Lights|") || !strings.Contains(got, "|A lamp|") ||
			!strings.Contains(got, "Knuth, Donald E. 1984. The TeXbook.") {
			t.Errorf("%s: %q", f, got)
		}
		if b.Doc.Blocks[2].Attr.Get("page-break-before") != "true" {
			t.Errorf("%s: the text not on a page of its own: %v", f, b.Doc.Blocks[2].Attr)
		}
		if !strings.Contains(strings.Join(styles, " "), "Caption") || !strings.Contains(strings.Join(styles, " "), "Bibliography") {
			t.Errorf("%s: styles %q", f, styles)
		}
	}
}

// The notes' places are layout.toml's, the PDF's endnotes after the text.
func TestNotesPlaces(t *testing.T) {
	text := "# One\n\nText.[^1]\n\n[^1]: The note.\n"
	for _, at := range NotesPlaces {
		b, err := Setup{NotesAt: at}.Bundle("pdf", text, "One", nil)
		if err != nil {
			t.Fatal(err)
		}
		if b.Layout.Page.Notes != at {
			t.Errorf("%q: layout's notes %q", at, b.Layout.Page.Notes)
		}
	}
	data, err := Setup{NotesAt: "end"}.Write("pdf", text, "One", nil, typeset.PDFFonts{})
	if err != nil || !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("pdf: %v", err)
	}
}
