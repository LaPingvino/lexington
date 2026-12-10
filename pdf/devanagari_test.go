package pdf

import (
	"cmp"
	"math"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/font"
	"github.com/LaPingvino/inquire/lekhan"
	"github.com/LaPingvino/inquire/pdfread"
	"golang.org/x/image/font/sfnt"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/rules"
)

const devaScript = `बाहर. गाँव - दिन

क्षत्रिय कि की धर्म श्रद्धा ज्ञान र्‍य कृष्ण हिन्दी शर्मा माँ ट्रेन

शर्मा
क्षत्रिय कि की धर्म श्रद्धा ज्ञान र्‍य कृष्ण हिन्दी शर्मा माँ ट्रेन। धर्म श्रद्धा ज्ञान।

कृष्ण
*क्षत्रिय कि की* **धर्म श्रद्धा** _ज्ञान र्‍य_
`

// printDeva prints the Devanagari script to a file.
func printDeva(t *testing.T) string {
	t.Helper()
	s := fountain.ParseIn(rules.DefaultConf().Language("hi-Deva"), strings.NewReader(devaScript))
	file := filepath.Join(t.TempDir(), "deva.pdf")
	if err := (&PDFWriter{OutputFile: file, Elements: rules.Default}).Write(nil, s); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestDevanagariTextReadBack(t *testing.T) {
	file := printDeva(t)
	pages, err := pdfread.Pages(file)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range pages {
		for _, l := range p {
			got = append(got, strings.TrimSpace(l.Text))
		}
	}
	all := strings.Join(got, "\n")
	words := strings.Join(devaWords, " ")
	for _, want := range []string{"बाहर. गाँव - दिन", words, "शर्मा", "कृष्ण", "श्रद्धा ज्ञान।", "क्षत्रिय कि की धर्म श्रद्धा ज्ञान र्\u200dय"} {
		if !strings.Contains(all, want) {
			t.Errorf("read back without %q:\n%s", want, all)
		}
	}
	if _, err := exec.LookPath("pdftotext"); err != nil {
		return
	}
	out, err := exec.Command("pdftotext", file, "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), words) {
		t.Errorf("pdftotext reads:\n%s", out)
	}
}

func TestDevanagariWrapsByCells(t *testing.T) {
	pdf := NewDoc("P", "in", "Letter")
	for _, s := range []string{"", "B", "I", "BI"} {
		canvas.AddFont(pdf, "CourierPrime", s, font.GetFont("CourierPrime", s))
	}
	pdf.SetMargins(1, 1, 1)
	pdf.SetAutoPageBreak(false, 0)
	tree := &Tree{PDF: pdf, Rules: rules.Default, Fonts: newFonts(pdf, nil, "")}
	deva := strings.Join(devaWords, " ")
	latin := ""
	for _, w := range devaWords {
		latin += strings.Repeat("x", lekhan.Width(w)) + " "
	}
	latin = strings.TrimSpace(latin)
	for _, n := range []int{1, 2, 3, 4} {
		for _, key := range []string{"action", "dialog", "paren"} {
			f := rules.Default.Get(key)
			d, l := strings.Repeat(deva+" ", n), strings.Repeat(latin+" ", n)
			width := pageWidthOf(tree) - f.Left - f.Right
			if a, b := tree.lines(f, d, width), tree.lines(f, l, width); a != b {
				t.Errorf("%s ×%d: Devanagari %d lines, Latin %d", key, n, a, b)
			}
			pdf.AddPage()
			y := pdf.GetY()
			tree.linePrint(f, d)
			if got := int((pdf.GetY()-y)/lineHeight + 0.5); got != tree.height(key, d) {
				t.Errorf("%s ×%d: prints %d lines, counted %d", key, n, got, tree.height(key, d))
			}
		}
	}
	// a word longer than the line breaks between its clusters
	f := rules.Default.Get("dialog")
	long := strings.Repeat("क्षत्रि", 40)
	_, starts := tree.wrap(f, long, pageWidthOf(tree)-f.Left-f.Right)
	for _, at := range starts[1:] {
		if rs := []rune(long[:at]); len(rs) > 0 && lekhan.Joins(rs[len(rs)-1], []rune(long[at:])[0]) {
			t.Errorf("breaks inside a cluster at %d", at)
		}
	}
}

func pageWidthOf(t *Tree) float64 {
	w, _ := t.PDF.GetPageSize()
	return w
}

func TestDevanagariDrawn(t *testing.T) {
	s := fountain.ParseIn(rules.DefaultConf().Language("hi-Deva"), strings.NewReader(devaScript))
	var d canvas.Drawing
	if _, err := (&PDFWriter{Elements: rules.Default, Record: &d}).Render(s); err != nil {
		t.Fatal(err)
	}
	var err error
	fonts := map[string]*sfnt.Font{}
	var buf sfnt.Buffer
	shaped := false
	for _, p := range d.Pages {
		for _, m := range p.Marks {
			tm, ok := m.(canvas.Text)
			if !ok {
				continue
			}
			f := fonts[tm.Font]
			if f == nil {
				if f, err = sfnt.Parse(d.Fonts[tm.Font]); err != nil {
					t.Fatal(err)
				}
				fonts[tm.Font] = f
			}
			for _, r := range tm.Text {
				if r == 0x094D || r == 0x200D {
					t.Errorf("%q drawn as written (a virama, a joiner)", tm.Text)
				}
				if r >= 0xE000 && r <= 0xF8FF {
					shaped = true
				}
				if g, err := f.GlyphIndex(&buf, r); err != nil || g == 0 {
					t.Errorf("%q: U+%04X has no glyph in its font", tm.Text, r)
				}
			}
		}
	}
	if !shaped {
		t.Error("no shaped glyph drawn")
	}
	// _ज्ञान र्‍य_: underlined from end to end in the drawing too, its
	// cells (ज्ञा 2 and न 1, a space, र्‍य 2: Lekhan) at 7.2 pt each
	type span struct{ a, b float64 }
	var lines []span
	for _, p := range d.Pages {
		for _, m := range p.Marks {
			if b, ok := m.(canvas.Box); ok && b.Fill && b.H < 2 && b.W > 0 {
				lines = append(lines, span{b.X, b.X + b.W})
			}
		}
	}
	slices.SortFunc(lines, func(x, y span) int { return cmp.Compare(x.a, y.a) })
	var merged []span
	for _, l := range lines {
		if n := len(merged); n > 0 && l.a <= merged[n-1].b+0.01 {
			merged[n-1].b = max(merged[n-1].b, l.b)
			continue
		}
		merged = append(merged, l)
	}
	if len(merged) != 1 || math.Abs(merged[0].b-merged[0].a-6*7.2) > 0.5 {
		t.Errorf("the underline drawn: %v, want one 43.2 pt long", merged)
	}
}

func TestDevanagariHeadlineUnbroken(t *testing.T) {
	s := fountain.ParseIn(rules.DefaultConf().Language("hi-Deva"), strings.NewReader("INT. X - DAY\n\nमगरमच्छ\n"))
	var d canvas.Drawing
	if _, err := (&PDFWriter{Elements: rules.Default, Record: &d}).Render(s); err != nil {
		t.Fatal(err)
	}
	x0, y := -1.0, 0.0
	for _, m := range d.Pages[0].Marks {
		if tm, ok := m.(canvas.Text); ok && strings.ContainsRune(tm.Text, 'म') && (x0 < 0 || tm.X < x0) {
			x0, y = tm.X, tm.Y
		}
	}
	if x0 < 0 {
		t.Fatal("no मगरमच्छ drawn")
	}
	const scale = 96.0 / 72
	img := d.Image(0, scale)
	// the row of the most ink in the headline's band (5–6 pt over the baseline)
	best, row := -1, 0
	for py := int((y - 6.5) * scale); py <= int((y-4.5)*scale); py++ {
		n := 0
		for px := int(x0 * scale); px < int((x0+6*7.2)*scale); px++ {
			if img.RGBAAt(px, py).R < 160 {
				n++
			}
		}
		if n > best {
			best, row = n, py
		}
	}
	for px := int((x0 + 0.5) * scale); px < int((x0+6*7.2-1.5)*scale); px++ {
		if img.RGBAAt(px, row).R >= 160 {
			t.Fatalf("the headline breaks at %.1f pt into the word", float64(px)/scale-x0)
		}
	}
}

// devaWords are Devanagari words with every part of the shaping:
// conjuncts, the i-matra before its consonant, reph and rakar, the
// eyelash ra with its joiner (as InQuire's canvas tests have them).
var devaWords = []string{"क्षत्रिय", "कि", "की", "धर्म", "श्रद्धा", "ज्ञान", "र्\u200dय",
	"कृष्ण", "हिन्दी", "शर्मा", "माँ", "ट्रेन"}
