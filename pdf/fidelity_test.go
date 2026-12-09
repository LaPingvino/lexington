package pdf_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/canvas/fidelity"
	"github.com/LaPingvino/lexington/cli"
	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/report"
	"github.com/LaPingvino/lexington/rules"
)

// A drawn case: a script and how it is printed.
type drawnCase struct {
	name   string
	input  string // a file, or the script itself if it has a new line
	o      cli.Options
	script lex.Screenplay // printed through pdf.PDFWriter instead, if set
	w      *pdf.PDFWriter
	make   func(io.Writer) (canvas.Drawing, error) // a report's PDF, if set
	// substitute: the standard fonts, painted in the Go fonts (the PDF
	// does not embed them): the same places, other letterforms
	substitute bool
}

const colourScript = "Title: Colours\n\n# ACT ONE [[blue]]\n\nINT. PUB - NIGHT [[red]]\n\nAnna sits at the bar. **Bold** and *italic* and _underlined_ words.\n\nANNA\nHi there, it is a long line of dialogue that wraps over two lines at least.\n\nEXT. ROAD - DAY [[green]]\n\nBOB\nBye.\n\nINT. HOUSE - DAY\n\nNothing.\n"

const hebrewFidelity = `פנים. חנות ספרים - יום #1#

דני (40) עומד ליד הקופה.

He looks at the sign: "פתוח" and smiles.

@מִרְיָם
(בשקט)
שָׁלוֹם, דָּנִי!

ANNA ^
שלום, all good?

> חתך ל:
`

// drawnCases are the examples, the test inputs, and right to left,
// colours, revisions, styles, A4.
func drawnCases(t *testing.T) []drawnCase {
	var cs []drawnCase
	presets := map[string]string{"av": "av", "bd": "bd", "comic": "comic", "musical": "musical", "radio": "radio",
		"stageplay": "stageplay", "transcript": "transcript"}
	files, _ := filepath.Glob("../examples/*.fountain")
	inputs, _ := filepath.Glob("../testdata/input/*.fountain")
	for _, f := range append(files, inputs...) {
		base := strings.TrimSuffix(filepath.Base(f), ".fountain")
		o := cli.Options{Input: f}
		if p, ok := presets[base]; ok {
			o.Elements = p
		}
		cs = append(cs, drawnCase{name: base, input: f, o: o})
	}
	cs = append(cs,
		drawnCase{name: "inverse", input: "../examples/radio.fountain", o: cli.Options{Elements: "inverse"}},
		drawnCase{name: "a4", input: "../testdata/input/complex_screenplay.fountain", o: cli.Options{Page: "a4", Number: "count"}},
		drawnCase{name: "continueds", input: "../examples/tv-episode.fountain", o: cli.Options{Continueds: true, Number: "count"}},
		drawnCase{name: "hebrew", input: hebrewFidelity, o: cli.Options{SceneIn: "he"}},
		drawnCase{name: "hekaya", input: "../testdata/hekaya/آخر-أيام-الصيف.hekaya",
			o: cli.Options{Input: "../testdata/hekaya/آخر-أيام-الصيف.hekaya"}},
		drawnCase{name: "hebrew-a5", input: hebrewFidelity + "\n" + hebrewFidelity, o: cli.Options{SceneIn: "he", Page: "a5"}},
	)
	for _, style := range []string{"line", "marker", "background", "text"} {
		cs = append(cs, drawnCase{name: "colour-" + style, input: colourScript, o: cli.Options{ColorStyle: style}})
	}
	cs = append(cs,
		drawnCase{name: "colour-marker-block", input: colourScript, o: cli.Options{ColorStyle: "marker", ColorScope: "block"}},
		drawnCase{name: "colour-tint-patterns", input: colourScript, o: cli.Options{ColorStyle: "line", ColorTint: true, ColorPatterns: true}},
	)
	marks := map[int]string{lineOf(t, "room 2,"): "Blue", lineOf(t, "room 5."): "Pink", lineOf(t, "room 9,"): "Blue"}
	revised := revisedScript(t, marks)
	cs = append(cs,
		drawnCase{name: "revisions", script: revised, w: &pdf.PDFWriter{Revisions: testSets}},
		drawnCase{name: "revisions-pages-only", script: revised, w: &pdf.PDFWriter{Revisions: pagesOnly(true, false)}},
		drawnCase{name: "revisions-colours", script: revised, w: &pdf.PDFWriter{Revisions: pagesOnly(false, true)}},
	)
	// the standard fonts (not embedded: code page 1252, a byte a character)
	for _, face := range []string{"helvetica", "times"} {
		set := rules.Set{}
		for k, f := range rules.Default {
			f.Font = face
			set[k] = f
		}
		s := fountain.Parse(rules.DefaultConf().Scenes("en"), strings.NewReader(colourScript+"\nANNA\nCafé, naïve — “quoted” and a very long line of dialogue that wraps over the margin.\n"))
		cs = append(cs, drawnCase{name: "font-" + face, script: s, w: &pdf.PDFWriter{Elements: set}, substitute: true})
	}
	return append(cs, reportCases(t)...)
}

