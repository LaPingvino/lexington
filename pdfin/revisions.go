package pdfin

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/LaPingvino/lexington/lex"
)

// A revised script names its revision sets in two places: the title page
// lists them with their dates ("Blue Revisions - 10/31/06", "Pink Pages
// 3/21/03", "Production Draft (White) 3/19/03"), and a changed page names
// its set in its header ("BILLIONS - 2nd Yellow Revisions - 02/09/15",
// "CK 310 "December 19" 2nd Blue Pages 11.17.19", "… (Pink Revisions)
// 3-21-03", "ATLANTA - … - YELLOW - 03/30/16"). The lines with a mark (*)
// on a page are in its header's set; on a page without one, in the
// latest set known.

// revisionWords are a set's names: the colours with an ordinal before
// them (2nd Blue, Second Blue, Double White), and names the title page's
// list gave.
type revisionWords struct {
	words string // the alternatives, for a pattern
	a, b  *regexp.Regexp
	c     *regexp.Regexp
}

const (
	revOrdinal = `(?:(?:\d+(?:st|nd|rd|th)|second|third|fourth|fifth|sixth|double|triple)\s+)?`
	// a date: 10/31/06, 3-21-03, 11.17.19, March 30, 2016, 2016-03-30
	revDate = `(\d{4}-\d{1,2}-\d{1,2}|\d{1,2}[/.-]\d{1,2}[/.-]\d{2,4}|` +
		`(?:jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\.?\s+\d{1,2}(?:st|nd|rd|th)?\s*,?\s*\d{4})`
)

// newRevisionWords knows the colours and the names given.
func newRevisionWords(names ...string) revisionWords {
	var alts []string
	for _, c := range lex.RevisionColorWords() {
		alts = append(alts, strings.ReplaceAll(regexp.QuoteMeta(c), " ", `[\s-]+`))
	}
	for _, n := range names {
		if lex.RevisionColor(n) == "" {
			alts = append(alts, regexp.QuoteMeta(strings.ToLower(n)))
		}
	}
	w := `(` + revOrdinal + `(?:` + strings.Join(alts, "|") + `))`
	return revisionWords{
		words: w,
		// Blue Revisions - 10/31/06, Green Production Draft 11.17.19, (Pink Revisions) 3-21-03
		a: regexp.MustCompile(`(?i)(?:^|[^\pL\d])` + w + `\s+(?:(?:production|shooting|prod\.?)\s+)?` +
			`(?:revisions?|revs?\.|revised|pages|draft|script)(?:[^\pL]|$)\)?\s*[-–—:,]?\s*\(?` + revDate + `?`),
		// (FULL BLUE) 3-21-03, Production Draft (White) 3/19/03
		b: regexp.MustCompile(`(?i)\(\s*(?:full\s+)?` + w + `\s*\)\s*[-–—:,]?\s*` + revDate + `?`),
		// - YELLOW - 03/30/16, Full Pink - 01/08/15
		c: regexp.MustCompile(`(?i)(?:^|[-–—]|\bfull)\s*` + w + `\s*[-–—:]?\s*` + revDate),
	}
}

// find is the set a page's header (or a title page's line) names, the
// date it gives as written ("" none: dateOrder reads it), and where in
// text it is.
func (rw revisionWords) find(text string) (s lex.RevisionSet, date string, at []int, ok bool) {
	for _, re := range []*regexp.Regexp{rw.a, rw.b, rw.c} {
		m := re.FindStringSubmatchIndex(text)
		if m == nil {
			continue
		}
		s.Name = revisionTitle(text[m[2]:m[3]])
		if m[4] >= 0 {
			date = text[m[4]:m[5]]
		}
		return s, date, m[:2], true
	}
	return s, "", nil, false
}

// decoration is what a title page's list puts around its sets: *FULLY
// COLLATED*.
var decoration = regexp.MustCompile(`\*[^*]*\*`)

// originalDraft is the first issue, White, on a title page's list that
// does not name its colour: Production Draft - 12/12/14.
var originalDraft = regexp.MustCompile(`(?i)^(?:production|shooting|final)\s+(?:draft|script)\s*[-–—:]?\s*` + revDate + `$`)

