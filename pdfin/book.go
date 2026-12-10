package pdfin

import (
	"maps"
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/pdfread"

	"github.com/LaPingvino/lexington/lex"
)

// A screenplay printed as a book (a published screenplay: Fitzgerald's
// Three Comrades as a paperback has it) is not set as a typescript is.
// The names stand at the margin in the book's own type (italics, small
// capitals, the case of a sentence), a parenthetical on the name's line;
// the speech under the name at the margin too, as wide as the page; the
// directions further in, a parenthetical in the speech there too; the
// shots in capitals at the directions' indent, numbered in the margin;
// transitions at the right; notes at a page's foot after a star. A
// scan's text has the gutter's specks before the lines, and its pages
// stand a little left or right of each other.

// book is a script's layout as a book prints it; the zero value is no
// book's.
type book struct {
	action float64 // the directions' indent from the margin
}

func (b book) on() bool { return b.action > 0 }

// atMargin: a line stands at the margin (the names' and the speech's),
// not at the directions' indent.
func (b book) atMargin(l line, margin float64) bool { return l.x()-margin < b.action/2 }

// atAction: a line stands at the directions' indent.
func (b book) atAction(l line, margin float64) bool {
	return math.Abs(l.x()-margin-b.action) < 0.25
}

// bookOf finds a book's layout: many lines at one indent from 0.4" to
// 2" in (the directions), and many names at the margin, in any case,
// over a speech at the margin too; few names where a screenplay's stand.
func bookOf(ls []line, margin, step float64) book {
	if len(ls) < 100 {
		return book{}
	}
	at := map[int]int{} // indents in twentieths of an inch
	for _, l := range ls {
		if d := l.x() - margin; d >= 0.4 && d <= 2.0 {
			at[int(math.Round(d*20))]++
		}
	}
	best, n := 0, 0
	for k := 8; k <= 40; k++ {
		if c := at[k-1] + at[k] + at[k+1]; c > n {
			best, n = k, c
		}
	}
	if n*6 < len(ls) {
		return book{}
	}
	b := book{action: float64(best) / 20}
	names, cues, usual := map[string]int{}, 0, 0
	for i, l := range ls {
		d := l.x() - margin
		if cueCaps(l.text()) && d >= nameFrom && d < nameTo && i+1 < len(ls) && !ls[i+1].upper() {
			usual++
		}
		if name, _, ok := bookName(l.text()); ok && b.atMargin(l, margin) && b.speechUnder(ls, i, margin, step) {
			names[nameKey(name)]++
			cues++
		}
	}
	again := 0
	for _, c := range names {
		if c >= 2 {
			again += c
		}
	}
	if again < 20 || again*30 < len(ls) || usual*3 > cues {
		return book{}
	}
	return b
}

// speechUnder: line i has a speech (or a parenthetical) under it: the
// next line, close under it, at the margin and no name itself, or in
// brackets.
func (b book) speechUnder(ls []line, i int, margin, step float64) bool {
	if i+1 >= len(ls) {
		return false
	}
	l, n := ls[i], ls[i+1]
	if n.Page == l.Page && n.Y-l.Y > 2.2*step || n.Page != l.Page && n.Page != l.Page+1 {
		return false
	}
	if parenStart(n.text()) {
		return true
	}
	_, _, name := bookName(n.text())
	return b.atMargin(n, margin) && !name && hasLetter(n.text())
}

// bookNameWord is a word of a name: a capital, then letters ("Bobby",
// "Jaffé", "O'Brien", "Dr.", "BOBBY").
var bookNameWord = regexp.MustCompile(`^\p{Lu}[\p{L}'’-]*\.?$`)

