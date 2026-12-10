package pdfin

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LaPingvino/inquire/pdfread"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/pdf"
)

// pagesSource is a script of some seven pages, each paragraph with its
// own token (S3P2: scene 3's second) and words of its own (lines alike
// at the pages' tops would be running headers); scene 7 on a page of
// its own.
func pagesSource(scenes int) string {
	var b strings.Builder
	b.WriteString("Title: Pages\nAuthor: Someone\n\n")
	for k := 1; k <= scenes; k++ {
		if k == 7 || k == 8 {
			b.WriteString("===\n\n")
		}
		fmt.Fprintf(&b, "INT. ROOM %d - DAY #%d#\n\n", k, k)
		for j := 1; j <= 3; j++ {
			fmt.Fprintf(&b, "S%dP%d %s\n\n", k, j, prose(k*3+j, 45))
		}
		fmt.Fprintf(&b, "ANNA\nS%dD1 This is room %d. I remember the light. We used to run here.\n\n", k, k)
	}
	return b.String()
}

var proseWords = strings.Fields("anna walks along the wall and counts windows one by one as if each could tell her " +
	"something new about house people who lived here before long ago when garden was still green rain " +
	"falls quietly on roof kitchen smells of bread mother calls from stairs nobody answers clock ticks")

// prose is n words of text of its own for seed.
func prose(seed, n int) string {
	w := make([]string, n)
	x := seed*7919 + 13
	for i := range w {
		x = (x*1103515245 + 12345) % 2147483648
		w[i] = proseWords[x/65536%len(proseWords)]
	}
	return strings.Join(w, " ") + "."
}

// revisedPages are pagesSource's pages locked, then Blue changes: five
// paragraphs in scene 4 (its page grows an A-page), scene 7 omitted (its
// page says only OMITTED), one paragraph of scene 10 rewritten.
func revisedPages(t *testing.T, only bool) (file string, s lex.Screenplay, w *pdf.PDFWriter) {
	t.Helper()
	src := pagesSource(12)
	lock := (&pdf.PDFWriter{}).LockPages(fountain.ParseLines(fountain.Scene, strings.NewReader(src)))
	at, end := strings.Index(src, "INT. ROOM 7 - DAY"), strings.Index(src, "===\n\nINT. ROOM 8 - DAY")
	omitted, ok := fountain.OmitScene(src[at:end])
	if !ok {
		t.Fatal("scene 7 not omitted")
	}
	src = src[:at] + omitted + src[end:]
	var extra strings.Builder
	for n := 1; n <= 5; n++ {
		fmt.Fprintf(&extra, "XA%d Something new happens here and it goes on for a while: the windows rattle, "+
			"the door opens by itself and a cold wind comes in from the garden, where nothing has grown for years.\n\n", n)
	}
	at = strings.Index(src, "S4P2")
	src = src[:at] + extra.String() + src[at:]
	s = fountain.ParseLines(fountain.Scene, strings.NewReader(src))
	for k := range s {
		if changedRow(s[k]) {
			s[k].Revision = "Blue"
		}
	}
	revs := &lex.Revisions{PagesOnly: only, Sets: []lex.RevisionSet{
		{Name: "White"}, {Name: "Blue", Date: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)}}}
	file = filepath.Join(t.TempDir(), "revised.pdf")
	w = &pdf.PDFWriter{OutputFile: file, Lock: &lock, Revisions: revs}
	if err := w.Write(nil, s); err != nil {
		t.Fatal(err)
	}
	return file, s, w
}

// changedRow: a row revisedPages changes (the OMITTED heading, as it is
// written and read).
func changedRow(l lex.Line) bool {
	c := l.Contents
	return strings.HasPrefix(c, "XA") || strings.HasPrefix(c, "S10P2") || strings.HasPrefix(c, lex.Omitted)
}

