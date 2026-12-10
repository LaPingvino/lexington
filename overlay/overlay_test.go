// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package overlay

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LaPingvino/inquire/pdfread"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/pdfin"
	"github.com/LaPingvino/lexington/scriptdiff"
)

// The synthetic sets (docs/REVISED-PAGES.md, Tests): a script printed
// locked (White), changed, its revised pages printed (Lexington's
// writer, as Accolade's Revised Pages PDF… prints them) and read back;
// laid over White they must give the changed script, its marks on the
// changed lines and only there.

// source is a script of some scenes, each paragraph with a token of
// its own (S3P2: scene 3's second) and words of its own; long makes one
// paragraph and one speech run over a page.
func source(scenes int) string {
	var b strings.Builder
	b.WriteString("Title: Pages\nAuthor: Someone\n\n")
	for k := 1; k <= scenes; k++ {
		if k == 7 || k == 8 {
			b.WriteString("===\n\n")
		}
		fmt.Fprintf(&b, "INT. ROOM %d - DAY #%d#\n\n", k, k)
		for j := 1; j <= 3; j++ {
			n := 45
			if k == 3 && j == 2 {
				n = 260
			}
			fmt.Fprintf(&b, "S%dP%d %s\n\n", k, j, prose(k*3+j, n))
		}
		n := 30
		if k == 9 {
			n = 300
		}
		fmt.Fprintf(&b, "ANNA\nS%dD1 This is room %d. %s\n\n", k, k, prose(k*5, n))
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

// change is a revision: the script changed, and the rows it marks.
type change struct {
	edit    func(t *testing.T, src string) string
	changed func(l lex.Line) bool
}

// revised prints white locked, then changed by c as revised pages only;
// the pages read back, and the base's printed pages (its lock, located).
func revised(t *testing.T, white string, c change) (blue string, pages []Page, breaks []Break) {
	t.Helper()
	ws := fountain.ParseLines(fountain.Scene, strings.NewReader(white))
	lock := (&pdf.PDFWriter{}).LockPages(ws)
	blue = c.edit(t, white)
	s := fountain.ParseLines(fountain.Scene, strings.NewReader(blue))
	for k := range s {
		if c.changed(s[k]) {
			s[k].Revision = "Blue"
		}
	}
	revs := &lex.Revisions{PagesOnly: true, Sets: []lex.RevisionSet{
		{Name: "White"}, {Name: "Blue", Date: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)}}}
	file := filepath.Join(t.TempDir(), "revised.pdf")
	if err := (&pdf.PDFWriter{OutputFile: file, Lock: &lock, Revisions: revs}).Write(nil, s); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	sp, _, printed, err := pdfin.ReadPages(f, st.Size(), pdfin.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if testing.Verbose() {
		pp, perr := pdfread.Pages(file)
		if perr != nil {
			t.Fatal(perr)
		}
		for _, p := range pp {
			for _, l := range p[:min(4, len(p))] {
				t.Logf("  %.80q", l.Text)
			}
			t.Log("  …")
		}
		for _, p := range printed {
			t.Logf("printed %d %q title %v rows %d-%d", p.Number, p.Label, p.Title, p.From, p.To)
		}
	}
	pages, err = PagesOf(sp, printed, writeFountain)
	if err != nil {
		t.Fatal(err)
	}
	for k, at := range lex.LocatePages(ws, &lock) {
		if at != lex.Missing && ws[at.Row].Source > 0 {
			breaks = append(breaks, Break{Label: lock.Pages[k].Label, Line: ws[at.Row].Source - 1, Word: at.Word})
		}
	}
	return blue, pages, breaks
}

func writeFountain(s lex.Screenplay) (string, error) {
	var b bytes.Buffer
	err := (&fountain.FountainWriter{}).Write(&b, s)
	return b.String(), err
}

var boneyardRe = regexp.MustCompile(`(?s)/\*.*?\*/`)

var numberRe = regexp.MustCompile(`\s*#[^#\s]+#\s*$`)

// testKey is an element as the tests compare it: its words, a heading's
// without a forced dot; "" for the boneyard and the title page.
func testKey(s string) string {
	if strings.HasPrefix(s, "/*") || strings.HasPrefix(s, "Title:") || strings.Trim(s, "= ") == "" {
		return ""
	}
	s = strings.TrimPrefix(s, ".")
	return strings.Join(strings.Fields(s), " ")
}

func testOptions(breaks []Break) Options {
	return Options{
		IsHeading: func(l string) bool { return strings.HasPrefix(l, "INT.") || strings.HasPrefix(l, ".") },
		Key:       testKey,
		Breaks:    breaks,
		Locked:    true,
	}
}

// checkResult: got is want under testKey, element by element; its marks
// are the changed rows' lines and only those.
func checkResult(t *testing.T, got, want string, rep Report, c change) {
	t.Helper()
	keys := func(s string) []string {
		var out []string
		for _, e := range scriptdiff.Split(boneyardRe.ReplaceAllString(s, ""), nil) {
			if k := testKey(e.Text); k != "" {
				out = append(out, k)
			}
		}
		return out
	}
	g, w := keys(got), keys(want)
	if !slices.Equal(g, w) {
		for _, r := range scriptdiff.Diff(elemsOf(w), elemsOf(g)) {
			if r.Kind != scriptdiff.Same {
				t.Errorf("kind %d:\n  want %.100q\n  got  %.100q", r.Kind, r.Old, r.New)
			}
		}
		t.Fatalf("the result is not the changed script")
	}
	lines := strings.Split(got, "\n")
	var marked []string
	for _, m := range rep.Marks {
		marked = append(marked, strings.TrimSpace(lines[m.Line]))
		if m.Set != "Blue" {
			t.Errorf("line %d marked %q", m.Line, m.Set)
		}
	}
	var changed []string
	for _, l := range fountain.ParseLines(fountain.Scene, strings.NewReader(want)) {
		if c.changed(l) {
			changed = append(changed, strings.TrimSpace(strings.TrimPrefix(l.Contents, ".")))
		}
	}
	norm := func(xs []string) []string {
		out := slices.Clone(xs)
		for i := range out {
			out[i] = strings.TrimPrefix(numberRe.ReplaceAllString(out[i], ""), ".")
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	if !slices.Equal(norm(marked), norm(changed)) {
		t.Errorf("marked:\n  %.60q\nchanged:\n  %.60q", norm(marked), norm(changed))
	}
}

func elemsOf(keys []string) []scriptdiff.Element {
	out := make([]scriptdiff.Element, len(keys))
	for i, k := range keys {
		out[i] = scriptdiff.Element{Text: k}
	}
	return out
}

// noFlags: every page placed, none flagged.
func noFlags(t *testing.T, rep Report) {
	t.Helper()
	for _, p := range rep.Pages {
		if p.Flagged() || p.Skipped {
			t.Errorf("page %q: problems %b, skipped %v, confidence %.2f, seams %d %d",
				p.Label, p.Problems, p.Skipped, p.Confidence, p.Before, p.After)
		}
	}
}

func labels(pages []Page) []string {
	var out []string
	for _, p := range pages {
		out = append(out, p.Label)
	}
	return out
}

func insertBefore(t *testing.T, src, at, text string) string {
	t.Helper()
	k := strings.Index(src, at)
	if k < 0 {
		t.Fatalf("%q not in the script", at)
	}
	return src[:k] + text + src[k:]
}

func replaceOnce(t *testing.T, src, old, new string) string {
	t.Helper()
	if !strings.Contains(src, old) {
		t.Fatalf("%q not in the script", old)
	}
	return strings.Replace(src, old, new, 1)
}

func prefixed(prefixes ...string) func(lex.Line) bool {
	return func(l lex.Line) bool {
		for _, p := range prefixes {
			if strings.HasPrefix(strings.TrimPrefix(l.Contents, "."), p) {
				return true
			}
		}
		return false
	}
}

// run lays the pages over white and checks the result.
func run(t *testing.T, c change, mod func([]Page, []Break) ([]Page, []Break)) ([]Page, Report) {
	t.Helper()
	white := source(12)
	blue, pages, breaks := revised(t, white, c)
	if mod != nil {
		pages, breaks = mod(pages, breaks)
	}
	got, rep := Overlay(white, pages, testOptions(breaks))
	t.Logf("pages %q, breaks used %v", labels(pages), rep.BreaksUsed)
	if testing.Verbose() {
		for i, p := range pages {
			t.Logf("page %d %q omitted %v joined %v %v marked %v:\n%s\n-> %+v",
				i, p.Label, p.Omitted, p.JoinedBefore, p.JoinedAfter, p.Marked, short(p.Text), rep.Pages[i])
		}
	}
	checkResult(t, got, blue, rep, c)
	return pages, rep
}

// A changed paragraph, a changed speech: plain pages.
func TestOverlayChanged(t *testing.T) {
	_, rep := run(t, changedSet, nil)
	noFlags(t, rep)
}

var changedSet = change{
	edit: func(t *testing.T, s string) string {
		s = replaceOnce(t, s, "S4P2 ", "S4P2 Rewritten: ")
		return replaceOnce(t, s, "S10D1 This is room 10.", "S10D1 This was room 10 once.")
	},
	changed: prefixed("S4P2", "S10D1"),
}

// Five new paragraphs: the page grows an A-page.
var aPageSet = change{
	edit: func(t *testing.T, s string) string {
		var extra strings.Builder
		for n := 1; n <= 5; n++ {
			fmt.Fprintf(&extra, "XA%d Something new happens here and it goes on for a while: the windows rattle, "+
				"the door opens by itself and a cold wind comes in from the garden, where nothing has grown for years.\n\n", n)
		}
		return insertBefore(t, s, "S4P2", extra.String())
	},
	changed: prefixed("XA"),
}

func TestOverlayAPage(t *testing.T) {
	c := aPageSet
	pages, rep := run(t, c, nil)
	if !slices.ContainsFunc(pages, func(p Page) bool { return strings.HasSuffix(p.Label, "A") }) {
		t.Errorf("no A-page: %q", labels(pages))
	}
	noFlags(t, rep)
}

// A scene omitted on its own page (OMITTED), and a page's text cut whole
// (a range label: 12-13).
var omittedSet = change{
	edit: func(t *testing.T, s string) string {
		at, end := strings.Index(s, "INT. ROOM 7 - DAY"), strings.Index(s, "===\n\nINT. ROOM 8 - DAY")
		omitted, ok := fountain.OmitScene(s[at:end])
		if !ok {
			t.Fatal("scene 7 not omitted")
		}
		return s[:at] + omitted + s[end:]
	},
	changed: prefixed(lex.Omitted),
}

func TestOverlayOmitted(t *testing.T) {
	c := omittedSet
	pages, rep := run(t, c, nil)
	if !slices.ContainsFunc(pages, func(p Page) bool { return p.Omitted }) {
		t.Errorf("no OMITTED page: %q", labels(pages))
	}
	noFlags(t, rep)
}

var rangeSet = change{
	edit: func(t *testing.T, s string) string {
		// scenes 5 and 6 cut whole: a page's text gone (and a word
		// changed before them)
		a, b := strings.Index(s, "INT. ROOM 5 "), strings.Index(s, "===\n\nINT. ROOM 7 ")
		s = s[:a] + s[b:]
		return replaceOnce(t, s, "S4D1 This is room 4.", "S4D1 This is room four.")
	},
	changed: prefixed("S4D1"),
}

func TestOverlayRangeLabel(t *testing.T) {
	c := rangeSet
	pages, rep := run(t, c, nil)
	if !slices.ContainsFunc(pages, func(p Page) bool { return strings.Contains(p.Label, "-") }) {
		t.Errorf("no range label: %q", labels(pages))
	}
	noFlags(t, rep)
}

// A paragraph and a speech over a page's end, changed on the revised
// page, their rest on a page that did not change.
var seamSet = change{
	edit: func(t *testing.T, s string) string {
		s = replaceOnce(t, s, "S3P2 ", "S3P2 Now: ")
		return replaceOnce(t, s, "S9D1 This is room 9.", "S9D1 This was room 9.")
	},
	changed: prefixed("S3P2", "S9D1"),
}

func TestOverlaySeamThroughSpeech(t *testing.T) {
	c := seamSet
	_, rep := run(t, c, nil)
	noFlags(t, rep)
}

// A page of new text only.
var allNewSet = change{
	edit: func(t *testing.T, s string) string {
		var extra strings.Builder
		for n := 1; n <= 14; n++ {
			fmt.Fprintf(&extra, "NEW%d A new paragraph comes in here, all of it, nothing like what was there before, "+
				"with lines enough to fill the page it is on.\n\n", n)
		}
		return insertBefore(t, s, "INT. ROOM 5 ", extra.String())
	},
	changed: prefixed("NEW"),
}

func TestOverlayAllNew(t *testing.T) {
	c := allNewSet
	_, rep := run(t, c, nil)
	noFlags(t, rep)
}

// Pages without labels: placed by their text, in the file's order.
func TestOverlayNoLabels(t *testing.T) {
	c := change{
		edit: func(t *testing.T, s string) string {
			s = replaceOnce(t, s, "S4P2 ", "S4P2 Rewritten: ")
			return replaceOnce(t, s, "S10P1 ", "S10P1 Rewritten: ")
		},
		changed: prefixed("S4P2", "S10P1"),
	}
	run(t, c, func(ps []Page, _ []Break) ([]Page, []Break) {
		for i := range ps {
			ps[i].Label = ""
		}
		return ps, nil
	})
}

// Never a wrong splice: another script's pages are not placed, and leave
// the base as it is.
func TestOverlayUnrelated(t *testing.T) {
	white := source(12)
	other := strings.NewReplacer("S", "Q", "ROOM", "HALL", "ANNA", "BORIS").Replace(source(6))
	other = strings.ReplaceAll(other, "walks", "runs")
	_, pages, _ := revised(t, other, change{
		edit:    func(t *testing.T, s string) string { return replaceOnce(t, s, "Q2P2 ", "Q2P2 New: ") },
		changed: prefixed("Q2P2"),
	})
	got, rep := Overlay(white, pages, testOptions(nil))
	if got != white {
		t.Errorf("the base changed by another script's pages")
	}
	for _, p := range rep.Pages {
		if !p.Flagged() || !p.Skipped {
			t.Errorf("page %q: %+v", p.Label, p)
		}
	}
}

// Pages out of order in the file: flagged.
func TestOverlayOutOfOrder(t *testing.T) {
	white := source(12)
	_, pages, breaks := revised(t, white, change{
		edit: func(t *testing.T, s string) string {
			s = replaceOnce(t, s, "S4P2 ", "S4P2 Rewritten: ")
			return replaceOnce(t, s, "S10P1 ", "S10P1 Rewritten: ")
		},
		changed: prefixed("S4P2", "S10P1"),
	})
	if len(pages) < 2 {
		t.Fatalf("pages %q", labels(pages))
	}
	slices.Reverse(pages)
	_, rep := Overlay(white, pages, testOptions(breaks))
	flagged := 0
	for _, p := range rep.Pages {
		if p.Flagged() {
			flagged++
		}
	}
	if flagged == 0 {
		t.Errorf("pages out of order, none flagged: %+v", rep.Pages)
	}
}

// A page skipped is left out; a place chosen is taken.
func TestOverlaySkip(t *testing.T) {
	white := source(12)
	_, pages, breaks := revised(t, white, change{
		edit:    func(t *testing.T, s string) string { return replaceOnce(t, s, "S4P2 ", "S4P2 Rewritten: ") },
		changed: prefixed("S4P2"),
	})
	o := testOptions(breaks)
	o.Place = map[int]int{}
	for i := range pages {
		o.Place[i] = Skip
	}
	got, rep := Overlay(white, pages, o)
	if got != white || len(rep.Marks) != 0 ||
		slices.ContainsFunc(rep.Pages, func(p PageReport) bool { return !p.Skipped }) {
		t.Errorf("all skipped, yet: %+v", rep)
	}
	// the place chosen (the only one) taken as it is
	o.Place = map[int]int{0: 0}
	if _, rep := Overlay(white, pages, o); rep.Pages[0].Skipped || rep.Pages[0].Choice != 0 {
		t.Errorf("chosen: %+v", rep.Pages[0])
	}
}

func TestLabels(t *testing.T) {
	order := []string{"11", "12", "12aA", "12A", "12AA", "12B", "13"}
	for i := 1; i < len(order); i++ {
		if c, ok := labelOrder(order[i-1], order[i]); !ok || c >= 0 {
			t.Errorf("%s before %s: %d %v", order[i-1], order[i], c, ok)
		}
	}
	next := func(a, b string) bool {
		la, _ := parseLabel(a)
		lb, _ := parseLabel(b)
		return la.last.next(lb.first)
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{{"12", "13", true}, {"12", "12A", true}, {"12A", "12B", true}, {"12A", "13", true}, {"12-13", "14", true},
		{"12", "14", false}, {"12", "12B", false}, {"3A-4", "5", true}, {"12", "13A", false}} {
		if got := next(c.a, c.b); got != c.want {
			t.Errorf("%s then %s: next %v", c.a, c.b, got)
		}
	}
}

func TestFragments(t *testing.T) {
	base := "ANNA\nOne two three four five six seven eight nine ten eleven twelve."
	if cut, ok, sure := tailFragment("eight nine ten eleven twelve.", base); !ok || !sure ||
		base[cut:] != "eight nine ten eleven twelve." {
		t.Errorf("tail: %d %v %v", cut, ok, sure)
	}
	if cut, ok, sure := headFragment("ANNA\nOne two three four", base); !ok || !sure ||
		base[cut:] != " five six seven eight nine ten eleven twelve." {
		t.Errorf("head: %d %v %v", cut, ok, sure)
	}
	if _, ok, _ := tailFragment("Something else entirely here.", base); ok {
		t.Error("an unrelated part is a tail")
	}
	// a joined element split between the two it came from
	j := wordsOf("alpha beta gamma delta epsilon zeta eta theta")
	if k := splitPoint(j, wordsOf("x y alpha beta gamma delta"), wordsOf("epsilon zeta eta theta")); k != 4 {
		t.Errorf("split at %d, want 4", k)
	}
}

// short is a text with each line cut to its ends.
func short(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if len(l) > 70 {
			lines[i] = l[:30] + " … " + l[len(l)-30:]
		}
	}
	return strings.Join(lines, "\n")
}

// Without the base's pages (a base read from a PDF, laid out otherwise):
// what the text settles goes in, the rest is flagged; a page not flagged
// is never a wrong splice.
func TestOverlayWithoutBreaks(t *testing.T) {
	for name, c := range map[string]change{
		"changed": changedSet, "seam": seamSet, "a-page": aPageSet,
		"omitted": omittedSet, "range": rangeSet, "all new": allNewSet,
	} {
		t.Run(name, func(t *testing.T) {
			white := source(12)
			blue, pages, _ := revised(t, white, c)
			got, rep := Overlay(white, pages, testOptions(nil))
			flagged := slices.ContainsFunc(rep.Pages, func(p PageReport) bool { return p.Flagged() || p.Skipped })
			if !flagged {
				checkResult(t, got, blue, rep, c)
			}
			for _, p := range rep.Pages {
				t.Logf("page %q: problems %b, skipped %v, confidence %.2f, seams %d %d",
					p.Label, p.Problems, p.Skipped, p.Confidence, p.Before, p.After)
			}
		})
	}
}

func TestPartialAndLabels(t *testing.T) {
	pages := func(ls ...string) []Page {
		var out []Page
		for _, l := range ls {
			out = append(out, Page{Label: l})
		}
		return out
	}
	for _, c := range []struct {
		labels  []string
		partial bool
	}{
		{[]string{"", "2", "3", "3A", "4"}, false}, {[]string{"12", "12A"}, true},
		{[]string{"2", "3", "7"}, true}, {[]string{"1", "2-3", "4"}, false},
	} {
		if got := Partial(pages(c.labels...)); got != c.partial {
			t.Errorf("%q: partial %v", c.labels, got)
		}
	}
	got := Labels(pages("12", "12A", "30", "31", "32", "40-41"), 10)
	if !slices.Equal(got, []string{"12", "12A", "30–32", "40-41"}) {
		t.Errorf("labels %q", got)
	}
}

// A page whose text is in the base twice has two places: the best taken,
// Place takes the other.
func TestOverlayChoices(t *testing.T) {
	block := "INT. HALL - DAY\n\nThe clock on the wall strikes twelve and nobody moves at all.\n\n" +
		"MARA\nWe wait until the bell rings for the second time tonight.\n\n" +
		"She sits down by the door and folds her hands in her lap.\n\n"
	base := "INT. KITCHEN - DAY\n\nBread on the table, still warm from the oven this morning.\n\n" + block +
		"INT. GARDEN - NIGHT\n\nRain on the leaves, and a light in the window upstairs.\n\n" + block
	page := Page{Label: "", Set: "Blue", Text: strings.Replace(strings.TrimSpace(block), "twelve", "one", 1),
		Marked: []int{2}}
	o := testOptions(nil)
	_, rep := Overlay(base, []Page{page}, o)
	p := rep.Pages[0]
	if p.Choices != 2 || p.Skipped {
		t.Fatalf("%+v", p)
	}
	o.Place = map[int]int{0: 1 - p.Choice}
	got, rep2 := Overlay(base, []Page{page}, o)
	q := rep2.Pages[0]
	if q.Choice != 1-p.Choice || q.From == p.From || q.Problems&Elsewhere != 0 {
		t.Errorf("moved: %+v, was %+v", q, p)
	}
	if strings.Count(got, "strikes one") != 1 || strings.Count(got, "strikes twelve") != 1 {
		t.Errorf("result:\n%s", got)
	}
}

func TestFormatSame(t *testing.T) {
	h := func(l string) bool { return strings.HasPrefix(l, "INT.") }
	for _, c := range []struct {
		a, b string
		same bool
	}{
		{"INT. ROOM 1 - DAY #1#", ".ROOM 1 - INT/DAY", true},
		{"ANNA\nWe go now.", "ANNA (CONT'D)\nwe go\nnow", true},
		{"She runs to the door.", "She walks to the door.", false},
		{"INT. ROOM 1 - DAY", "INT. ROOM 2 - DAY", false},
	} {
		if got := FormatSame(c.a, c.b, h); got != c.same {
			t.Errorf("%q, %q: same %v", c.a, c.b, got)
		}
	}
}

// A real change the sender did not mark, in a set that marks: the page's
// text is taken and the page flagged with it; KeepBase keeps the base's.
func TestOverlayUnmarked(t *testing.T) {
	white := source(12)
	_, pages, breaks := revised(t, white, change{
		edit: func(t *testing.T, s string) string {
			s = replaceOnce(t, s, "S4P2 ", "S4P2 Rewritten: ")
			return replaceOnce(t, s, "S4P3 ", "S4P3 Quietly changed: ")
		},
		changed: prefixed("S4P2"),
	})
	o := testOptions(breaks)
	got, rep := Overlay(white, pages, o)
	var u *Unmarked
	for k := range rep.Pages {
		if p := rep.Pages[k]; p.Problems&UnmarkedChange != 0 && len(p.Unmarked) == 1 {
			u = &p.Unmarked[0]
		}
	}
	if u == nil || !strings.Contains(got, "S4P3 Quietly changed:") || !strings.Contains(u.Text, "Quietly") {
		t.Fatalf("the unmarked change: %+v", rep.Pages)
	}
	o.KeepBase = map[[2]int]bool{{u.Page, u.Elem}: true}
	got, rep = Overlay(white, pages, o)
	if strings.Contains(got, "Quietly changed") || !strings.Contains(got, "S4P2 Rewritten:") {
		t.Error("the base's not kept, or the marked change lost")
	}
	for _, p := range rep.Pages {
		if p.Problems&UnmarkedChange != 0 || len(p.Unmarked) > 0 && !p.Unmarked[0].Kept {
			t.Errorf("kept, still flagged: %+v", p)
		}
	}
}

// pdfin joins a paragraph over two pages that were not neighbours (12,
// then 30): each page's part goes back to the base element it belongs
// to, and both stay as they were.
func TestOverlayJoinedNonNeighbours(t *testing.T) {
	para := func(tok string, seed int) string { return tok + " " + prose(seed, 60) }
	x, y := para("XLONG", 1), para("YLONG", 2)
	base := strings.Join([]string{"INT. ROOM - DAY", para("A1", 3), para("A2", 4), para("A3", 5), x,
		para("M1", 6), para("M2", 7), "INT. HALL - NIGHT", para("M3", 8), y,
		para("B1", 9), para("B2", 10), para("B3", 11)}, "\n\n") + "\n"
	xw, yw := strings.Fields(x), strings.Fields(y)
	joined := strings.Join(xw[:25], " ") + " " + strings.Join(yw[40:], " ")
	p12 := Page{Label: "12", Set: "Blue",
		Text:   para("A2", 4) + "\n\n" + strings.Replace(para("A3", 5), "A3 ", "A3 Changed: ", 1) + "\n\n" + joined,
		Marked: []int{2}, JoinedAfter: true}
	p30 := Page{Label: "30", Set: "Blue",
		Text:   joined + "\n\n" + para("B1", 9) + "\n\n" + strings.Replace(para("B2", 10), "B2 ", "B2 Changed: ", 1),
		Marked: []int{4}, JoinedBefore: true}
	got, rep := Overlay(base, []Page{p12, p30}, testOptions(nil))
	want := strings.Replace(strings.Replace(base, "A3 ", "A3 Changed: ", 1), "B2 ", "B2 Changed: ", 1)
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", short(got), short(want))
	}
	noFlags(t, rep)
}