// bookName is a name as a book sets it over its speech, in any case,
// with its parenthetical on the line or not: "The Woman (with a short,
// scornful laugh)" is The Woman and "(with a short, scornful laugh)". A
// line of speech is none: words in lower case, a sentence's end, more
// than four words.
func bookName(text string) (name, paren string, ok bool) {
	text = strings.TrimSpace(text)
	name = text
	if k := strings.Index(text, "("); k > 0 {
		name, paren = strings.TrimSpace(text[:k]), text[k:]
		// the parenthetical ends the line (or goes on on the next)
		if c := strings.LastIndex(paren, ")"); c >= 0 && strings.TrimSpace(paren[c+1:]) != "" {
			return "", "", false
		}
	}
	ws := strings.Fields(name)
	if len(ws) == 0 || len(ws) > 4 || utf8.RuneCountInString(name) > 30 || letters(name) < 2 {
		return "", "", false
	}
	for _, w := range ws {
		if !bookNameWord.MatchString(w) {
			return "", "", false
		}
	}
	// a full stop only after a title ("Dr."), not a sentence's ("Thanks.")
	if last := ws[len(ws)-1]; strings.HasSuffix(last, ".") && (len(ws) == 1 || utf8.RuneCountInString(last) > 4) {
		return "", "", false
	}
	return name, paren, true
}

// nameKey is a name as counted: in capitals, without an article before
// it ("The Doctor" and "Doctor" are one).
func nameKey(name string) string {
	k := strings.ToUpper(strings.TrimSpace(name))
	for _, a := range []string{"THE ", "A "} {
		k = strings.TrimPrefix(k, a)
	}
	return k
}

// prepare readies a book's lines for reading: the pages put level with
// each other; the gutter's specks taken off; the page's number at its
// foot left out; names, shots and notes marked (and a shot's lines, a
// name's parenthetical over two lines, a note's lines each made one).
func (b book) prepare(ls []line, margin, step, width float64) []line {
	ls = b.level(ls, margin)
	for i := range ls {
		ls[i] = withoutSpecks(ls[i], margin)
	}
	ls = withoutPageFeet(ls)
	names := map[string]int{}
	for i, l := range ls {
		if name, _, ok := bookName(l.text()); ok && b.atMargin(l, margin) && b.speechUnder(ls, i, margin, step) {
			names[nameKey(name)]++
		}
	}
	// where the speech's lines end, wrapped at the page's edge
	var ends []float64
	for _, l := range ls {
		if b.atMargin(l, margin) && l.end()-l.x() > b.action*2 {
			ends = append(ends, l.end())
		}
	}
	right := width
	if len(ends) > 0 {
		sort.Float64s(ends)
		right = ends[len(ends)*3/4]
	}
	var out []line
	talk := false // in a speech, at the margin under its name
	for i := 0; i < len(ls); i++ {
		l := marginShot(ls[i], margin, b)
		near := func(j int) bool {
			return j < len(ls) && ls[j].Page == l.Page && ls[j].Y-ls[j-1].Y <= 1.6*step
		}
		var prev *line
		if len(out) > 0 && out[len(out)-1].Page == l.Page {
			prev = &out[len(out)-1]
		}
		text := l.text()
		switch {
		case b.atMargin(l, margin) && footStart(text) && footOnly(ls, i, margin, b):
			// a note at the page's foot, over one line or more
			l.foot = true
			for near(i+1) && b.atMargin(ls[i+1], margin) && !footStart(ls[i+1].text()) {
				i++
				l.Runs = pdfread.MergeRuns(append(append([]run(nil), l.Runs...), shifted(ls[i].Runs, l.end()+0.1)...))
			}
		case b.cueAt(ls, i, prev, margin, step, right, names, talk):
			l.cue, talk = true, true
			// its parenthetical going on on the next line, which closes it
			if openParen(l.text()) && near(i+1) && strings.HasSuffix(strings.TrimSpace(ls[i+1].text()), ")") &&
				!strings.Contains(ls[i+1].text(), "(") {
				i++
				l.Runs = pdfread.MergeRuns(append(append([]run(nil), l.Runs...), shifted(ls[i].Runs, l.end()+0.1)...))
			} else if openParen(l.text()) {
				// else the name, and its parenthetical as a line of its own at
				// the margin, which the next lines go on
				name, paren, _ := bookName(l.text())
				p := l
				l.Runs = []run{{X: l.x(), End: l.x() + 0.1*float64(len(name)), Text: name}}
				p.cue, p.Y = false, l.Y+0.01
				p.Runs = []run{{X: l.x(), End: l.end(), Text: paren}}
				out = append(out, l)
				l = p
			}
		case b.shotAt(l, prev, margin, step):
			l.shot, talk = true, false
			// its words in capitals going on under it
			for near(i+1) && b.atAction(ls[i+1], margin) && shotWords(ls[i+1].text()) {
				i++
				l.Runs = joinShot(l.Runs, ls[i].Runs)
			}
		default:
			if !b.atMargin(l, margin) && !parenStart(l.text()) {
				talk = false
			}
		}
		out = append(out, l)
	}
	return out
}