// reportCases are the production reports' PDFs: breakdown sheets, the
// one-liner, the Day Out of Days.
func reportCases(t *testing.T) []drawnCase {
	data, err := os.ReadFile("../report/testdata/shoot.fountain")
	if err != nil {
		t.Fatal(err)
	}
	r := report.Make(fountain.Parse(rules.DefaultConf().Scenes("en"), bytes.NewReader(data)), report.Options{})
	b := report.Breakdown{Elements: map[int][]report.Element{
		1: {{Category: "Props", Name: "revolver"}, {Category: "Cast Members", Name: "Carl"}, {Category: "Wardrobe", Name: "raincoat"}},
		2: {{Category: "Vehicles", Name: "taxi"}, {Category: "Animals", Name: "dog"}, {Category: "Background Actors", Name: "neighbours"}},
	}}
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	s := report.Schedule{Days: []report.Day{
		{ID: "d1", Date: day(1), Call: "07:00", Notes: "Kovač house; the kitchen", Scenes: []int{4, 1}},
		{ID: "d2", Date: day(2), Scenes: []int{2}},
		{ID: "d3", Date: day(4), Call: "6:30", Scenes: []int{5}},
	}}
	return []drawnCase{
		{name: "report-sheets", make: func(w io.Writer) (canvas.Drawing, error) {
			return report.DrawSheetsPDF(w, "Shoot", r.Sheets(b), "a4")
		}},
		{name: "report-oneliner", make: func(w io.Writer) (canvas.Drawing, error) {
			return report.DrawOneLinerPDF(w, "Shoot", r, b, s, report.StripOptions{}, "letter")
		}},
		{name: "report-dood", make: func(w io.Writer) (canvas.Drawing, error) {
			return report.DrawDOODPDF(w, "Shoot", r, b, s, "")
		}},
	}
}

func pagesOnly(only, colours bool) *lex.Revisions {
	r := *testSets
	r.PagesOnly, r.PageColors = only, colours
	return &r
}

