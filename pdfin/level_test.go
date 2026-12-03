package pdfin

import "testing"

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