// marginShot is a scanned line at the margin that is a shot's heading
// after a speck read as a word ("it A SUBURBAN ROAD", the shot's number
// misread): the heading, where shots stand.
func marginShot(l line, margin float64, b book) line {
	if !l.scanned && !l.ocr || !b.atMargin(l, margin) {
		return l
	}
	first := l.Runs[0]
	// (or in a run of its own before the heading's)
	if len(l.Runs) >= 2 && utf8.RuneCountInString(first.Text) <= 3 && b.atAction(line{Runs: l.Runs[1:]}, margin) &&
		shotWords(pdfread.JoinRuns(l.Runs[1:])) {
		l.Runs = l.Runs[1:]
		return l
	}
	head, rest, ok := strings.Cut(first.Text, " ")
	if !ok || utf8.RuneCountInString(head) > 3 || head == strings.ToUpper(head) && hasLetter(head) ||
		!shotWords(rest) || len(strings.Fields(rest)) < 2 {
		return l
	}
	runs := append([]run(nil), l.Runs...)
	first.Text, first.X = rest, margin+b.action
	runs[0] = first
	l.Runs = runs
	return l
}

// level puts a book's pages level with each other: a scan's left and
// right pages stand a little apart, so each is moved to where the
// directions stand on most.
func (b book) level(ls []line, margin float64) []line {
	want := margin + b.action
	xs := map[int][]float64{}
	for _, l := range ls {
		if math.Abs(l.x()-want) < 0.25 && l.end()-l.x() > 1.0 {
			xs[l.Page] = append(xs[l.Page], l.x())
		}
	}
	for i := range ls {
		p := xs[ls[i].Page]
		if len(p) < 3 {
			continue
		}
		sort.Float64s(p)
		by := want - p[len(p)/2]
		if by == 0 {
			continue
		}
		ls[i].Runs = shifted(ls[i].Runs, ls[i].Runs[0].X+by)
		if ls[i].numberAt > 0 {
			ls[i].numberAt += by
		}
	}
	return ls
}

// shifted are runs moved so that the first starts at x.
func shifted(rs []run, x float64) []run {
	if len(rs) == 0 {
		return rs
	}
	by := x - rs[0].X
	out := make([]run, len(rs))
	for i, r := range rs {
		r.X += by
		r.End += by
		out[i] = r
	}
	return out
}

// speck is a scan's speck read as text: a sign or two, no letter or
// digit.
func speck(t string) bool {
	t = strings.TrimSpace(t)
	return t != "" && utf8.RuneCountInString(t) <= 2 && !strings.ContainsFunc(t, isAlnum)
}

// gutterMark is a speck before or after a line's words, apart from them,
// that is no text: not a dash a shot's words go on with, an opening
// bracket, a star.
func gutterMark(t string) bool {
	return speck(t) && !strings.ContainsAny(t, "—–(*")
}

// gutterLetter is a letter alone before a line's first word that no
// sentence starts with: in lower case before a capital ("i Doctor", "a
// That"), the gutter's speck read as a letter.
func gutterLetter(head, rest string) bool {
	h, _ := utf8.DecodeRuneInString(head)
	r, _ := utf8.DecodeRuneInString(rest)
	return utf8.RuneCountInString(head) == 1 && unicode.IsLower(h) && unicode.IsUpper(r)
}

