package pdfin

import (
	"strings"
	"testing"
	"time"

	"github.com/LaPingvino/lexington/lex"
)

// The forms of a changed page's header that shooting scripts print.
func TestRevisionHeaders(t *testing.T) {
	rw := newRevisionWords("Lavender")
	for text, want := range map[string]string{
		"Blue Rev. 10/31/06":      "Blue 2006-10-31",
		"Tan Revisions - 11/2/06": "Tan 2006-11-02",
		"SHOW - 2nd Yellow Revisions - 02/09/15 *FULLY COLLATED* 9.": "2nd Yellow 2015-02-09",
		`SHOW 310 "Title" 2nd Blue Pages 11.17.19 5.`:                "2nd Blue 2019-11-17",
		`SHOW 310 "Title" Green Production Draft 11.17.19 2.`:        "Green 2019-11-17",
		"Show - FINAL PROD. DRAFT (YELLOW Revisions) 3-24-03 34.":    "Yellow 2003-03-24",
		"Show - RUN-THRU DRAFT (FULL BLUE) 3-21-03 2.":               "Blue 2003-03-21",
		`SHOW - EP #102 - "Title" - YELLOW - 03/30/16 6.`:            "Yellow 2016-03-30",
		"Yellow Draft: 03/30/16":                                     "Yellow 2016-03-30",
		"GOLDENROD Revisions 3-31-03 16A.":                           "Goldenrod 2003-03-31",
		"Double White Revisions":                                     "Double White 0001-01-01",
		"Ivory Rev. (12/1/26)":                                       "Ivory 2026-12-01",
		"Golden Rod Revisions 6/15/07":                               "Golden Rod 2007-06-15",
		"RED Rev. 1/2/08":                                            "Red 2008-01-02",
		"Grey Pages 1/2/03":                                          "Grey 2003-01-02",
		"Lavender Revisions - March 3, 2027":                         "Lavender 2027-03-03",
	} {
		s, _, ok := rw.find(text)
		if got := s.Name + " " + s.Date.Format("2006-01-02"); !ok || got != want {
			t.Errorf("%q: %q (%v), want %q", text, got, ok, want)
		}
	}
	for _, text := range []string{"BLUE VELVET", "Show - RUN-THRU DRAFT 3-21-03 2.", "Second Draft - 4/5/06", "Puce Revisions - 1/2/03"} {
		if s, _, ok := rw.find(text); ok {
			t.Errorf("%q read as %q", text, s.Name)
		}
	}
}

