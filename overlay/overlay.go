// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

// Package overlay puts revised pages back over the version they revise,
// as a binder takes them (docs/REVISED-PAGES.md): only the pages that
// changed went out, each with its printed number (12, 12A, 12-13), its
// set and its marked lines; laid over the version they were made
// against, they give the whole script as it is now.
//
// A page is placed by its text first: aligned with the base element by
// element (scriptdiff's elements, as Compare and Merge read them), it
// replaces the span of base elements its text covers. Its number decides
// only order and ties, and places a page that has no text in common with
// the base (all new) beside its neighbours. The base's own pages (Break:
// where each printed page of it starts, from its lock or its layout) say
// where a page with new text at its edge starts and what an OMITTED page
// or a range label ("12-13") takes out, where they agree with the pages'
// text. A seam that neither the text nor the base's pages settle is
// flagged, never silently guessed: the Report says so, page by page.
package overlay

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Page is a revised page as read.
type Page struct {
	// Label is its number as printed ("12", "12A", "12-13"; "" none).
	Label string
	// Set is the revision set its header names ("" none).
	Set string
	// Omitted: it says only OMITTED (its text, if any, the omitted
	// scenes' headings).
	Omitted bool
	// Text is its text as the script's (Fountain): its elements.
	Text string
	// Marked are its lines with a revision's mark, from 0.
	Marked []int
	// JoinedBefore and JoinedAfter: its first (last) element runs on
	// from the page before (into the page after) in the file, read as
	// one element on both.
	JoinedBefore, JoinedAfter bool
}

// Break is where a printed page of the base starts: its label, the line
// of the base's text (from 0) and the word in that line (as
// strings.Fields counts them; 0 at its start).
type Break struct {
	Label      string
	Line, Word int
}

// Options say how the texts are read, and what was chosen for a page.
type Options struct {
	// IsHeading tells a scene heading's line (as scriptdiff's).
	IsHeading func(string) bool
	// Key is an element as compared ("" an element the pages cannot
	// carry: kept where it is). nil: its words as they are.
	Key func(string) string
	// Carry is the text for a base element a page's changed element
	// takes the place of (the base's notes kept). nil: the page's.
	Carry func(base, page string) string
	// Body is where the base's text to lay pages over ends (nil: all).
	Body func(string) int
	// Breaks are the base's printed pages, in order (nil: not known).
	// They are used where the pages' text agrees with them.
	Breaks []Break
	// Locked: the breaks are the base's locked pages (the pages revised
	// pages are printed against), used unless the pages' text disagrees.
	Locked bool
	// Place are the places chosen for pages (by index in pages): a
	// Report's PageReport.Choice, or Skip.
	Place map[int]int
	// SameReading tells whether a base element and a page's are the same
	// text read two ways (a format's heading order, case, wrapping,
	// CONT'D, scene numbers). nil: FormatSame.
	SameReading func(base, page string) bool
	// KeepBase are the page elements changed but not marked whose base
	// text is kept (by page and element: Unmarked.Page, Unmarked.Elem).
	KeepBase map[[2]int]bool
}

// Skip leaves a page out (Options.Place).
const Skip = -1

// Seam is how an edge of a page's span was settled.
type Seam int

const (
	SeamFits    Seam = iota // the text, a neighbouring page or the base's pages say where it is
	SeamGuessed             // new text at the edge: where it starts in the base is a guess
	SeamNone                // the page is not placed
)

// Problem is why a page is flagged, as bits.
type Problem int

const (
	// Weak: too little of its text was found in the base.
	Weak Problem = 1 << iota
	// Unsure: a seam is guessed (SeamGuessed).
	Unsure
	// OutOfOrder: its label comes before the page before it in the
	// file, or its text stands where its label does not.
	OutOfOrder
	// Unplaced: nothing tells where it goes; left out.
	Unplaced
	// CutUnknown: it takes text out (OMITTED, a range label), but what
	// it takes out cannot be told; nothing taken out.
	CutUnknown
	// Elsewhere: it was placed in another span than where its text fits
	// best (another page holds that one).
	Elsewhere
	// UnmarkedChange: an element differs from the base's without a
	// mark, in a set that marks its changes (Unmarked): its text taken.
	UnmarkedChange
)

