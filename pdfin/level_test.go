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

// A scan's title page, its lines centred, stays where it is when the
// pages after it are put level.
func TestLevelKeepsTitlePage(t *testing.T) {
	var ls []line
	for _, x := range []float64{3.5, 3.0, 3.7, 3.2, 3.6, 2.9, 3.4, 3.3, 3.1} {
		w := 2 * (4.25 - x)
		ls = append(ls, line{Page: 1, Y: 1 + float64(len(ls))/3, Runs: []run{{X: x, End: x + w, Text: "A TITLE"}}, scanned: true})
	}
	for p := 2; p <= 9; p++ {
		y := 1.0
		for range 10 {
			x := 1.5
			if p >= 6 {
				x = 1.7
			}
			ls = append(ls, line{Page: p, Y: y, Runs: []run{at(x, "A line of action, long enough.")}, scanned: true})
			y += 1.0 / 6
		}
	}
	for _, l := range levelPages(ls) {
		if l.Page == 1 && l.Runs[0].X+l.Runs[0].End != 8.5 {
			t.Fatalf("the title page moved: %.2f", l.x())
		}
	}
}

// A scan whose columns stand an inch apart (action, speech, names), one
// page copied a whole column to the right: its action, the wide lines,
// says where it goes, not its speech laid over the others' names.
func TestLevelDriftInch(t *testing.T) {
	var ls []line
	for p := 1; p <= 8; p++ {
		off := 0.0
		if p == 5 {
			off = 0.95
		}
		y := 1.0
		for range 4 {
			for _, r := range []run{at(1.5+off, "A line of action that runs on to the right margin."),
				at(3.5+off, "ANNA"), at(2.5+off, "Words of a speech, said.")} {
				ls = append(ls, line{Page: p, Y: y, Runs: []run{r}, scanned: true})
				y += 1.0 / 6
			}
		}
	}
	for _, l := range levelPages(ls) {
		if x := l.x(); math.Abs(x-1.5) > 0.01 && math.Abs(x-3.5) > 0.01 && math.Abs(x-2.5) > 0.01 {
			t.Fatalf("page %d: a line at %.2f", l.Page, x)
		}
	}
}

// A page of talk an inch off (no action to say which column is which)
// moves no further than a drift.
func TestLevelTalkPageStays(t *testing.T) {
	var ls []line
	for p := 1; p <= 8; p++ {
		y := 1.0
		for k := range 12 {
			r := at(1.5, "A line of action that runs on to the right margin.")
			switch {
			case p == 4 && k%2 == 0:
				r = at(3.5, "ANNA")
			case p == 4:
				r = at(2.5, "Words of a speech, said.")
			case k%3 == 1:
				r = at(3.5, "ANNA")
			case k%3 == 2:
				r = at(2.5, "Words of a speech, said.")
			}
			ls = append(ls, line{Page: p, Y: y, Runs: []run{r}, scanned: true})
			y += 1.0 / 6
		}
	}
	for _, l := range levelPages(ls) {
		if l.Page == 4 && l.x() != 3.5 && l.x() != 2.5 {
			t.Fatalf("the page of talk moved: a line at %.2f", l.x())
		}
	}
}