// gluedMark is a sign glued before a line's first word, a capital: "-Gustav".
var gluedMark = regexp.MustCompile(`^[-_.,'‘’»«~]+(\p{Lu})`)

// withoutSpecks is a scanned line without the specks the gutter left
// beside it: runs of a sign or two, a sign before its first word, a
// letter alone left of the margin ("i Doctor").
func withoutSpecks(l line, margin float64) line {
	if !l.scanned && !l.ocr {
		return l
	}
	var runs []run
	for i, r := range l.Runs {
		if len(l.Runs) > 1 && speck(r.Text) && !strings.HasPrefix(r.Text, "#") {
			continue
		}
		// a short run far left of the words, which go on in lower case (a
		// speck in the gutter: "2" … "around a block"), or far right of
		// them ("Pat" … "3")
		if short := utf8.RuneCountInString(r.Text) <= 2 && !strings.HasPrefix(r.Text, "#"); short &&
			(i == 0 && len(l.Runs) > 1 && l.Runs[1].X-r.End > 0.3 && startsLower(l.Runs[1].Text) ||
				i > 0 && i == len(l.Runs)-1 && r.X-l.Runs[i-1].End > 0.5) {
			continue
		}
		runs = append(runs, r)
	}
	if len(runs) == 0 {
		return l
	}
	last := &runs[len(runs)-1]
	if k := strings.LastIndex(last.Text, " "); k > 0 && gutterMark(last.Text[k+1:]) && !strings.HasPrefix(last.Text[k+1:], "#") {
		n := utf8.RuneCountInString(last.Text)
		last.End -= (last.End - last.X) * float64(utf8.RuneCountInString(last.Text[k:])) / float64(n)
		last.Text = strings.TrimSpace(last.Text[:k])
	}
	first := runs[0]
	if m := gluedMark.FindStringSubmatchIndex(first.Text); m != nil {
		n := utf8.RuneCountInString(first.Text)
		first.X += (first.End - first.X) * float64(utf8.RuneCountInString(first.Text[:m[2]])) / float64(n)
		first.Text = first.Text[m[2]:]
		runs[0] = first
	}
	if head, rest, ok := strings.Cut(first.Text, " "); ok && strings.TrimSpace(rest) != "" &&
		(gutterMark(head) || gutterLetter(head, rest) ||
			utf8.RuneCountInString(head) == 1 && first.X < margin-0.04 && hasLetter(rest)) {
		// where the rest starts, by its characters' share of the run
		n := utf8.RuneCountInString(first.Text)
		first.X += (first.End - first.X) * float64(utf8.RuneCountInString(head)+1) / float64(n)
		first.Text = strings.TrimSpace(rest)
		runs[0] = first
	}
	l.Runs = runs
	return l
}

// withoutPageFeet leaves out each page's number at its foot (a book's
// page is shorter than the 11" the page furniture is looked for in).
func withoutPageFeet(ls []line) []line {
	var out []line
	for i, l := range ls {
		// (or taken for a scene's number: "56 |" is "#56#")
		if (i+1 == len(ls) || ls[i+1].Page != l.Page) && (pageNumbers(l.text()) || pageTag.MatchString(l.text())) {
			continue
		}
		out = append(out, l)
	}
	return out
}

// footStart: a line starts a note at a page's foot ("* Bobby's name was
// changed …", "† …").
func footStart(t string) bool {
	return strings.HasPrefix(t, "* ") || strings.HasPrefix(t, "*Note") || strings.HasPrefix(t, "† ") ||
		strings.HasPrefix(t, "‡ ")
}

// footOnly: from line i to its page's foot there are only a note's lines
// (at the margin, at most four).
func footOnly(ls []line, i int, margin float64, b book) bool {
	n := 0
	for j := i; j < len(ls) && ls[j].Page == ls[i].Page; j++ {
		if !b.atMargin(ls[j], margin) {
			return false
		}
		n++
	}
	return n <= 4
}