// Unmarked is a page's element that differs from the base's, unmarked
// where the set marks its changes: the page's text is taken, unless kept
// (Options.KeepBase).
type Unmarked struct {
	Page, Elem int    // the page's index and its element's
	Base, Text string // the base's text and the page's
	Kept       bool   // the base's kept
}

// PageReport is what was done with a page.
type PageReport struct {
	Page    int // its index in the pages
	Label   string
	Set     string
	Omitted bool
	// Confidence is the share of its elements found in the base (as they
	// are or changed); 1 for an OMITTED page whose cut is known.
	Confidence float64
	// Before and After are its seams.
	Before, After Seam
	Problems      Problem
	// Skipped: left out (chosen, or Unplaced).
	Skipped bool
	// Choices are the places it could go, in the base's order; Choice is
	// the one taken (Options.Place takes another).
	Choices, Choice int
	// From and To are the base's bytes it replaces (From == To: put in
	// there, nothing replaced).
	From, To int
	// At and End are the result's bytes of what it put in.
	At, End int
	// Unmarked are its unmarked changes.
	Unmarked []Unmarked
}

// Flagged tells whether the page is to be looked at before it is taken.
func (r PageReport) Flagged() bool { return r.Problems != 0 }

// Mark is a marked line of the result.
type Mark struct {
	Line int // from 0
	Set  string
}

// Report says how the pages went over the base.
type Report struct {
	Pages []PageReport // in the pages' order
	Marks []Mark       // the result's marked lines, in order
	// BreaksUsed: the base's pages agreed with the pages' text, and
	// settled seams and cuts.
	BreaksUsed bool
}

// Overlay lays the pages over base, in their order: the base with each
// page's span replaced by the page's text, and the Report.
func Overlay(base string, pages []Page, o Options) (string, Report) {
	if o.Key == nil {
		o.Key = func(s string) string { return strings.Join(strings.Fields(s), " ") }
	}
	ov := newOverlay(base, pages, o)
	ov.splitJoined()
	ov.align()
	ov.locateBreaks()
	ov.settle()
	return ov.emit()
}

// labelOrder compares two labels' first pages: -1, 0, 1; ok false when
// either has no number.
func labelOrder(a, b string) (int, bool) {
	la, oka := parseLabel(a)
	lb, okb := parseLabel(b)
	if !oka || !okb {
		return 0, false
	}
	return la.first.compare(lb.first), true
}

// pageNum is a page's number: 12, and its letters ("A", "aA").
type pageNum struct {
	n      int
	suffix string
}

// compare orders page numbers as a binder has them: 12, 12aA, 12A,
// 12AA, 12B, 13 (a small letter before the capital).
func (a pageNum) compare(b pageNum) int {
	if c := cmp.Compare(a.n, b.n); c != 0 {
		return c
	}
	ra, rb := []rune(a.suffix), []rune(b.suffix)
	for i := 0; i < len(ra) && i < len(rb); i++ {
		if c := cmp.Compare(suffixRank(ra[i]), suffixRank(rb[i])); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(ra), len(rb))
}

func suffixRank(r rune) int {
	switch {
	case r >= 'a' && r <= 'z':
		return int(r-'a') * 2
	case r >= 'A' && r <= 'Z':
		return int(r-'A')*2 + 1
	}
	return 100 + int(r)
}

// label is a page's label read: its first and last page ("12-13").
type label struct{ first, last pageNum }

func parseLabel(s string) (label, bool) {
	s = strings.TrimSpace(s)
	a, b, found := strings.Cut(s, "-")
	if !found {
		a, b, found = strings.Cut(s, "–")
	}
	first, ok := parseNum(a)
	if !ok {
		return label{}, false
	}
	l := label{first, first}
	if found {
		if last, ok := parseNum(b); ok {
			l.last = last
		}
	}
	return l, true
}

