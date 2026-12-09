package cli

import (
	"bytes"
	"context"
	"fmt"
	"image"
	pngenc "image/png"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/report"
)

// Lines lay a script out as Write's PDF prints it: as many pages, the
// name once in dual dialogue or not (its labels a row of their own).
func TestLinesAsThePDF(t *testing.T) {
	var b strings.Builder
	b.WriteString("Title: Side by Side\n\n")
	for i := range 40 {
		fmt.Fprintf(&b, "INT. ROOM %d - DAY\n\nThey talk at once.\n\n", i)
		for range 3 {
			b.WriteString("ANNA (ENGLISH)\nI said it first, and I will say it again until you hear it.\n\n" +
				"ANNA (ESPERANTO) ^\nMi diris gxin unue, kaj mi diros gxin denove gxis vi auxdos.\n\n")
		}
	}
	s := fountain.Parse(nil, strings.NewReader(b.String()))
	conf := filepath.Join(t.TempDir(), "none.toml") // (none: the defaults)
	pages := map[bool]int{}
	for _, once := range []bool{false, true} {
		o := Options{ConfigFile: conf, DualNames: once}
		lines, err := Lines(context.Background(), s, o)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		body := false
		for _, l := range lines {
			switch {
			case l.PageBreak && body:
				n++
			case l.PageBreak:
			case l.Block == "":
				if !body {
					n++
				}
				body = true
			}
		}
		var d canvas.Drawing
		o.To, o.Output, o.Record = "pdf", filepath.Join(t.TempDir(), "t.pdf"), &d
		if err := Write(context.Background(), s, o); err != nil {
			t.Fatal(err)
		}
		if want := len(d.Pages) - 1; n != want { // (the title page)
			t.Errorf("name once %v: Lines have %d pages, the PDF %d", once, n, want)
		}
		pages[once] = n
	}
	if pages[true] == pages[false] {
		t.Errorf("the name once takes as many pages as twice (%d): the test tells nothing", pages[true])
	}
}

// Pages, Lines and the PDF count the same pages for a script with
// storyboard frames: each of them makes its PDF with the pictures.
func TestPagesWithPictures(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 200, 300))
	var png bytes.Buffer
	if err := pngenc.Encode(&png, img); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for i := range 12 {
		fmt.Fprintf(&b, "INT. ROOM %d - DAY\n\nShe opens the door.\n[[board: frame.png]]\n\n", i)
	}
	s := fountain.ParseLines(fountain.Scene, strings.NewReader(b.String()))
	pics := map[string][]byte{"frame.png": png.Bytes()}
	o := Options{ConfigFile: filepath.Join(t.TempDir(), "none.toml"), Pictures: pics}
	pages, err := Pages(s, o)
	if err != nil {
		t.Fatal(err)
	}
	var d canvas.Drawing
	w := o
	w.To, w.Output, w.Record = "pdf", filepath.Join(t.TempDir(), "t.pdf"), &d
	if err = Write(context.Background(), s, w); err != nil {
		t.Fatal(err)
	}
	if len(pages) != len(d.Pages) || len(d.Pages) < 3 {
		t.Errorf("Pages counts %d pages, the PDF has %d", len(pages), len(d.Pages))
	}
	// a report's scenes on the pages the PDF prints them on
	r, err := Report(s, o, report.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if last := r.Scenes[len(r.Scenes)-1].Page; last < len(d.Pages)-1 {
		t.Errorf("the report has the last scene on page %d of %d", last, len(d.Pages))
	}
}
