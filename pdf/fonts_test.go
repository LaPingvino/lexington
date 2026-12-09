package pdf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/font"
	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/rules"
)

func TestFontSettings(t *testing.T) {
	f := newFonts(NewDoc("P", "in", "Letter"), nil, "")
	dir := t.TempDir()
	file := filepath.Join(dir, "Mine-Regular.ttf")
	os.WriteFile(file, font.GetFont("CourierPrime", ""), 0o644)
	os.WriteFile(filepath.Join(dir, "Mine-Bold.ttf"), font.GetFont("CourierPrime", "B"), 0o644)
	for _, c := range []struct{ setting, text, want string }{
		{"", "Hello", font.CourierPrimeName},
		{"Courier", "Hello", font.CourierPrimeName},
		{"Helvetica", "Hello, café", "Helvetica"},
		{"Arial", "“Quotes” – fine", "Helvetica"},
		{"Times", "Hello", "Times"},
		{"Helvetica", "Привет", font.CourierPrimeName}, // not in the standard fonts
		{file, "Привет", "file:" + file},
		{filepath.Join(dir, "missing.ttf"), "Hello", font.CourierPrimeName},
		{"Comic Sans", "Hello", font.CourierPrimeName},
	} {
		if got, _ := f.font(c.setting, c.text); got != c.want {
			t.Errorf("font(%q, %q) = %q, want %q", c.setting, c.text, got, c.want)
		}
	}
}

// The default lyrics are in Helvetica, as the rules always said.
func TestLyricsInHelvetica(t *testing.T) {
	out := filepath.Join(t.TempDir(), "lyrics.pdf")
	s := fountain.Parse(nil, strings.NewReader("ANNA\n~Who took the biscuit?\n"))
	if err := (&PDFWriter{OutputFile: out, Elements: rules.Default}).Write(nil, s); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(out)
	if !strings.Contains(string(b), "/BaseFont /Helvetica") {
		t.Error("no Helvetica in the PDF")
	}
}

// Other paper than Letter: the page's size, the rules scaled to it.
func TestPaperSize(t *testing.T) {
	out := filepath.Join(t.TempDir(), "a5.pdf")
	s := fountain.Parse(nil, strings.NewReader("INT. ROOM - DAY\n\nANNA\nHello.\n"))
	if err := (&PDFWriter{OutputFile: out, Page: "a5"}).Write(nil, s); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(out)
	if !strings.Contains(string(b), "595.28") || strings.Contains(string(b), " 792.00") {
		t.Error("not an A5 page")
	}
}

// A Doc of a size of its own has pages that size.
func TestNewDocSize(t *testing.T) {
	d := canvas.NewDocSize(300, 400)
	d.AddPage()
	if w, h := d.GetPageSize(); w != 300 || h != 400 {
		t.Errorf("page %v×%v", w, h)
	}
}
