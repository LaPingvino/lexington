// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package prose

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/pdfw"
)

const scripts = "# Scripts\n\nA star 🟙, Chinese 中文, Arabic مرحبا, Devanagari नमस्ते.\n\n" +
	"- one\n- two\n\n| Name | Value |\n| --- | --- |\n| alpha | 1 |\n\n![a red square](nowhere.png)\n\n" +
	"A [link](https://example.org) and a note.[^n]\n\n[^n]: The note.\n"

// Characters the document's fonts have not got print in the computer's
// (🟙: Noto Sans Symbols 2; CJK), found glyph by glyph; and the PDF is
// tagged: its headings, paragraphs, lists, tables, links and notes are
// what a screen reader reads, in its language.
func TestPDFScriptsAndStructure(t *testing.T) {
	for _, r := range []rune{'🟙', '中'} {
		if pdf.SystemFont(r, false, "en") == nil {
			t.Skipf("no font of this computer's has %c", r)
		}
	}
	d := FromMarkdown(scripts)
	d.Lang = "en"
	if m := d.PDFMissing(PDFFonts{}); m != "" {
		t.Errorf("missing: %q", m)
	}
	b, drawing := written(t, d)
	var text strings.Builder
	for _, p := range drawing.Pages {
		for _, m := range p.Marks {
			if tx, ok := m.(pdf.Text); ok {
				text.WriteString(tx.Text)
			}
		}
	}
	for _, s := range []string{"🟙", "中文"} {
		if !strings.Contains(text.String(), s) {
			t.Errorf("%s not drawn: %q", s, text.String())
		}
	}
	for _, s := range []string{"/StructTreeRoot", "/Lang (en)", "/MarkInfo << /Marked true >>", "/S /H1", "/S /P",
		"/S /L", "/S /LI", "/S /Table", "/S /TH", "/S /Link", "/S /Note"} {
		if !strings.Contains(string(b), s) {
			t.Errorf("no %s", s)
		}
	}
	// right to left and Devanagari: read as written, in the order written
	for _, s := range []string{"مرحبا", "नमस्ते"} {
		if !bytes.Contains(b, []byte("/ActualText "+pdfw.TextString(s))) {
			t.Errorf("%s: no ActualText", s)
		}
	}
	if _, err := exec.LookPath("pdftotext"); err != nil {
		return
	}
	path := filepath.Join(t.TempDir(), "scripts.pdf")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("pdftotext", path, "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"🟙", "中文", "Scripts", "नमस्ते"} {
		if !strings.Contains(string(out), s) {
			t.Errorf("%s not read back: %q", s, out)
		}
	}
	if _, lerr := exec.LookPath("pdfinfo"); lerr != nil {
		return
	}
	out, err = exec.Command("pdfinfo", "-struct-text", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"H1", "LBody", "TH", "Link", "Note"} {
		if !strings.Contains(string(out), s) {
			t.Errorf("structure without %s:\n%s", s, out)
		}
	}
}

// A table's column is as wide as its widest text: none of it wraps.
func TestTableColumnFitsItsText(t *testing.T) {
	_, d := written(t, FromMarkdown("| Name | Value |\n| --- | --- |\n| alpha | 1 |\n"))
	for _, m := range d.Pages[0].Marks {
		if tx, ok := m.(pdf.Text); ok && tx.Text == "Value" {
			return
		}
	}
	t.Error("Value wrapped")
}