// cueAt: line i is a name over its speech: at the margin, a name as
// bookName has it that comes back in the script (or has its
// parenthetical on its line), with a speech under it, and not the last
// line of a speech that went on from the line before it.
//
// A name that comes but once is one too in the speeches (talk): the
// speech before it ended, another under it ("Architect").
func (b book) cueAt(ls []line, i int, prev *line, margin, step, right float64, names map[string]int, talk bool) bool {
	l := ls[i]
	name, paren, ok := bookName(l.text())
	if !ok || !b.atMargin(l, margin) || !b.speechUnder(ls, i, margin, step) {
		return false
	}
	if names[nameKey(name)] < 2 && paren == "" &&
		!(talk && prev != nil && (inSpeechEnd(strings.TrimRight(prev.text(), "”’\"' ")) || strings.HasSuffix(prev.text(), ")"))) {
		return false
	}
	// (a speech's line before it, as wide as the speech, went on to it)
	if prev != nil && b.atMargin(*prev, margin) && !prev.cue && l.Y-prev.Y <= 1.6*step && prev.end() > right-0.4 &&
		goesOn(prev.text()) {
		return false
	}
	return true
}

// goesOn: a line ends in the middle of a word or a sentence, with no
// sign after its last word, or a hyphen.
func goesOn(t string) bool {
	r, _ := utf8.DecodeLastRuneInString(strings.TrimSpace(t))
	return unicode.IsLetter(r) || r == '-'
}

// shotWords: a line of a shot's heading: in capitals, not a quotation
// (a title card's), a direction's words going on after a dash, nor a
// transition.
func shotWords(t string) bool {
	t = strings.TrimSpace(numberTag.ReplaceAllString(t, ""))
	if letters(t) < 2 || !capitals(t) || startsDash(t) || transition.MatchString(t) ||
		strings.HasSuffix(t, " TO") || fadeIn.MatchString(t) {
		return false
	}
	r, _ := utf8.DecodeRuneInString(t)
	return !strings.ContainsRune("“\"‘'(", r)
}

// capitals: the words of t are in capitals, but for a scan's speck read
// as a lone letter ("THE THREE SOLDIERS— j").
func capitals(t string) bool {
	for _, w := range strings.Fields(t) {
		if utf8.RuneCountInString(w) > 1 && w != strings.ToUpper(w) {
			return false
		}
	}
	return hasLetter(t)
}

// shotText is a shot heading's words without a speck read as a lone
// letter at its end.
func shotText(t string) string {
	num := numberTag.FindString(t)
	t = strings.TrimSpace(numberTag.ReplaceAllString(t, " "))
	if k := strings.LastIndex(t, " "); k > 0 && utf8.RuneCountInString(t[k+1:]) == 1 && t[k+1:] != strings.ToUpper(t[k+1:]) {
		t = t[:k]
	}
	if num != "" {
		t += " " + strings.TrimSpace(num)
	}
	return t
}

// startsLower: t starts with a letter in lower case.
func startsLower(t string) bool {
	r, _ := utf8.DecodeRuneInString(t)
	return unicode.IsLower(r)
}

var (
	pageTag   = regexp.MustCompile(`^#\d+#$`)
	numberTag = regexp.MustCompile(`\s*#[^#]*#\s*`)
	fadeIn    = regexp.MustCompile(`^FADE IN\b`)
)

// shotAt: a line is a shot's heading: in capitals at the directions'
// indent (or numbered in the margin), not where a direction goes on
// from the line before it.
func (b book) shotAt(l line, prev *line, margin, step float64) bool {
	if !shotWords(l.text()) || !b.atAction(l, margin) && l.numberAt == 0 {
		return false
	}
	if prev == nil || prev.shot || prev.cue || l.Y-prev.Y > 1.6*step {
		return true
	}
	// a direction going on: at its indent, its sentence not ended
	t := strings.TrimRight(prev.text(), "”’\"' ")
	return !b.atAction(*prev, margin) || strings.HasSuffix(t, ".") || strings.HasSuffix(t, ":") ||
		strings.HasSuffix(t, "!") || strings.HasSuffix(t, "?") || transition.MatchString(t)
}

