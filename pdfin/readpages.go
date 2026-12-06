package pdfin

import (
	"io"
	"math"
	"slices"
	"strings"

	"github.com/LaPingvino/lexington/lex"
)

// PrintedPage is what a page of the PDF says of itself beside its text:
// its number as printed, the revision set its header names, whether it
// is an OMITTED page, and the rows of the screenplay its text went into.
// Revised pages (only the changed pages of a script, a set's name and
// date in their header) are put back over the version they revise by
// these.
type PrintedPage struct {
	// Number is the page in the PDF, from 1 (a page without text: the
	// one after the page before).
	Number int
	// Title is the title page (its rows the title's).
	Title bool
	// Label is the page's number as printed, without its full stop:
	// "12", "12A", "12-13"; "" where it has none.
	Label string
	// Set is the revision set its header names ("Blue", its date if the
	// header gives one, else the date the PDF gives the set elsewhere);
	// without a header, the set its marked lines' colour is; Name "" for
	// none.
	Set lex.RevisionSet
	// Omitted is a page that says only OMITTED ("12-13 OMITTED"): text
	// taken out, the page kept so that the numbers after it stay.
	Omitted bool
	// From and To are its rows, [From, To): from the first row its text
	// went into up to where the next page's text begins (the blank lines
	// between, and a forced break's, are the page's before them). Where
	// an element runs on across the break (a paragraph or speech joined
	// back), the two pages share its row. A page without text has From
	// == To, where the next page's rows begin.
	From, To int
	// Marked are its rows with a revision's mark, in order: a row shared
	// with the page before or after, only if its own part of it is
	// marked.
	Marked []int
}

// ReadPages reads the screenplay in a PDF as ReadRevisions does, the
// same text and sets, with each page's facts (PrintedPage), in the PDF's
// order.
func ReadPages(r io.ReaderAt, size int64, opts Options) (lex.Screenplay, []lex.RevisionSet, []PrintedPage, error) {
	pages, width, err := readPages(r, size, opts)
	if err != nil {
		return nil, nil, nil, err
	}
	return classifyPages(opts, pages, width)
}

// sheets gather the pages' facts while classify reads them.
type sheets struct {
	pages []PrintedPage
	at    map[int]int // a PDF page's number: its index in pages
}

func newSheets(pages [][]line) *sheets {
	sh := &sheets{pages: make([]PrintedPage, len(pages)), at: map[int]int{}}
	n := 0
	for i, p := range pages {
		if len(p) > 0 {
			n = p[0].Page
		} else {
			n++
		}
		sh.pages[i].Number = n
		sh.at[n] = i
	}
	return sh
}

// headerLabel is the page number on a header's line (text): the last
// word after the set's name and date (at), or the line's first where
// that is a run of its own ("12.   Blue Rev. 10/31/06"); not a number
// before the set ("CK 310 Green Production Draft 11.17.19", an
// episode's).
func headerLabel(l line, text string, at []int) string {
	if f := strings.Fields(text[at[1]:]); len(f) > 0 && pageNumber.MatchString(f[len(f)-1]) {
		return pageLabel(f[len(f)-1])
	}
	if f := strings.Fields(text[:at[0]]); len(f) > 0 && pageNumber.MatchString(f[0]) &&
		strings.TrimSpace(l.Runs[0].Text) == f[0] {
		return pageLabel(f[0])
	}
	return ""
}

// pageLabel is a page number as the label: "(12.)" is 12, "12. 12."
// (the number twice on its line) 12.
func pageLabel(t string) string {
	f := strings.Fields(t)
	if len(f) == 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Trim(f[0], "()"), ".")
}

// runningLabel is the page number at a running header's or footer's end
// ("SHOW - Production Draft 12."), "" if none.
func runningLabel(l line) string {
	f := strings.Fields(l.text())
	if len(f) < 2 || !pageNumber.MatchString(f[len(f)-1]) {
		return ""
	}
	return pageLabel(f[len(f)-1])
}