func readPagesOf(t *testing.T, file string) (lex.Screenplay, []PrintedPage) {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	s, _, pages, err := ReadPages(f, st.Size(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	plain, _, err := ReadRevisions(f, st.Size(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s, plain) {
		t.Error("ReadPages reads another text than ReadRevisions")
	}
	return s, pages
}

// checkRows: the pages' rows run in order over the whole screenplay,
// each starting with its first printed line and ending with its last.
func checkRows(t *testing.T, file string, s lex.Screenplay, pages []PrintedPage) {
	t.Helper()
	printed, err := pdfread.Pages(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(printed) != len(pages) {
		t.Fatalf("%d pages, %d printed", len(pages), len(printed))
	}
	for i, p := range pages {
		before := pages[max(i-1, 0)]
		if p.Number != i+1 || p.From > p.To || p.To > len(s) || i > 0 && (p.From < before.From || p.From > before.To) {
			t.Errorf("page %d (%s): rows %d-%d after %d-%d", i+1, p.Label, p.From, p.To, before.From, before.To)
			continue
		}
		if p.Title {
			continue
		}
		var text []string // its printed lines but the header
		for _, l := range printed[i] {
			if l.Y > 0.9 {
				text = append(text, strings.Fields(l.Text)[0])
			}
		}
		var rows []string
		for _, r := range s[p.From:p.To] {
			if r.Type != lex.TypeEmpty && r.Type != lex.TypeNewPage {
				rows = append(rows, r.Contents)
			}
		}
		if len(rows) == 0 || !strings.Contains(rows[0], text[0]) || !strings.Contains(rows[len(rows)-1], text[len(text)-1]) {
			t.Errorf("page %s: rows %q … , printed %q … %q", p.Label, rows[:min(len(rows), 1)], text[0], text[len(text)-1])
		}
	}
	if last := pages[len(pages)-1]; last.To != len(s) {
		t.Errorf("the last page ends at row %d of %d", last.To, len(s))
	}
}

func TestReadPagesRevised(t *testing.T) {
	file, src, w := revisedPages(t, true)
	s, pages := readPagesOf(t, file)
	var want []string // the revised pages' numbers, as the writer gives them
	for _, p := range w.Pages(src) {
		if p.Revision != "" {
			want = append(want, p.Label)
		}
	}
	var labels []string
	for _, p := range pages {
		labels = append(labels, p.Label)
	}
	aPage := func(l string) bool { return strings.HasSuffix(l, "A") }
	if !slices.Equal(labels, want) || !slices.ContainsFunc(labels, aPage) {
		t.Fatalf("labels %q, want %q with an A-page", labels, want)
	}
	checkRows(t, file, s, pages)
	date := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	marked := map[int]bool{}
	omitted := 0
	for _, p := range pages {
		if p.Title || p.Set.Name != "Blue" || !p.Set.Date.Equal(date) {
			t.Errorf("page %s: %+v, want a Blue page of %s", p.Label, p, date.Format(time.DateOnly))
		}
		heading := slices.ContainsFunc(s[p.From:p.To], func(l lex.Line) bool { return l.Contents == "OMITTED #7#" })
		if p.Omitted {
			omitted++
		}
		if p.Omitted != heading {
			t.Errorf("page %s: omitted %v, its rows %v", p.Label, p.Omitted, s[p.From:p.To])
		}
		for _, r := range p.Marked {
			if r < p.From || r >= p.To || marked[r] {
				t.Errorf("page %s (rows %d-%d): row %d marked", p.Label, p.From, p.To, r)
			}
			marked[r] = true
		}
	}
	if omitted != 1 {
		t.Errorf("%d OMITTED pages, want 1", omitted)
	}
	// the marked rows: the changed ones, and they only
	n := 0
	for k, l := range s {
		changed := changedRow(l)
		if changed {
			n++
		}
		if changed != marked[k] {
			t.Errorf("row %d %.20q: marked %v", k, l.Contents, marked[k])
		}
	}
	if n != 7 {
		t.Errorf("%d changed rows read, want 7", n)
	}
}

// The whole script: its title page, and every page.
func TestReadPagesWhole(t *testing.T) {
	file, _, _ := revisedPages(t, false)
	s, pages := readPagesOf(t, file)
	if len(pages) < 8 || !pages[0].Title || pages[0].From != 0 || pages[0].Label != "" {
		t.Fatalf("pages %+v", pages[:min(len(pages), 2)])
	}
	checkRows(t, file, s, pages)
	blue := 0
	for _, p := range pages[1:] {
		if p.Title || p.Label == "" && p.Number > 2 {
			t.Errorf("page %d: %+v", p.Number, p)
		}
		if p.Set.Name == "Blue" {
			blue++
		}
	}
	if blue < 3 {
		t.Errorf("%d Blue pages", blue)
	}
}

func TestPageFacts(t *testing.T) {
	lineOf := func(texts ...string) line {
		var l line
		for i, t := range texts {
			l.Runs = append(l.Runs, run{X: float64(i), End: float64(i) + 0.5, Text: t})
		}
		return l
	}
	for _, c := range []struct {
		lines []line
		want  bool
	}{
		{[]line{lineOf("OMITTED")}, true},
		{[]line{lineOf("12-13", "OMITTED", "12-13")}, true},
		{[]line{lineOf("OMITTED", "#7#")}, true},
		{[]line{lineOf("SCENES 12-14 OMITTED")}, true},
		{[]line{lineOf("(OMITTED)"), lineOf("14 OMITTED 14 *")}, true},
		{[]line{lineOf("OMITTED", "#7#"), lineOf("She runs.")}, false},
		{[]line{lineOf("SHE OMITTED IT")}, false},
		{nil, false},
	} {
		if got := omittedPage(c.lines); got != c.want {
			t.Errorf("%v: omitted %v", c.lines, got)
		}
	}
	rw := newRevisionWords()
	for text, want := range map[string]string{
		"Blue Revision – 15/12/26 12A.":                              "12A",
		"SHOW - 2nd Yellow Revisions - 02/09/15 *FULLY COLLATED* 9.": "9",
		"Blue Rev. 10/31/06":                                         "",
		"Blue Rev. 10/31/06 (70A-71.)":                               "70A-71",
		"CK 310 Green Production Draft 11.17.19":                     "",
	} {
		l := lineOf(text)
		_, _, at, ok := rw.find(text)
		if !ok {
			t.Fatalf("%q: no set", text)
		}
		if got := headerLabel(l, text, at); got != want {
			t.Errorf("%q: label %q, want %q", text, got, want)
		}
	}
	if got := headerLabel(lineOf("12.", "Blue Rev. 10/31/06"), "12. Blue Rev. 10/31/06", []int{4, 22}); got != "12" {
		t.Errorf("a number before the header: %q", got)
	}
}

// Revised pages only whose first page is an A-page of new paragraphs
// alone (centred enough to pass for a title page): a numbered revision
// header says it is a page of the script.
func TestReadPagesFirstNotTitle(t *testing.T) {
	src := pagesSource(12)
	white := fountain.ParseLines(fountain.Scene, strings.NewReader(src))
	lock := (&pdf.PDFWriter{}).LockPages(white)
	start := white[lex.LocatePages(white, &lock)[3].Row].Contents // page 4's first row
	var extra strings.Builder
	for n := 1; n <= 5; n++ {
		fmt.Fprintf(&extra, "XA%d Something new happens here and it goes on for a while: the windows rattle, "+
			"the door opens by itself and a cold wind comes in from the garden, where nothing has grown for years.\n\n", n)
	}
	at := strings.Index(src, start) // before it: a page of new paragraphs alone after page 3
	src = src[:at] + extra.String() + src[at:]
	s := fountain.ParseLines(fountain.Scene, strings.NewReader(src))
	for k := range s {
		if strings.HasPrefix(s[k].Contents, "XA") {
			s[k].Revision = "Blue"
		}
	}
	file := filepath.Join(t.TempDir(), "revised.pdf")
	revs := &lex.Revisions{PagesOnly: true, Sets: []lex.RevisionSet{{Name: "White"}, {Name: "Blue"}}}
	if err := (&pdf.PDFWriter{OutputFile: file, Lock: &lock, Revisions: revs}).Write(nil, s); err != nil {
		t.Fatal(err)
	}
	_, pages := readPagesOf(t, file)
	if len(pages) != 1 {
		t.Fatalf("%d pages, want an A-page alone", len(pages))
	}
	for _, p := range pages {
		if p.Title || p.Label == "" || p.Set.Name != "Blue" {
			t.Errorf("page %d: %+v", p.Number, p)
		}
	}
}