// joinShot joins a shot heading's next line to it, its number kept at
// the end ("A CORNER OF A MILITARY WARE-" #4# / "HOUSE—").
func joinShot(head, more []run) []run {
	text := pdfread.JoinRuns(head)
	num := numberTag.FindString(text)
	text = strings.TrimSpace(numberTag.ReplaceAllString(text, " "))
	text = joinWrapped(text, strings.TrimSpace(numberTag.ReplaceAllString(pdfread.JoinRuns(more), " ")))
	if num != "" {
		text += " " + strings.TrimSpace(num)
	}
	r := head[0]
	r.Text, r.End = text, math.Max(head[len(head)-1].End, more[len(more)-1].End)
	return []run{r}
}

// element is a line's type and text in a book's layout.
func (b book) element(l line, prev lex.ElementType, open bool, margin float64) (lex.ElementType, string) {
	text := l.text()
	inSpeech := prev == lex.TypeSpeaker || prev == lex.TypeParen || prev == lex.TypeDialog
	switch {
	case l.foot:
		return lex.TypeNote, "[[" + strings.ReplaceAll(text, "]]", "] ]") + "]]"
	case l.cue:
		name, paren, ok := bookName(text)
		if !ok {
			return lex.TypeSpeaker, strings.ToUpper(text)
		}
		name = strings.ToUpper(name)
		if paren != "" {
			name += " " + paren
		}
		return lex.TypeSpeaker, name
	case l.upper() && l.x()-margin > b.action+0.5 && (transition.MatchString(text) || strings.HasSuffix(text, " TO")):
		if strings.HasSuffix(text, " TO") {
			text += ":"
		}
		return lex.TypeTrans, text
	case l.shot:
		return lex.TypeScene, shotText(text)
	case inSpeech && (parenStart(text) || prev == lex.TypeParen && open),
		// (its opening bracket lost: "he looks at her cynically)")
		inSpeech && !b.atMargin(l, margin) && strings.HasSuffix(text, ")") && !strings.Contains(text, "("):
		return lex.TypeParen, text
	case inSpeech && b.atMargin(l, margin):
		return lex.TypeDialog, text
	}
	return lex.TypeAction, strings.TrimLeftFunc(text, unicode.IsSpace)
}

// blanksBefore puts a blank line before each row of s that blank says
// needs one (by its type and the type of the row before it), its doubts
// going on with it: written as Fountain without it, the row would go on
// the one before. at is where each row of s went.
func blanksBefore(s lex.Screenplay, ds doubts, blank func(prev, t lex.ElementType) bool) (lex.Screenplay, []int) {
	out := make(lex.Screenplay, 0, len(s))
	moved := doubts{}
	at := make([]int, len(s))
	for i, l := range s {
		if i > 0 && blank(s[i-1].Type, l.Type) {
			out = append(out, lex.Line{Type: lex.TypeEmpty})
		}
		if d, ok := ds[i]; ok {
			moved[len(out)] = d
		}
		at[i] = len(out)
		out = append(out, l)
	}
	clear(ds)
	maps.Copy(ds, moved)
	return out, at
}

// startsBlock: a row of type t starts a block of its own (a name, a
// heading, a transition, a paragraph of action, a centred line).
func startsBlock(t lex.ElementType) bool {
	switch t {
	case lex.TypeSpeaker, lex.TypeScene, lex.TypeTrans, lex.TypeAction, lex.TypeCenter:
		return true
	}
	return false
}

// bookBlank: a book sets no blank line before a block (or a note), a
// name following the speech before it on the next line.
func bookBlank(prev, t lex.ElementType) bool {
	switch prev {
	case lex.TypeEmpty, lex.TypeNewPage, lex.TypeTitlePage:
		return false
	}
	return startsBlock(t) || t == lex.TypeNote
}

// blankAfterSpeech: a typescript sets action under a speech without a
// blank line between.
func blankAfterSpeech(prev, t lex.ElementType) bool {
	return startsBlock(t) && (prev == lex.TypeDialog || prev == lex.TypeParen)
}