// omittedPage: the page's lines (cleanPage's) say only OMITTED, with
// scene numbers ("12-13 OMITTED 12-13", "SCENES 12-14 OMITTED").
func omittedPage(ls []line) bool {
	if len(ls) == 0 {
		return false
	}
	for _, l := range ls {
		var words []string
		for _, w := range strings.Fields(strings.ToUpper(l.text())) {
			w = strings.Trim(w, "().:")
			switch {
			case w == "", w == "SCENE", w == "SCENES", marginNumber.MatchString(w), revisionMark.MatchString(w),
				strings.HasPrefix(w, "#") && strings.HasSuffix(w, "#"):
				continue
			}
			words = append(words, w)
		}
		if len(words) != 1 || words[0] != lex.Omitted {
			return false
		}
	}
	return true
}

// rows sets each page's rows (From, To, Marked) in out: the rows its
// body lines went into (owner, as they were before blanksBefore moved
// them to at), the title page's first title rows.
func (sh *sheets) rows(out lex.Screenplay, body []line, owner, at []int, title int) {
	o := sh.owned(body, owner, at)
	if title > 0 {
		o.lo[0], o.hi[0] = 0, at[title-1]
	}
	next := len(out)
	for p := len(sh.pages) - 1; p >= 0; p-- {
		pg := &sh.pages[p]
		if o.hi[p] < 0 {
			pg.From, pg.To = next, next
			continue
		}
		pg.From, pg.To = o.lo[p], max(o.hi[p]+1, next)
		next = o.lo[p]
	}
	for p := range sh.pages {
		pg := &sh.pages[p]
		for r := pg.From; r < pg.To; r++ {
			if out[r].Revision != "" && (o.marked[[2]int{p, r}] || !o.shared(r, p)) {
				pg.Marked = append(pg.Marked, r)
			}
		}
	}
}

// owned are the rows the pages' lines went into.
type owned struct {
	lo, hi []int           // each page's first and last (hi -1: none)
	owners map[int][]int   // a row: the pages whose lines went into it
	marked map[[2]int]bool // a page and a row: a line of the page in it has a mark
}

func (sh *sheets) owned(body []line, owner, at []int) owned {
	n := len(sh.pages)
	o := owned{lo: make([]int, n), hi: make([]int, n), owners: map[int][]int{}, marked: map[[2]int]bool{}}
	for p := range n {
		o.lo[p], o.hi[p] = math.MaxInt, -1
	}
	for i, l := range body {
		p, ok := sh.at[l.Page]
		if !ok || i >= len(owner) || owner[i] < 0 || owner[i] >= len(at) {
			continue
		}
		r := at[owner[i]]
		o.lo[p], o.hi[p] = min(o.lo[p], r), max(o.hi[p], r)
		if k := o.owners[r]; !slices.Contains(k, p) {
			o.owners[r] = append(k, p)
		}
		if l.revised {
			o.marked[[2]int{p, r}] = true
		}
	}
	return o
}

// shared: a page other than p has lines in row r.
func (o owned) shared(r, p int) bool {
	return slices.ContainsFunc(o.owners[r], func(q int) bool { return q != p })
}

// empty sets the pages' rows where no body was read: all at the end of
// out, the title page's the title's.
func (sh *sheets) empty(out lex.Screenplay, title int) {
	for p := range sh.pages {
		sh.pages[p].From, sh.pages[p].To = len(out), len(out)
	}
	if title > 0 {
		sh.pages[0].From, sh.pages[0].To = 0, title
	}
}

// dates gives each page's set the date sets know it by, where its
// header gave none.
func (sh *sheets) dates(sets []lex.RevisionSet) {
	for p := range sh.pages {
		s := &sh.pages[p].Set
		if s.Name == "" || !s.Date.IsZero() {
			continue
		}
		for _, x := range sets {
			if lex.RevisionKey(x.Name) == lex.RevisionKey(s.Name) {
				s.Date = x.Date
			}
		}
	}
}