// draw prints a case, recording it: the PDF and its drawing.
func (c drawnCase) draw(t *testing.T, record bool) ([]byte, canvas.Drawing) {
	t.Helper()
	var d canvas.Drawing
	out := filepath.Join(t.TempDir(), c.name+".pdf")
	if c.make != nil {
		var buf bytes.Buffer
		if record {
			d, err := c.make(&buf)
			if err != nil {
				t.Fatal(err)
			}
			return buf.Bytes(), d
		}
		var plain bytes.Buffer
		if _, err := c.make(&plain); err != nil {
			t.Fatal(err)
		}
		return plain.Bytes(), d
	}
	if c.script != nil {
		w := *c.w
		w.OutputFile = out
		if record {
			w.Record = &d
		}
		if err := w.Write(nil, c.script); err != nil {
			t.Fatal(err)
		}
	} else {
		o := c.o
		o.Input, o.Output, o.To = c.input, out, "pdf"
		o.ConfigFile = filepath.Join(t.TempDir(), "none.toml")
		if strings.Contains(c.input, "\n") {
			o.Input = filepath.Join(t.TempDir(), c.name+".fountain")
			if err := os.WriteFile(o.Input, []byte(c.input), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if record {
			o.Record = &d
		}
		if err := cli.Convert(context.Background(), o); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return b, d
}

// The PDF made through a Recorder is the PDF made without one, byte for
// byte: recording changes nothing of what gofpdf draws.
func TestRecorderKeepsThePDF(t *testing.T) {
	pdf.FixDate()
	for _, c := range drawnCases(t) {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			plain, _ := c.draw(t, false)
			recorded, d := c.draw(t, true)
			if !bytes.Equal(plain, recorded) {
				t.Errorf("the PDF differs when recorded (%d bytes, %d recorded)", len(plain), len(recorded))
			}
			if len(d.Pages) == 0 {
				t.Error("nothing recorded")
			}
		})
	}
}

// The recorded pages, painted by the Rasterizer, look like the PDF's
// pages as pdftoppm paints them: per page, the ink of each lies on the
// ink of the other (within a pixel), and where there is colour the
// colours agree.
func TestDrawingLooksLikeThePDF(t *testing.T) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("no pdftoppm")
	}
	var mu sync.Mutex
	worst := 1.0
	t.Cleanup(func() { t.Logf("worst page's score: %.4f", worst) }) // (after the cases, which run in parallel)
	for _, c := range drawnCases(t) {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			data, d := c.draw(t, true)
			shots := fidelity.Pdftoppm(t, data)
			if len(shots) != len(d.Pages) {
				t.Fatalf("%d pages drawn, the PDF has %d", len(d.Pages), len(shots))
			}
			r := canvas.NewRasterizer(&d)
			for i, want := range shots {
				got := r.Page(i, fidelity.DPI/72.0)
				m := fidelity.Compare(got, want)
				if c.substitute { // other letterforms: their ink 90% on the PDF's
					if m.Size != "" || m.Score() < 0.9 {
						t.Errorf("page %d: %v", i+1, m)
					}
					continue
				}
				mu.Lock()
				worst = min(worst, m.Score())
				mu.Unlock()
				if !m.OK() {
					fidelity.SaveFailure(t, os.Getenv("LEXINGTON_FIDELITY"), c.name, i, got, want)
					t.Errorf("page %d: %v", i+1, m)
				}
			}
		})
	}
}

// The comparison sees a difference: a line moved by 0.05in, a run left
// out, a colour changed.
func TestFidelityCatchesDifferences(t *testing.T) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("no pdftoppm")
	}
	c := drawnCase{name: "colour", input: colourScript, o: cli.Options{ColorStyle: "marker"}}
	data, d := c.draw(t, true)
	want := fidelity.Pdftoppm(t, data)[1] // the first page after the title page
	page := d.Pages[1]
	texts := []int{}
	boxes := []int{}
	for i, m := range page.Marks {
		switch m.(type) {
		case canvas.Text:
			texts = append(texts, i)
		case canvas.Box:
			boxes = append(boxes, i)
		}
	}
	mutate := func(name string, f func(marks []canvas.Mark) []canvas.Mark) {
		marks := f(append([]canvas.Mark(nil), page.Marks...))
		m := canvas.Drawing{Pages: []canvas.DrawnPage{{Width: page.Width, Height: page.Height, Marks: marks}}, Fonts: d.Fonts}
		if r := fidelity.Compare(m.Image(0, fidelity.DPI/72.0), want); r.OK() {
			t.Errorf("%s: not seen (%v)", name, r)
		}
	}
	mutate("a line moved", func(marks []canvas.Mark) []canvas.Mark {
		t := marks[texts[2]].(canvas.Text) //nolint:errcheck // texts are the Text marks
		t.Y += 3.6
		marks[texts[2]] = t
		return marks
	})
	mutate("a run left out", func(marks []canvas.Mark) []canvas.Mark {
		return append(marks[:texts[3]:texts[3]], marks[texts[3]+1:]...)
	})
	mutate("a colour changed", func(marks []canvas.Mark) []canvas.Mark {
		b := marks[boxes[0]].(canvas.Box) //nolint:errcheck // boxes are the Box marks
		b.FillColor.R, b.FillColor.B = b.FillColor.B, b.FillColor.R
		marks[boxes[0]] = b
		return marks
	})
}