// listed is the set a line of the title page's list is, and its date as
// written: the whole line one (but for its decoration), else ok false.
// A Production Draft of no colour is White if original.
func (rw revisionWords) listed(text string, original bool) (s lex.RevisionSet, date string, ok bool) {
	t := strings.TrimSpace(decoration.ReplaceAllString(text, ""))
	s, date, at, ok := rw.find(t)
	if !ok {
		if m := originalDraft.FindStringSubmatch(t); m != nil && original {
			return lex.RevisionSet{Name: lex.RevisionColors[0]}, m[1], true
		}
		return s, "", false
	}
	rest := strings.TrimSpace(t[:at[0]] + " " + t[at[1]:])
	rest = strings.TrimFunc(rest, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	switch {
	case rest == "", strings.EqualFold(rest, "full"):
	case at[0] > 0 && strings.HasPrefix(t[at[0]:], "(") && draftWords.MatchString(rest): // Production Draft (White)
	default:
		return s, "", false
	}
	return s, date, true
}

var draftWords = regexp.MustCompile(`(?i)^(?:(?:production|shooting|final|prod\.?)\s+)?(?:draft|script)$`)

// revisionTitle is a set's name as the script gives it, in title case:
// GOLDENROD is Goldenrod, 2ND BLUE 2nd Blue.
func revisionTitle(name string) string {
	words := strings.Fields(name)
	for i, w := range words {
		r := []rune(strings.ToLower(w))
		if unicode.IsLetter(r[0]) {
			r[0] = unicode.ToUpper(r[0])
		}
		words[i] = string(r)
	}
	return strings.Join(words, " ")
}

// revisionRank is a set's place in the order of the colours (White to
// Cherry, then Tan, Ivory and the others; then their second round), -1
// for a name of no colour.
func revisionRank(name string) int {
	c := lex.RevisionColor(name)
	if c == "" {
		return -1
	}
	pos := -1
	for i, x := range append(append([]string(nil), lex.RevisionColors...), lex.OtherRevisionColors...) {
		if x == c {
			pos = i
		}
	}
	round := 1
	for _, w := range strings.Fields(lex.RevisionKey(name)) {
		if len(w) > 2 && w[0] >= '1' && w[0] <= '9' && !unicode.IsDigit(rune(w[1])) {
			round = int(w[0] - '0')
		}
	}
	return round*100 + pos
}

// dateOrder is how a file writes its sets' dates: 1/12/26 is 12 January
// month first, as American scripts write it, and 1 December day first,
// as Lexington's revision header does by default (lex.DefaultDateLayout).
type dateOrder struct {
	layout   string // the layout the file's writer names (Lexington's), tried first
	dayFirst bool
}

var (
	monthFirstLayouts = []string{"1/2/06", "1/2/2006"}
	dayFirstLayouts   = []string{"2/1/06", "2/1/2006"}
	otherLayouts      = []string{"2006/1/2", "January 2 2006", "Jan 2 2006", "Jan/ 2 2006"}
)

// date is a set's date as written (10/31/06, 3-21-03, 11.17.19, March
// 30th, 2016, 2016-03-30) read in the order, else the other way round; zero if it
// cannot be read.
func (o dateOrder) date(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	if o.layout != "" {
		if d, err := time.Parse(o.layout, strings.TrimSpace(s)); err == nil {
			return d
		}
	}
	s = strings.Join(strings.Fields(strings.ReplaceAll(s, ",", " ")), " ")
	s = ordinalDay.ReplaceAllString(s, "$1")
	s = septDay.ReplaceAllString(s, "Sep$1")
	s = strings.NewReplacer("-", "/", ".", "/").Replace(s)
	first, second := monthFirstLayouts, dayFirstLayouts
	if o.dayFirst {
		first, second = second, first
	}
	for _, l := range slices.Concat(first, second, otherLayouts) {
		if d, err := time.Parse(l, s); err == nil {
			return d
		}
	}
	return time.Time{}
}

// septDay is September as some write it short: Sept. 7.
var septDay = regexp.MustCompile(`(?i)\bsept(\.?\s)`)

var ordinalDay = regexp.MustCompile(`(\d)(?:st|nd|rd|th)\b`)

// numericDate is a date of numbers alone, day and month in either order.
var numericDate = regexp.MustCompile(`(?:^|[^\d./-])(\d{1,2})[/.-](\d{1,2})[/.-](?:\d{4}|\d{2})(?:[^\d./-]|$)`)

// lexingtonCreator is the Creator Lexington's PDFs name, with the layout
// of their revision dates where they print any (pdf.NewFpdf).
var lexingtonCreator = regexp.MustCompile(`^Lexington(?:\b.*; revision dates (.+))?`)

// writer is the program a PDF names as its writer: its Creator and
// Producer.
type writer struct{ creator, producer string }

// lexingtonHeader is Lexington's revision header, as it prints it by
// default (lex.DefaultRevisionHeader), with the page's number after it.
var lexingtonHeader = regexp.MustCompile(`^[\pL\d ]+ Revision – \d\d/\d\d/\d\d(?:\s+\S+\.)?$`)

// creatorOf is the PDF's Creator, Lexington for one written before
// Lexington named itself there: no Creator, gofpdf's Producer (FPDF),
// and Lexington's own header on a page (headers).
func (w writer) creatorOf(headers []string) string {
	if w.creator != "" || !strings.HasPrefix(w.producer, "FPDF") {
		return w.creator
	}
	for _, h := range headers {
		if lexingtonHeader.MatchString(strings.TrimSpace(h)) {
			return "Lexington"
		}
	}
	return ""
}

// readDateOrder is the order a file's dates are in, by its evidence: the
// layout Lexington's Creator names; a date on its title page or in a
// page's header (texts) that reads only one way (13/12/26 is day first)
// settles it for all; else the order that puts its sets' dates (each
// set's name and its date as written) in their colours' order (seq's,
// else the WGA's); else the writer's: Lexington's own day first, all
// else month first.
func readDateOrder(texts []string, sets [][2]string, seq lex.RevisionSequence, creator string) dateOrder {
	var o dateOrder
	m := lexingtonCreator.FindStringSubmatch(strings.TrimSpace(creator))
	if m != nil {
		o.layout = m[1]
	}
	dayOnly, monthOnly := oneWay(texts)
	switch {
	case dayOnly && !monthOnly:
		o.dayFirst = true
		return o
	case monthOnly && !dayOnly:
		return o
	}
	month, day := setInversions(sets, seq, dateOrder{}), setInversions(sets, seq, dateOrder{dayFirst: true})
	switch {
	case day < month:
		o.dayFirst = true
	case month < day:
	default:
		o.dayFirst = m != nil
	}
	return o
}

// oneWay tells whether the texts have a date of numbers that reads only
// day first (13/12/26), and one that reads only month first (12/13/26).
func oneWay(texts []string) (dayFirst, monthFirst bool) {
	for _, t := range texts {
		for _, d := range numericDate.FindAllStringSubmatch(t, -1) {
			a, errA := strconv.Atoi(d[1])
			b, errB := strconv.Atoi(d[2])
			if errA != nil || errB != nil {
				continue
			}
			dayFirst = dayFirst || a > 12 && b >= 1 && b <= 12
			monthFirst = monthFirst || b > 12 && a >= 1 && a <= 12
		}
	}
	return dayFirst, monthFirst
}

// setInversions counts the pairs of sets whose dates, read in order o,
// go against their colours' order: Pink dated before Blue.
func setInversions(sets [][2]string, seq lex.RevisionSequence, o dateOrder) int {
	n := 0
	for i, a := range sets {
		for _, b := range sets[i+1:] {
			da, db := o.date(a[1]), o.date(b[1])
			if da.IsZero() || db.IsZero() || da.Equal(db) {
				continue
			}
			if c := colourOrder(seq, a[0], b[0]); c != 0 && (c < 0) != da.Before(db) {
				n++
			}
		}
	}
	return n
}

// colourOrder compares two sets by their colours: in seq's order where
// it has both, else in the colours' own; 0 where it cannot tell.
func colourOrder(seq lex.RevisionSequence, a, b string) int {
	if ia, ib := seq.Index(a), seq.Index(b); ia >= 0 && ib >= 0 && len(seq.Colors) > 0 {
		return cmp.Compare(ia, ib)
	}
	if ra, rb := revisionRank(a), revisionRank(b); ra >= 0 && rb >= 0 {
		return cmp.Compare(ra, rb)
	}
	return 0
}

// revisionSets are the sets a script names: the title page's and the
// pages' headers', one each, oldest first.
type revisionSets struct {
	sets  []lex.RevisionSet
	seq   lex.RevisionSequence // the order, before the colours' own
	dates map[string][]string  // a set's (key's) dates as written, in turn, until dated reads them
}

// addDated takes in a set as add does, with its date as written (date):
// dated reads it once all are known.
func (r *revisionSets) addDated(s lex.RevisionSet, date string) string {
	k := lex.RevisionKey(s.Name)
	if r.dates == nil {
		r.dates = map[string][]string{}
	}
	if date != "" && !slices.Contains(r.dates[k], date) {
		r.dates[k] = append(r.dates[k], date)
	}
	return r.add(s)
}

// written are the sets' names with their dates as written, those that
// have one (the first).
func (r *revisionSets) written() [][2]string {
	var out [][2]string
	for _, s := range r.sets {
		if d := r.dates[lex.RevisionKey(s.Name)]; len(d) > 0 {
			out = append(out, [2]string{s.Name, d[0]})
		}
	}
	return out
}

// dated reads the sets' dates as written in order o, where they have
// none: the first that reads (the title page's "Sept. 7, 1999", else a
// header's 9/7/99).
func (r *revisionSets) dated(o dateOrder) {
	for i, s := range r.sets {
		for _, d := range r.dates[lex.RevisionKey(s.Name)] {
			if !r.sets[i].Date.IsZero() {
				break
			}
			r.sets[i].Date = o.date(d)
		}
	}
}

// add takes in a set, the name it is known by: the one it had first (a
// header's GOLDENROD is the title page's Goldenrod), its date filled in.
func (r *revisionSets) add(s lex.RevisionSet) string {
	k := lex.RevisionKey(s.Name)
	for i, x := range r.sets {
		if lex.RevisionKey(x.Name) == k {
			if x.Date.IsZero() {
				r.sets[i].Date = s.Date
			}
			return x.Name
		}
	}
	r.sets = append(r.sets, s)
	return s.Name
}

// ordered puts the sets in their order: by date, those of one day (or
// without one) by colour, else as they came.
func (r *revisionSets) ordered() {
	before := func(a, b lex.RevisionSet) bool {
		if !a.Date.IsZero() && !b.Date.IsZero() && !a.Date.Equal(b.Date) {
			return a.Date.Before(b.Date)
		}
		return colourOrder(r.seq, a.Name, b.Name) < 0
	}
	for i := 1; i < len(r.sets); i++ { // stable, and it keeps a list's order where it says nothing
		for j := i; j > 0 && before(r.sets[j], r.sets[j-1]); j-- {
			r.sets[j], r.sets[j-1] = r.sets[j-1], r.sets[j]
		}
	}
}

// used are the sets, with those the lines are in that are not among
// them (the placeholder's), in order; nil for none.
func (r *revisionSets) used(s lex.Screenplay) []lex.RevisionSet {
	for _, l := range s {
		if l.Revision != "" {
			r.add(lex.RevisionSet{Name: l.Revision})
		}
	}
	r.ordered()
	return r.sets
}

// latest is the name of the latest set, "" without one but White (the
// first issue, whose lines have no mark).
func (r *revisionSets) latest() string {
	if len(r.sets) == 0 {
		return ""
	}
	last := r.sets[len(r.sets)-1].Name
	if len(r.sets) == 1 && strings.EqualFold(last, lex.RevisionColors[0]) {
		return ""
	}
	return last
}

// header is what a changed page's header says: its set, the set's date
// as written ("" none), the page number on its line ("" none), and the
// line's text.
type header struct {
	set               lex.RevisionSet
	date, label, text string
}

// pageHeader is the page's header, and the page without its line: a
// line at the page's top or foot.
func pageHeader(ls []line, rw revisionWords) (h header, rest []line, ok bool) {
	for i, l := range ls {
		if !(i < 3 || i >= len(ls)-3) || runningKey(l) == "" {
			continue
		}
		t := l.text()
		if s, date, at, ok := rw.find(t); ok {
			return header{s, date, headerLabel(l, t, at), t}, append(append([]line(nil), ls[:i]...), ls[i+1:]...), true
		}
	}
	return header{}, ls, false
}