// A title page's list of the sets, a changed page's header, and the
// marked lines on pages with and without one.
func TestRevisionSets(t *testing.T) {
	const step = 1.0 / 6
	title := []line{
		ln(1, 3.0, at(3.4, "BISCUITS")),
		ln(1, 3.5, at(3.65, "Written by")),
		ln(1, 3.8, at(3.6, "Anna Smith")),
		ln(1, 6.0, at(4.5, "*FULLY COLLATED* Pink Revisions - 11/13/06")),
		ln(1, 6.2, at(4.5, "Tan Revisions - 11/20/06")),
		ln(1, 6.4, at(1.0, "Biscuit Films"), at(4.5, "Blue Pages 10/31/06")),
		ln(1, 6.6, at(4.5, "Production Draft (White) 10/23/06")),
		ln(1, 9.0, at(1.0, "anna@example.com")),
		ln(1, 9.2, at(1.0, "May 2026")),
	}
	page2 := []line{
		ln(2, 0.5, at(1.0, "BISCUITS - PINK Revisions - 11/13/06"), at(7.0, "2.")),
		ln(2, 1.0, at(1.5, "INT. HOUSE - DAY")),
		ln(2, 1.0+2*step, at(1.5, "Anna sits."), at(7.78, "*")),
		ln(2, 1.0+3*step, at(1.5, "She smiles.")),
	}
	page3 := []line{
		ln(3, 0.5, at(7.0, "3.")),
		ln(3, 1.0, at(1.5, "She eats."), at(7.78, "*")),
	}
	s, sets := classifiedRevisions([][]line{title, page2, page3}, 8.5, scenePrefix, nil, lex.RevisionSequences[0], lex.ParenMergeNever)
	var got []string
	for _, l := range s {
		row := string(l.Type) + ": " + l.Contents
		if l.Revision != "" {
			row += " {" + l.Revision + "}"
		}
		got = append(got, row)
	}
	want := []string{
		"titlepage: ", "Title: BISCUITS", "Credit: Written by", "Author: Anna Smith",
		"Revisions: *FULLY COLLATED* Pink Revisions - 11/13/06",
		"Revisions: Tan Revisions - 11/20/06",
		"Contact: Biscuit Films",
		"Revisions: Blue Pages 10/31/06",
		"Revisions: Production Draft (White) 10/23/06",
		"Contact: anna@example.com", "Draft date: May 2026", "newpage: ",
		"scene: INT. HOUSE - DAY", "empty: ",
		"action: Anna sits. She smiles. {Pink}", "empty: ",
		"action: She eats. {Tan}",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	var names []string
	for _, st := range sets {
		names = append(names, st.Name+" "+st.Date.Format("01/02/06"))
	}
	if g, w := strings.Join(names, ", "), "White 10/23/06, Blue 10/31/06, Pink 11/13/06, Tan 11/20/06"; g != w {
		t.Errorf("sets %s, want %s", g, w)
	}

	// without a list or a header: the placeholder, Blue, among the sets
	s, sets = classifiedRevisions([][]line{page2[1:], page3}, 8.5, scenePrefix, nil, lex.RevisionSequences[0], lex.ParenMergeNever)
	if s[len(s)-1].Revision != "Blue" || len(sets) != 1 || sets[0].Name != "Blue" {
		t.Errorf("placeholder: %+v, sets %+v", s, sets)
	}
	// an order of one's own: its colour named in a header
	studio := lex.RevisionSequence{Key: "studio", Colors: []string{"White", "Puce"}, Rounds: lex.RoundWords["Second"]}
	puce := append([]line{ln(2, 0.5, at(1.0, "SHOW - Puce Revisions - 1/2/08"), at(7.0, "2."))}, page2[1:]...)
	if s, sets = classifiedRevisions([][]line{puce, page3}, 8.5, scenePrefix, nil, studio, lex.ParenMergeNever); s[len(s)-3].Revision != "Puce" ||
		s[len(s)-1].Revision != "Puce" || len(sets) != 1 {
		t.Errorf("Puce: %+v, sets %+v", s, sets)
	}
	// in the BBC's order, Pink
	bbc, _ := lex.RevisionSequenceOf("bbc")
	if s, _ = classifiedRevisions([][]line{page2[1:], page3}, 8.5, scenePrefix, nil, bbc, lex.ParenMergeNever); s[len(s)-1].Revision != "Pink" {
		t.Errorf("BBC placeholder: %q", s[len(s)-1].Revision)
	}
}

// Sets of one day are in their colours' order; a header's set the list
// lacks takes its place by date.
func TestRevisionOrder(t *testing.T) {
	var r revisionSets
	d := func(s string) time.Time { return revisionDate(s) }
	for _, s := range []lex.RevisionSet{
		{Name: "Tan", Date: d("10/30/07")}, {Name: "Cherry", Date: d("10/30/07")}, {Name: "White", Date: d("10/23/06")},
		{Name: "2nd White"}, {Name: "Goldenrod"},
	} {
		r.add(s)
	}
	r.add(lex.RevisionSet{Name: "Blue", Date: d("10/31/06")})
	if n := r.add(lex.RevisionSet{Name: "Second White", Date: d("1/1/08")}); n != "2nd White" {
		t.Errorf("Second White is %q", n)
	}
	r.ordered()
	var names []string
	for _, s := range r.sets {
		names = append(names, s.Name)
	}
	if g, w := strings.Join(names, ", "), "White, Blue, Goldenrod, Cherry, Tan, 2nd White"; g != w {
		t.Errorf("order %s, want %s", g, w)
	}
	if r.latest() != "2nd White" {
		t.Errorf("latest %q", r.latest())
	}
	for in, want := range map[string]string{"3-21-03": "2003-03-21", "31/10/06": "2006-10-31", "March 30th, 2016": "2016-03-30",
		"11.17.19": "2019-11-17", "1/2/2015": "2015-01-02"} {
		if got := revisionDate(in).Format("2006-01-02"); got != want {
			t.Errorf("date %q: %s, want %s", in, got, want)
		}
	}
}

// A script's own mark in the right margin ("+", "#") marks a revision as
// a star does, where it stands at one place on three lines or more; once
// or twice it is a stray mark, as is a letter there, and a scan's speck.
func TestOtherMarginMarks(t *testing.T) {
	const step = 1.0 / 6
	page := func(n int, mark string, lines int) []line {
		var ls []line
		for i := range lines {
			y := 1.0 + float64(4*i)*step
			ls = append(ls, ln(n, y, at(1.5, "INT. HOUSE - DAY")), ln(n, y+2*step, at(1.5, "Anna sits."), at(7.78, mark)))
		}
		return ls
	}
	revised := func(pages ...[]line) (n int, text string) {
		s, _ := classifiedRevisions(pages, 8.5, scenePrefix, nil, lex.RevisionSequences[0], lex.ParenMergeNever)
		for _, l := range s {
			if l.Revision != "" {
				n++
			}
			text += l.Contents + "\n"
		}
		return n, text
	}
	for _, mark := range []string{"+", "#", "•"} {
		if n, text := revised(page(1, mark, 2), page(2, mark, 1)); n != 3 || strings.Contains(text, mark) {
			t.Errorf("%q on three lines: %d revised\n%s", mark, n, text)
		}
		if n, text := revised(page(1, mark, 2)); n != 0 || !strings.Contains(text, mark) {
			t.Errorf("%q on two lines: %d revised\n%s", mark, n, text)
		}
	}
	for _, mark := range []string{"x", "7", "."} {
		if n, _ := revised(page(1, mark, 3)); n != 0 {
			t.Errorf("%q: %d revised", mark, n)
		}
	}
	// (nor a glyph the text has more often: an OCR layer's "•" for dots)
	dots := append(page(1, "•", 3), ln(1, 9.0, at(1.5, "Well•• I don•t know••")))
	if n, _ := revised(dots); n != 0 {
		t.Errorf("dots: %d revised", n)
	}
	scan := page(1, "+", 4)
	for i := range scan {
		scan[i].scanned = true
	}
	if n, _ := revised(scan); n != 0 {
		t.Errorf("a scan's specks: %d revised", n)
	}
}
