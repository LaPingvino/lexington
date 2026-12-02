package pdfin

import (
	"regexp"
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
	// a date: 10/31/06, 3-21-03, 11.17.19, March 30, 2016
	revDate = `(\d{1,2}[/.-]\d{1,2}[/.-]\d{2,4}|(?:jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\.?\s+\d{1,2}(?:st|nd|rd|th)?\s*,?\s*\d{4})`
)

// newRevisionWords knows the colours and the names given.
func newRevisionWords(names ...string) revisionWords {
	var alts []string
	for _, cs := range [][]string{lex.RevisionColors, lex.OtherRevisionColors} {
		for _, c := range cs {
			alts = append(alts, strings.ToLower(c))
		}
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

// find is the set a page's header (or a title page's line) names, and
// where in text it is.
func (rw revisionWords) find(text string) (s lex.RevisionSet, at []int, ok bool) {
	for _, re := range []*regexp.Regexp{rw.a, rw.b, rw.c} {
		m := re.FindStringSubmatchIndex(text)
		if m == nil {
			continue
		}
		s.Name = revisionTitle(text[m[2]:m[3]])
		if m[4] >= 0 {
			s.Date = revisionDate(text[m[4]:m[5]])
		}
		return s, m[:2], true
	}
	return s, nil, false
}

// decoration is what a title page's list puts around its sets: *FULLY
// COLLATED*.
var decoration = regexp.MustCompile(`\*[^*]*\*`)

// originalDraft is the first issue, White, on a title page's list that
// does not name its colour: Production Draft - 12/12/14.
var originalDraft = regexp.MustCompile(`(?i)^(?:production|shooting|final)\s+(?:draft|script)\s*[-–—:]?\s*` + revDate + `$`)

// listed is the set a line of the title page's list is: the whole line
// one (but for its decoration), else ok false.
// A Production Draft of no colour is White if original.
func (rw revisionWords) listed(text string, original bool) (s lex.RevisionSet, ok bool) {
	t := strings.TrimSpace(decoration.ReplaceAllString(text, ""))
	s, at, ok := rw.find(t)
	if !ok {
		if m := originalDraft.FindStringSubmatch(t); m != nil && original {
			return lex.RevisionSet{Name: lex.RevisionColors[0], Date: revisionDate(m[1])}, true
		}
		return s, false
	}
	rest := strings.TrimSpace(t[:at[0]] + " " + t[at[1]:])
	rest = strings.TrimFunc(rest, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	switch {
	case rest == "", strings.EqualFold(rest, "full"):
	case at[0] > 0 && strings.HasPrefix(t[at[0]:], "(") && draftWords.MatchString(rest): // Production Draft (White)
	default:
		return s, false
	}
	return s, true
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

// revisionKey is what two names of one set have alike: 2nd Blue and
// Second Blue, Double White and 2nd White.
func revisionKey(name string) string {
	words := strings.Fields(strings.ToLower(name))
	for i, w := range words {
		switch w {
		case "second", "double":
			words[i] = "2nd"
		case "third", "triple":
			words[i] = "3rd"
		case "fourth":
			words[i] = "4th"
		case "fifth":
			words[i] = "5th"
		case "sixth":
			words[i] = "6th"
		}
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
	for _, w := range strings.Fields(revisionKey(name)) {
		if len(w) > 2 && w[0] >= '1' && w[0] <= '9' && !unicode.IsDigit(rune(w[1])) {
			round = int(w[0] - '0')
		}
	}
	return round*100 + pos
}

// revisionDate reads a set's date as an American script writes it
// (month first), else day first; zero if it cannot.
func revisionDate(s string) time.Time {
	s = strings.Join(strings.Fields(strings.ReplaceAll(s, ",", " ")), " ")
	s = ordinalDay.ReplaceAllString(s, "$1")
	s = strings.NewReplacer("-", "/", ".", "/").Replace(s)
	for _, l := range []string{"1/2/06", "1/2/2006", "2/1/06", "2/1/2006", "January 2 2006", "Jan 2 2006", "Jan/ 2 2006"} {
		if d, err := time.Parse(l, s); err == nil {
			return d
		}
	}
	return time.Time{}
}

var ordinalDay = regexp.MustCompile(`(\d)(?:st|nd|rd|th)\b`)

// revisionSets are the sets a script names: the title page's and the
// pages' headers', one each, oldest first.
type revisionSets struct {
	sets []lex.RevisionSet
}

// add takes in a set, the name it is known by: the one it had first (a
// header's GOLDENROD is the title page's Goldenrod), its date filled in.
func (r *revisionSets) add(s lex.RevisionSet) string {
	k := revisionKey(s.Name)
	for i, x := range r.sets {
		if revisionKey(x.Name) == k {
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
		ra, rb := revisionRank(a.Name), revisionRank(b.Name)
		return ra >= 0 && rb >= 0 && ra < rb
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

// pageHeader is the set a page's header names, and the page without that
// line: a line at the page's top or foot.
func pageHeader(ls []line, rw revisionWords) (lex.RevisionSet, []line, bool) {
	for i, l := range ls {
		if !(i < 3 || i >= len(ls)-3) || runningKey(l) == "" {
			continue
		}
		if s, _, ok := rw.find(l.text()); ok {
			return s, append(append([]line(nil), ls[:i]...), ls[i+1:]...), true
		}
	}
	return lex.RevisionSet{}, ls, false
}