func parseNum(s string) (pageNum, bool) {
	s = strings.TrimSpace(s)
	i := 0
	n := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		n = n*10 + int(s[i]-'0')
		i++
	}
	if i == 0 {
		return pageNum{}, false
	}
	return pageNum{n, s[i:]}, true
}

// next tells whether b is the page right after a when no page is
// between them: 12 then 13 or 12A, 12A then 12B or 13.
func (a pageNum) next(b pageNum) bool {
	if b.n == a.n+1 && b.suffix == "" {
		return true
	}
	return b.n == a.n && b.suffix == nextSuffix(a.suffix)
}

func nextSuffix(s string) string {
	if s == "" {
		return "A"
	}
	r := []rune(s)
	last := r[len(r)-1]
	if last >= 'A' && last < 'Z' {
		r[len(r)-1] = last + 1
		return string(r)
	}
	return "" // none that follows by its letters alone
}

// sortedBy sorts xs by key, stably.
func sortedBy[T any](xs []T, key func(T) int) []T {
	slices.SortStableFunc(xs, func(a, b T) int { return cmp.Compare(key(a), key(b)) })
	return xs
}

// Partial tells whether pages are some of a script's pages only, by
// their labels: they start after its second page, or a page is missing
// between two of them (a whole script runs 1, 2, 3 … with its A-pages).
func Partial(pages []Page) bool {
	var prev *label
	for _, p := range pages {
		l, ok := parseLabel(p.Label)
		if !ok {
			continue
		}
		if prev == nil && l.first.n > 2 || prev != nil && !prev.last.next(l.first) {
			return true
		}
		prev = &l
	}
	return false
}

// Labels are the pages' labels for a sentence: runs of pages one after
// the other as one ("30–31"), the first most of them, "…" after.
func Labels(pages []Page, most int) []string {
	var out []string
	runFrom, runTo := "", ""
	var last *label
	flush := func() {
		if runFrom == "" {
			return
		}
		if runTo != "" {
			out = append(out, runFrom+"–"+runTo)
		} else {
			out = append(out, runFrom)
		}
		runFrom, runTo = "", ""
	}
	for _, p := range pages {
		l, ok := parseLabel(p.Label)
		switch {
		case !ok:
			continue
		case last != nil && runFrom != "" && l.first == l.last && l.first.suffix == "" && last.last.suffix == "" &&
			last.first == last.last && l.first.n == last.last.n+1:
			runTo = p.Label
		default:
			flush()
			runFrom = p.Label
		}
		last = &l
	}
	flush()
	if len(out) > most {
		out = append(out[:most], "…")
	}
	return out
}

// FormatSame tells whether two elements are the same text read two
// ways: the same words in the same order once case, punctuation,
// wrapping, CONT'D, scene numbers and forcing marks are set aside; a
// scene heading's words in any order (a format's heading slots: "INT.
// ROOM - DAY", "ROOM - INT/DAY").
func FormatSame(a, b string, isHeading func(string) bool) bool {
	norm := func(s string) ([]string, bool) {
		var out []string
		heading := strings.HasPrefix(strings.TrimSpace(s), ".")
		for i, l := range strings.Split(s, "\n") {
			l = strings.TrimSpace(l)
			if i == 0 && isHeading != nil && isHeading(l) {
				heading = true
			}
			l = numberMark.ReplaceAllString(l, " ")
			l = contdMark.ReplaceAllString(l, " ")
			for _, w := range strings.FieldsFunc(strings.ToLower(l), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
				out = append(out, w)
			}
		}
		return out, heading
	}
	wa, ha := norm(a)
	wb, hb := norm(b)
	if ha || hb {
		slices.Sort(wa)
		slices.Sort(wb)
	}
	return slices.Equal(wa, wb)
}

var (
	numberMark = regexp.MustCompile(`#[^#\s]+#`)
	contdMark  = regexp.MustCompile(`(?i)\(\s*(cont'?d|cont\.|continued|more)\s*\)|\b(cont'?d)\b`)
)
