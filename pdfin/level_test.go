package pdfin

import (
	"math"
	"testing"
)

// A born-digital script's pages stand where they were set: only a scan's
// are levelled.
func TestLevelOnlyScans(t *testing.T) {
	var ls []line
	for p := 1; p <= 8; p++ {
		off := 0.0
		if p%2 == 0 {
			off = -0.4
		}
		for k := range 10 {
			ls = append(ls, ln(p, 1+float64(k)/6, at(1.5+off, "A line of action, long enough.")))
		}
	}
	for _, l := range levelPages(ls) {
		if l.Page%2 == 0 && l.x() != 1.1 {
			t.Fatalf("page %d moved to %.2f", l.Page, l.x())
		}
	}
	for i := range ls {
		ls[i].scanned = true
	}
	for _, l := range levelPages(ls) {
		if l.x() < 1.45 || l.x() > 1.55 {
			t.Fatalf("page %d at %.2f, not levelled", l.Page, l.x())
		}
	}
}

// A scan whose two sides stand alike is left as it is, whatever a page's
// own leftmost lines are: headings numbered left of the action, a page
// of talk.
func TestLevelSidesAlike(t *testing.T) {
	var ls []line
	for p := 1; p <= 8; p++ {
		y := 1.0
		add := func(x float64, text string) {
			ls = append(ls, line{Page: p, Y: y, Runs: []run{at(x, text)}, scanned: true})
			y += 1.0 / 6
		}
		add(0.9, "12 INT. A ROOM - NIGHT")
		add(0.9, "13 EXT. A YARD - DAY")
		for range 8 {
			if p == 3 {
				add(2.5, "Words of a long speech, said.")
			} else {
				add(1.5, "A line of action, long enough.")
			}
		}
	}
	var want []float64
	for _, l := range ls {
		want = append(want, l.x())
	}
	for i, l := range levelPages(ls) {
		if l.x() != want[i] {
			t.Fatalf("page %d moved to %.2f", l.Page, l.x())
		}
	}
}

// A scanned page laid a little crooked on the copier, 0.2" off the
// others, is moved back to where they stand; its columns with it.
func TestLevelDrift(t *testing.T) {
	var ls []line
	for p := 1; p <= 8; p++ {
		off := 0.0
		if p == 3 || p == 6 {
			off = 0.2
		}
		y := 1.0
		for range 4 {
			for _, r := range []run{at(1.5+off, "A line of action, long enough."), at(3.7+off, "ANNA"),
				at(2.5+off, "Words of a speech, said.")} {
				ls = append(ls, line{Page: p, Y: y, Runs: []run{r}, scanned: true})
				y += 1.0 / 6
			}
		}
	}
	for _, l := range levelPages(ls) {
		if x := l.x(); math.Abs(x-1.5) > 0.01 && math.Abs(x-3.7) > 0.01 && math.Abs(x-2.5) > 0.01 {
			t.Fatalf("page %d: a line at %.2f", l.Page, x)
		}
	}
}
