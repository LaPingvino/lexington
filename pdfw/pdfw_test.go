// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package pdfw

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// systemFont is a font file on the computer, for tests; skips if none.
func systemFont(t *testing.T, paths ...string) *FontFile {
	t.Helper()
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		f, err := ParseFont(data, 0)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		return f
	}
	t.Skip("no font of", paths)
	return nil
}

func showText(p *Page, c *Chain, size, x, y float64, text string) {
	for _, r := range c.Runs(text) {
		if r.Font == nil {
			continue
		}
		f := p.Doc().AddFont(r.Font)
		gs := f.Glyphs(text[r.Start:r.End])
		p.ShowGlyphs(f, size, x, y, gs, TextOptions{})
		for _, g := range gs {
			x += g.Advance * size / 1000
		}
	}
}

func TestWriteReadBack(t *testing.T) {
	sans := systemFont(t, "../prose/notosans/NotoSans-Regular.ttf")
	sym := systemFont(t, "/usr/share/fonts/noto/NotoSansSymbols2-Regular.ttf")
	cjk := systemFont(t, "/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc")
	chain := &Chain{Fonts: []*FontFile{sans, sym, cjk}}

	d := New()
	d.Info = Info{Title: "Test", Producer: "pdfw"}
	d.Lang = "en"
	root := d.Tag()
	p := d.AddPage(595, 842)
	h := root.Add("H1")
	p.BeginContent(h)
	showText(p, chain, 18, 72, 72, "Heading 🟙")
	p.EndMarked()
	para := root.Add("P")
	p.BeginContent(para)
	showText(p, chain, 11, 72, 110, "Text with 🟙 and 日本語 in it.")
	p.EndMarked()
	p.BeginArtifact("Pagination", "Footer")
	showText(p, chain, 9, 290, 800, "1")
	p.EndMarked()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := range img.Pix {
		img.Pix[i] = 0x80
	}
	img.Set(0, 0, color.NRGBA{255, 0, 0, 255})
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		t.Fatal(err)
	}
	im, err := d.AddImageData(pngData.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	fig := root.Add("Figure")
	fig.Alt = "A small grey square"
	p.BeginContent(fig)
	p.DrawImage(im, 72, 150, 40, 40)
	p.EndMarked()
	link := root.Add("Link")
	p.BeginContent(link)
	showText(p, chain, 11, 72, 220, "a link")
	p.EndMarked()
	p.LinkURI(72, 210, 40, 12, "https://example.org").SetStruct(link)
	p2 := d.AddPage(595, 842)
	p.LinkDest(72, 300, 40, 12, &Dest{Page: p2, Y: 100})
	d.AddOutline("Heading", 0, &Dest{Page: p, Y: 72})
	d.AddOutline("Two", 1, &Dest{Page: p2, Y: 0})
	d.SetPageLabel(PageLabel{Page: p, Style: "r"})
	d.SetPageLabel(PageLabel{Page: p2, Style: "D"})

	var out bytes.Buffer
	if err = d.Write(&out); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "t.pdf")
	if err = os.WriteFile(file, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err = exec.LookPath("pdftotext"); err != nil {
		t.Skip("no poppler")
	}
	txt, err := exec.Command("pdftotext", file, "-").CombinedOutput()
	if err != nil {
		t.Fatalf("pdftotext: %v %s", err, txt)
	}
	for _, want := range []string{"Heading 🟙", "Text with 🟙 and 日本語 in it.", "a link"} {
		if !strings.Contains(string(txt), want) {
			t.Errorf("text %q not read back from:\n%s", want, txt)
		}
	}
	if q, lerr := exec.LookPath("qpdf"); lerr == nil {
		if o, qerr := exec.Command(q, "--check", file).CombinedOutput(); qerr != nil {
			t.Errorf("qpdf --check: %v\n%s", qerr, o)
		}
	}
	if o, perr := exec.Command("pdfinfo", "-struct-text", file).CombinedOutput(); perr == nil {
		s := string(o)
		for _, want := range []string{"H1", "Figure", "Link"} {
			if !strings.Contains(s, want) {
				t.Errorf("structure has no %s:\n%s", want, s)
			}
		}
	}
	if os.Getenv("PDFW_KEEP") != "" {
		if err = os.WriteFile(os.Getenv("PDFW_KEEP"), out.Bytes(), 0o644); err != nil {
			t.Error(err)
		}
	}
}

// The cmap read here gives every character the glyph go-text's does.
func TestCmapAsGoText(t *testing.T) {
	paths, err := filepath.Glob("/usr/share/fonts/*/*.[ot]tf")
	if err != nil || len(paths) == 0 {
		t.Skip("no fonts here")
	}
	n := 0
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		f, err := ParseFont(data, 0)
		if err != nil || f.uni == nil || f.parse() != nil {
			continue
		}
		n++
		for r := rune(0); r < 0x30000; r++ {
			want, wok := f.font.NominalGlyph(r)
			wok = wok && want != 0 // glyph 0 is none
			got, gok := f.uni.lookup(r)
			if wok != gok || wok && want != got {
				t.Errorf("%s %U: %v %v, go-text %v %v", filepath.Base(p), r, got, gok, want, wok)
				break
			}
		}
		if n == 25 {
			break
		}
	}
}
