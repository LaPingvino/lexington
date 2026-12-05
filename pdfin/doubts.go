package pdfin

import (
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/lexington/lex"
)

// The readings in doubt (lex.Doubt): where the page leaves more than one
// reading open, the reader takes one and records the others (doubts),
// for Options.ImportNotes to write as notes (writeDoubts) and the writer
// to decide. They change nothing in the reading itself.

// doubts are the doubts recorded while reading, by the row of out they
// are on. Rows that go in before a row take its doubts along
// (rowsInserted).
type doubts map[int][]lex.Doubt

// add records d on the row k.
func (ds doubts) add(k int, d lex.Doubt) {
	ds[k] = append(ds[k], d)
}

// rows records on the row k a doubt of the rows from k on: n rows (dual
// dialogue's marks not counted), which writeDoubts reads as they are
// then; alts the rows they may be instead.
func (ds doubts) rows(k, n int, kind, reason string, alts ...lex.Screenplay) {
	blank := slices.Repeat(lex.Screenplay{{Type: lex.TypeEmpty}}, n) // (only their number is read)
	d := lex.Doubt{Kind: kind, Reason: reason, Rows: true, Reading: lex.RowsText(blank)}
	for _, a := range alts {
		d.Alternatives = append(d.Alternatives, lex.RowsText(a))
	}
	ds.add(k, d)
}

// rowsInserted: n rows went into out at at; the rows from there on, the
// body's lines in them (owner) and their doubts move on.
func rowsInserted(owner []int, ds doubts, at, n int) {
	for a := range owner {
		if owner[a] >= at {
			owner[a] += n
		}
	}
	moved := map[int][]lex.Doubt{}
	for k, d := range ds {
		if k >= at {
			moved[k+n] = d
			delete(ds, k)
		}
	}
	maps.Copy(ds, moved)
}

// writeDoubts puts the doubts ds recorded on the rows of s into their
// text as notes (Options.ImportNotes): a text doubt's right after its
// reading (the first place the reading is that no doubt before it took;
// one that ends a line, at the row's start), a rows doubt's at the row's
// end, its reading the rows as they are now.
func writeDoubts(s lex.Screenplay, ds doubts) lex.Screenplay {
	for k := range s {
		if len(ds[k]) == 0 {
			continue
		}
		var ps []notePlace
		c := s[k].Contents
		taken := map[string]int{} // a reading's places taken so far, by where the last ended
		for _, d := range ds[k] {
			d.Alternatives = slices.Clone(d.Alternatives)
			if d.Rows {
				rows, ok := rowsFrom(s, k, len(lex.DoubtRows(d.Reading)))
				if !ok {
					continue
				}
				d.Reading = lex.RowsText(rows)
				for a := range d.Alternatives {
					d.Alternatives[a] = strings.ReplaceAll(d.Alternatives[a], wrapMark, " ")
				}
				ps = append(ps, notePlace{len(c), " [[" + d.Note() + "]]", -1})
				continue
			}
			if d.Kind == lex.DoubtPageJoin {
				reading, alts, ok := cutReading(s, k)
				if !ok {
					continue
				}
				d.Reading, d.Alternatives = reading, alts
			}
			last := d.Reading[strings.LastIndex(d.Reading, "\n")+1:]
			if last == "" {
				ps = append(ps, notePlace{0, "[[" + d.Note() + "]] ", -1})
				continue
			}
			at := lex.WordAt(c, last, taken[last])
			for d.Kind == lex.DoubtSentenceCase && at >= 0 && !sentenceAt(c, at) {
				at = lex.WordAt(c, last, at+len(last))
			}
			if at < 0 {
				continue
			}
			taken[last] = at + len(last)
			ps = append(ps, notePlace{at + len(last), " [[" + d.Note() + "]]", at})
		}
		ps = longestKept(ps)
		sort.SliceStable(ps, func(a, b int) bool { return ps[a].at > ps[b].at })
		for _, p := range ps {
			c = c[:p.at] + p.note + c[p.at:]
		}
		s[k].Contents = c
	}
	return s
}

// notePlace is where a doubt's note goes on its row (writeDoubts).
type notePlace struct {
	at    int
	note  string
	start int // where its reading starts on the row (-1: a rows doubt's, or over rows)
}

// longestKept are the places ps of a row's notes but for those whose
// readings overlap a longer one's ("(In german)" over its "german"; one
// word read twice, once), the longest first.
func longestKept(ps []notePlace) []notePlace {
	sort.SliceStable(ps, func(a, b int) bool { return ps[a].at-ps[a].start > ps[b].at-ps[b].start })
	var kept []notePlace
	for _, p := range ps {
		over := false
		for _, q := range kept {
			over = over || p.start >= 0 && q.start >= 0 && p.start < q.at && q.start < p.at
		}
		if !over {
			kept = append(kept, p)
		}
	}
	return kept
}

// rowsFrom are n rows of s from k on, dual dialogue's marks passed over,
// each as Fountain reads it back: its notes left out, a second speaker's
// cue with " ^".
func rowsFrom(s lex.Screenplay, k, n int) (lex.Screenplay, bool) {
	var out lex.Screenplay
	for j := k; j < len(s) && len(out) < n; j++ {
		if s[j].IsDualDialogueMarker() {
			continue
		}
		text := strings.ReplaceAll(s[j].Contents, wrapMark, " ")
		r := lex.Line{Type: s[j].Type, Contents: strings.TrimSpace(lex.StripNotes(text))}
		if r.Type == lex.TypeSpeaker && j > 0 && s[j-1].Type == lex.TypeDualNext {
			r.Contents += " ^"
		}
		out = append(out, r)
	}
	return out, len(out) == n
}

// firstWord is text's first word (letters and what is inside a word:
// "don't"), "" if it has none.
func firstWord(text string) string {
	return speechWord.FindString(text)
}

// Small capitals hide a word's case (smallcaps.go): a word read in lower
// case from them may be a name ("jews", "german", "esperanto"). It is in
// doubt where the script has it with a capital inside a sentence
// elsewhere, or is a name of a language, a people or a faith, a month or
// a day (properWords); and never in lower case outside small capitals
// (a case on purpose).

// properWords are lower-case words that English writes with a capital
// (not "march", "may" or "august", words of their own too).
var properWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`
		english german french dutch polish russian spanish italian portuguese czech hungarian
		greek turkish arabic hebrew yiddish chinese japanese korean hindi swedish danish norwegian
		finnish ukrainian romanian latin esperanto ido volapük african american european asian
		british irish scottish swiss austrian belgian israeli palestinian congolese brazilian
		mexican canadian australian indian egyptian iranian persian
		jew jews jewish christian christians christianity muslim muslims islam islamic catholic
		catholics protestant protestants buddhist hindu bahá'í nazi nazis nazism communist
		europe africa america asia australia
		january february april june july september october november december
		monday tuesday wednesday thursday friday saturday sunday god`) {
		properWords[w] = true
	}
}

// caseCounts are how a script writes its words, by the word in lower
// case: with a capital inside a sentence (not at its start, not in
// capitals throughout), and in lower case outside small capitals.
type caseCounts struct{ capital, lower map[string]int }

// countCases counts the words of the lines' runs: in small capitals only
// those that show their capital.
func countCases(body []line) caseCounts {
	cc := caseCounts{capital: map[string]int{}, lower: map[string]int{}}
	for _, l := range body {
		for _, r := range l.Runs {
			for _, m := range wordRe.FindAllStringIndex(r.Text, -1) {
				w := r.Text[m[0]:m[1]]
				first, n := utf8.DecodeRuneInString(w)
				rest := w[n:]
				switch {
				case unicode.IsUpper(first) && rest != "" && rest == strings.ToLower(rest) && midSentence(r.Text[:m[0]]):
					cc.capital[strings.ToLower(w)]++
				case unicode.IsLower(first) && !r.SmallCaps:
					cc.lower[w]++
				}
			}
		}
	}
	return cc
}

// midSentence: a word after text (on its run) is inside a sentence: a
// word before it, no sentence's end or colon, quote or dash between.
func midSentence(text string) bool {
	t := strings.TrimRight(text, " ")
	if t == "" || !strings.ContainsFunc(t, unicode.IsLetter) {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(t)
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == ','
}

// properDoubts records the words of out's speech and action read in
// lower case from small capitals that may be names (see above): owner
// gives each of body's lines the row it went into.
func properDoubts(out lex.Screenplay, body []line, owner []int, ds doubts) {
	cc := countCases(body)
	for k, ws := range smallWords(body, owner, len(out)) {
		switch out[k].Type {
		case lex.TypeAction, lex.TypeDialog, lex.TypeParen:
		default:
			continue
		}
		words := make([]string, 0, len(ws))
		for w := range ws {
			words = append(words, w)
		}
		sort.Strings(words)
		for _, w := range words {
			reason := ""
			switch {
			case cc.capital[w] >= 2 && cc.lower[w] == 0:
				reason = "small capitals hide the case; the script writes " + capitalFirst(w) + " elsewhere"
			case properWords[w] && cc.lower[w] == 0: // (written so elsewhere: on purpose)
				reason = "small capitals hide the case; a name of a language, people or faith, a month or a day"
			default:
				continue
			}
			d := lex.Doubt{Kind: lex.DoubtProperNoun, Reason: reason, Reading: w, Alternatives: []string{capitalFirst(w)}}
			for at := lex.WordAt(out[k].Contents, w, 0); at >= 0; at = lex.WordAt(out[k].Contents, w, at+len(w)) {
				ds.add(k, d)
			}
		}
	}
}

// smallWords are the words in lower case, of three letters and more,
// that body's lines read from small capitals, by the row of the n rows
// each line went into (owner).
func smallWords(body []line, owner []int, n int) map[int]map[string]bool {
	small := map[int]map[string]bool{}
	for a, k := range owner {
		if k < 0 || k >= n {
			continue
		}
		for _, r := range body[a].Runs {
			if !r.SmallCaps {
				continue
			}
			for _, w := range wordRe.FindAllString(r.Text, -1) {
				if w != strings.ToLower(w) || utf8.RuneCountInString(w) < 3 {
					continue
				}
				if small[k] == nil {
					small[k] = map[string]bool{}
				}
				small[k][w] = true
			}
		}
	}
	return small
}

// twoSpeakers records the dual dialogue of one name in two columns whose
// name is two names ("ANNA AND BEN", "ANNA & BEN", "ANNA, BEN"): read as
// one speaker in two languages, it may be two speakers, the first on the
// left.
func twoSpeakers(out lex.Screenplay, ds doubts) {
	for k := 0; k+1 < len(out); k++ {
		if out[k].Type != lex.TypeDualOpen {
			continue
		}
		var cues []int
		for j := k + 1; j < len(out) && out[j].Type != lex.TypeDualClose; j++ {
			if out[j].Type == lex.TypeSpeaker && (j == k+1 || out[j-1].Type == lex.TypeDualNext) {
				cues = append(cues, j)
			}
		}
		if len(cues) != 2 || baseName(out[cues[0]].Contents) != baseName(out[cues[1]].Contents) {
			continue
		}
		name := baseName(out[cues[0]].Contents)
		parts := twoNames(name)
		if parts == nil {
			continue
		}
		for c, j := range cues {
			ds.add(j, lex.Doubt{Kind: lex.DoubtTwoSpeakers,
				Reason:  "one name over two columns, read as one speaker twice; it may be two speakers",
				Reading: name, Alternatives: []string{parts[c]}})
		}
	}
}

// twoNames are the two names name joins ("ANNA AND BEN"), nil if it
// joins no two.
func twoNames(name string) []string {
	for _, sep := range []string{" AND ", " & ", ", ", " Y ", " ET ", " UND ", " KAJ "} {
		if a, b, ok := strings.Cut(name, sep); ok && a != "" && b != "" && !strings.Contains(b, sep) &&
			!strings.Contains(b, ",") {
			return []string{strings.TrimSpace(a), strings.TrimSpace(b)}
		}
	}
	return nil
}

// nameVariants records the cues of a name used once or twice (in any
// case) whose spelling is one letter off a name used three times as
// often and more (a letter more or less, another one or two swapped:
// "FURHMANN" for "FUHRMANN"), or that differs from a more used one in
// case only ("Dr. JAVAL", "Dr. Javal"): it may be that name. Names that
// differ in a digit are other people ("GUARD 1", "GUARD 2").
func nameVariants(out lex.Screenplay, ds doubts) {
	count := map[string]int{}
	for _, r := range out {
		if r.Type == lex.TypeSpeaker {
			count[baseName(r.Contents)]++
		}
	}
	to := variantsOf(count)
	for k := range out {
		if out[k].Type != lex.TypeSpeaker {
			continue
		}
		name := baseName(out[k].Contents)
		if n, ok := to[name]; ok {
			reason := "a name a letter off " + n + ", which has " + strconv.Itoa(count[n]) + " speeches"
			if strings.EqualFold(n, name) {
				reason = "a name written " + n + " in " + strconv.Itoa(count[n]) + " speeches"
			}
			ds.add(k, lex.Doubt{Kind: lex.DoubtNameVariant, Reason: reason, Reading: name, Alternatives: []string{n}})
		}
	}
}

// variantsOf are, of the names counted (their speeches), those that may
// be a more used one (nameVariants), each with that one: the most used
// if several.
func variantsOf(count map[string]int) map[string]string {
	names := make([]string, 0, len(count))
	for n := range count {
		names = append(names, n)
	}
	sort.Strings(names)
	to := map[string]string{}
	for _, rare := range names {
		best := ""
		for _, n := range names {
			if n != rare && count[n] > count[rare] && mayBe(rare, n, count) && (best == "" || count[n] > count[best]) {
				best = n
			}
		}
		if best != "" {
			to[rare] = best
		}
	}
	return to
}

// mayBe: the name rare, used less than n (count has their speeches), may
// be n: the same in another case, or one letter off it where rare is
// used once or twice, n three times as often and more.
func mayBe(rare, n string, count map[string]int) bool {
	if strings.EqualFold(n, rare) {
		return true
	}
	return !plural(n, rare) && count[rare] <= 2 && count[n] >= 3*count[rare] && utf8.RuneCountInString(rare) >= 5 &&
		oneEdit(strings.ToUpper(n), strings.ToUpper(rare))
}

// plural: a and b are one name and its plural ("GUARD", "GUARDS"; "MAN",
// "MEN"): other people.
func plural(a, b string) bool {
	a, b = strings.ToUpper(a), strings.ToUpper(b)
	if len(a) < len(b) {
		a, b = b, a
	}
	men := strings.HasSuffix(a, "MEN") && strings.HasSuffix(b, "MAN") && a[:len(a)-3] == b[:len(b)-3]
	return a == b+"S" || a == b+"ES" || men
}

// oneEdit: a and b are one letter apart: one more or less, another, or
// two next to each other swapped; not in a digit.
func oneEdit(a, b string) bool {
	x, y := []rune(a), []rune(b)
	if len(x) < len(y) {
		x, y = y, x
	}
	if len(x)-len(y) > 1 {
		return false
	}
	i := 0
	for i < len(y) && x[i] == y[i] {
		i++
	}
	if i == len(y) {
		return !unicode.IsDigit(x[len(x)-1]) // one more at the end
	}
	if unicode.IsDigit(x[i]) || unicode.IsDigit(y[i]) {
		return false
	}
	switch {
	case len(x) > len(y): // one more
		return string(x[i+1:]) == string(y[i:])
	case string(x[i+1:]) == string(y[i+1:]): // another
		return true
	default: // two swapped
		return i+1 < len(x) && x[i] == y[i+1] && x[i+1] == y[i] && string(x[i+2:]) == string(y[i+2:])
	}
}

// A paragraph of action or speech a page break cut (pageCut): the row
// before the break ends without a sentence's end (as the correction
// "Join across blank lines" has it, rules' <unfinished>) and the row
// after it stands at the same indent at the next page's top.
type cutKind int

const (
	cutApart cutKind = iota // two paragraphs
	cutJoin                 // one, the sentence going on
	cutDoubt                // two, but they may be one
)

// pageCut is what the paragraph before (its text so far, its last line
// prev, whose lines end at right at most) and text, the next page's first
// line, are: one paragraph where the sentence clearly goes on (prev
// full to its right margin, and text in lower case or before ending
// with a comma, a dash or a word such as "the"), in doubt where only
// some of that says so.
func pageCut(before, text string, prev line, right float64) cutKind {
	b := strings.TrimSpace(before)
	r, _ := utf8.DecodeLastRuneInString(b)
	if b == "" || strings.ContainsRune(".!?:;\"”’)]…", r) {
		return cutApart
	}
	full := right <= 0 || prev.end() >= right-1.0
	f, _ := utf8.DecodeRuneInString(strings.TrimSpace(text))
	lower := unicode.IsLower(f)
	ws := strings.Fields(b)
	lastWord := ws[len(ws)-1]
	dash := strings.ContainsRune("-–—", r)
	soft := r == ',' || joiningWords[strings.ToLower(lastWord)]
	switch {
	case full && (lower || soft):
		return cutJoin
	case dash && !lower:
		return cutApart // "He sees --" / "Anna.": a dash on purpose
	case letters(lastWord) < 2 || !strings.ContainsFunc(b, unicode.IsLower):
		return cutApart // a stray mark, a line in capitals (a shot's)
	case full || lower || soft:
		return cutDoubt
	}
	return cutApart
}

// joiningWords are words a sentence does not end with.
var joiningWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`the a an of in on at to for with by from into onto upon about over under
		after before between through and or but nor as than that which who whom whose his her their its my
		your our this these those is are was were be been has have had not very`) {
		joiningWords[w] = true
	}
}

// markedStart: text starts with one of Fountain's marks ("!", "@", ".",
// ">", "~", "=", "#").
func markedStart(text string) bool {
	return text != "" && strings.ContainsRune("!@.>~=#", rune(text[0]))
}

// cutReading is the reading of a page-join doubt on row k, from the
// rows as they are: the end of the paragraph before it (its last word,
// or note) and the line ends between, as Fountain writes them; and the
// alternative, the two joined.
func cutReading(s lex.Screenplay, k int) (string, []string, bool) {
	j, ends := k-1, "\n"
	for j >= 0 && s[j].Type == lex.TypeEmpty {
		j, ends = j-1, ends+"\n"
	}
	if j < 0 {
		return "", nil, false
	}
	c := strings.TrimRight(s[j].Contents, " ")
	last := c[strings.LastIndex(c, " ")+1:]
	if last == "" || strings.Contains(last, wrapMark) {
		return "", nil, false
	}
	return last + ends, []string{last + " "}, true
}

// sentenceDoubts records the words read in lower case from small
// capitals that start a sentence (after a full stop, a question or
// exclamation mark on their line or the line above, as fullStop has
// it): typed so, the print shows no capital; a note
// offers one. A word of a speech in two columns goes on its side's
// row.
func sentenceDoubts(out lex.Screenplay, body []line, owner []int, ds doubts) {
	claimed := map[int]map[string]int{} // the sentence starts of a word a row has taken
	for a, k := range owner {
		if k < 0 || k >= len(out) {
			continue
		}
		before := ""
		if a > 0 && body[a-1].Page == body[a].Page {
			before = body[a-1].text()
		}
		for _, r := range body[a].Runs {
			for _, m := range speechWord.FindAllStringIndex(r.Text, -1) {
				w, pre := r.Text[m[0]:m[1]], strings.TrimSpace(r.Text[:m[0]])
				if pre == "" {
					pre = before
				}
				if r.SmallCaps && w == strings.ToLower(w) && unicode.IsLetter(firstRune(w)) && fullStop(pre) {
					sentenceDoubt(out, k, w, claimed, ds)
				}
			}
			before = r.Text
		}
	}
}

// speechWord is a word with what may be inside it: an apostrophe, a
// hyphen ("didn't", "well-known").
var speechWord = regexp.MustCompile(`\p{L}+(?:['’-]\p{L}+)*`)

// sentenceDoubt records the sentence start w on the row k (or, k a
// speech's name, on the first row of its speech with a sentence start
// w not taken yet).
func sentenceDoubt(out lex.Screenplay, k int, w string, claimed map[int]map[string]int, ds doubts) {
	end := k + 1
	if out[k].Type == lex.TypeSpeaker {
		for end < len(out) && out[end].Type != lex.TypeEmpty && out[end].Type != lex.TypeDualClose {
			end++
		}
	}
	for j := k; j < end; j++ {
		switch out[j].Type {
		case lex.TypeAction, lex.TypeDialog, lex.TypeParen, lex.TypeCenter:
		default:
			continue
		}
		if claimed[j] == nil {
			claimed[j] = map[string]int{}
		}
		if sentenceStarts(out[j].Contents, w) > claimed[j][w] {
			claimed[j][w]++
			ds.add(j, lex.Doubt{Kind: lex.DoubtSentenceCase, Reading: w, Alternatives: []string{capitalFirst(w)},
				Reason: "small capitals hide the case; typed in lower case at a sentence's start"})
			return
		}
	}
}

// sentenceStarts is how many times w starts a sentence in text (after a
// full stop, a question or exclamation mark, or at its start).
func sentenceStarts(text, w string) int {
	n := 0
	for at := lex.WordAt(text, w, 0); at >= 0; at = lex.WordAt(text, w, at+len(w)) {
		if sentenceAt(text, at) {
			n++
		}
	}
	return n
}

// sentenceAt: the word at byte at of text starts it, or a sentence.
func sentenceAt(text string, at int) bool {
	pre := strings.TrimSpace(lex.StripNotes(text[:at]))
	return pre == "" || fullStop(pre)
}

// parenCaseDoubts records, in a script that shows parentheticals in
// capitals (small caps: smallParens of them, read as typed), each
// parenthetical on its own line or opening a speech whose reading is
// not the standard's: lower case, names and "I" kept ("(In English)" →
// "(in English)"; standardParen). Where most of the script's
// parentheticals show capitals (caps), their capitals are a second
// alternative. In a speech's two columns (scope "dual-columns") and in
// other speeches ("speeches") apart: a script may type them otherwise
// there.
func parenCaseDoubts(out lex.Screenplay, body []line, smallParens int, caps bool, ds doubts) {
	if smallParens < 3 {
		return
	}
	keep := keptWords(out, body)
	dual := false
	for k := range out {
		switch out[k].Type {
		case lex.TypeDualOpen:
			dual = true
		case lex.TypeDualClose:
			dual = false
		}
		p := openingParen(out[k])
		// (one not closed: its doubt first, lex.DoubtParenOpen)
		if p == "" || openParen(p) || !strings.ContainsFunc(p, unicode.IsLetter) || lex.WordAt(out[k].Contents, p, 0) < 0 {
			continue
		}
		std := standardParen(p, keep)
		if std == p {
			continue
		}
		alts, reason := []string{std}, "read as typed; parentheticals are in lower case, names and I kept"
		if up := strings.ToUpper(p); caps && up != p {
			alts, reason = append(alts, up), reason+" (the script shows them in capitals)"
		}
		scope := "speeches"
		if dual {
			scope = "dual-columns"
		}
		ds.add(k, lex.Doubt{Kind: lex.DoubtParenCase, Scope: scope, Reading: p, Alternatives: alts, Reason: reason})
	}
}

// openingParen is the parenthetical row r is, or opens with (a speech
// starting with one), without the notes after it; "" if none.
func openingParen(r lex.Line) string {
	c := strings.TrimSpace(r.Contents)
	if n := strings.Index(c, "[["); n >= 0 {
		c = strings.TrimSpace(c[:n])
	}
	if !strings.HasPrefix(c, "(") {
		return ""
	}
	switch r.Type {
	case lex.TypeParen:
		return c
	case lex.TypeDialog:
		if e := strings.Index(c, ")"); e > 0 {
			return c[:e+1]
		}
	}
	return ""
}

// keptWords are the words (in lower case) a parenthetical keeps their
// capital in: the script's names, the words it writes with a capital
// inside a sentence and never in lower case (countCases), and the names
// of languages, peoples and the like (properWords).
func keptWords(out lex.Screenplay, body []line) func(w string) bool {
	cc := countCases(body)
	names := map[string]bool{}
	for _, r := range out {
		if r.Type == lex.TypeSpeaker {
			for _, w := range speechWord.FindAllString(baseName(contd.ReplaceAllString(r.Contents, "")), -1) {
				names[strings.ToLower(w)] = true
			}
		}
	}
	return func(w string) bool {
		return names[w] || properWords[w] || cc.capital[w] >= 2 && cc.lower[w] == 0
	}
}

// standardParen is parenthetical p as the standard writes it: in lower
// case, but for the pronoun I ("I'm") and the words keep keeps (names).
// One in capitals throughout goes to lower case so; in one of mixed
// case only its first word's capital goes (a sentence's: "(In
// English)"), the capitals inside it being the typist's own.
func standardParen(p string, keep func(string) bool) string {
	allCaps := !strings.ContainsFunc(p, unicode.IsLower)
	var b strings.Builder
	last := 0
	for n, m := range speechWord.FindAllStringIndex(p, -1) {
		w := p[m[0]:m[1]]
		lw := strings.ToLower(w)
		first, size := utf8.DecodeRuneInString(w)
		titled := unicode.IsUpper(first) && w[size:] == strings.ToLower(w[size:])
		out := w
		switch {
		case pronounI(lw):
			out = "I" + lw[1:]
		case keep(possessed(lw)):
			if allCaps {
				out = capitalFirst(lw)
			}
		case allCaps || n == 0 && titled:
			out = lw
		}
		b.WriteString(p[last:m[0]])
		b.WriteString(out)
		last = m[1]
	}
	b.WriteString(p[last:])
	return b.String()
}

// possessed is w without its possessive "'s" ("anna's": "anna").
func possessed(w string) string {
	for _, s := range []string{"'s", "’s"} {
		if b, ok := strings.CutSuffix(w, s); ok && b != "" {
			return b
		}
	}
	return w
}

// pronounI: w (in lower case) is the pronoun I, or I with its verb
// ("i'm", "i’ll").
func pronounI(w string) bool {
	if w == "i" {
		return true
	}
	for _, s := range []string{"'", "’"} {
		if rest, ok := strings.CutPrefix(w, "i"+s); ok {
			switch rest {
			case "m", "ll", "d", "ve":
				return true
			}
		}
	}
	return false
}

// parenOpenDoubts records each parenthetical never closed: where a row
// of parenthetical goes on under it, the two may be one; else it may end
// where it does.
func parenOpenDoubts(out lex.Screenplay, ds doubts) {
	for k := range out {
		c := strings.TrimSpace(lex.StripNotes(out[k].Contents))
		if out[k].Type != lex.TypeParen || !strings.HasPrefix(c, "(") || !openParen(c) || scattered(c) {
			continue
		}
		if k+1 < len(out) {
			if alt, reason := closedUnder(c, out[k+1]); alt != nil {
				ds.rows(k, 2, lex.DoubtParenOpen, reason, alt)
				continue
			}
		}
		ws := strings.Fields(c)
		r, _ := utf8.DecodeLastRuneInString(c)
		if last := ws[len(ws)-1]; len(ws) > 1 && unicode.IsLetter(r) && !strings.Contains(out[k].Contents, "[[") {
			ds.add(k, lex.Doubt{Kind: lex.DoubtParenOpen, Reason: "a parenthetical not closed; it may end here",
				Reading: last, Alternatives: []string{last + ")"}})
		}
	}
}

// closedUnder is what the parenthetical c, not closed, and the row
// under it may be instead, and why: one parenthetical, the row a
// parenthetical's rest; or the speech under it closing it ("(suddenly
// -" / "quite sharp) Go."), what comes before its bracket the
// parenthetical's. Nil when the row closes nothing.
func closedUnder(c string, next lex.Line) (lex.Screenplay, string) {
	n := strings.TrimSpace(lex.StripNotes(next.Contents))
	switch next.Type {
	case lex.TypeParen:
		if !strings.HasPrefix(n, "(") && strings.HasSuffix(n, ")") {
			return lex.Screenplay{{Type: lex.TypeParen, Contents: joinWrapped(c, n)}},
				"a parenthetical not closed, the next row closing it: they may be one"
		}
	case lex.TypeDialog:
		if e := strings.Index(n, ")"); e > 0 && !strings.Contains(n[:e], "(") && !scattered(n[:e]) {
			alt := lex.Screenplay{{Type: lex.TypeParen, Contents: joinWrapped(c, n[:e+1])}}
			if rest := strings.TrimSpace(n[e+1:]); rest != "" {
				alt = append(alt, lex.Line{Type: lex.TypeDialog, Contents: rest})
			}
			return alt, "a parenthetical not closed, the speech under it closing it: it may go on there"
		}
	}
	return nil, ""
}

// scattered: text is letters strewn apart rather than words ("r s M k S
// o"), a text layer read in the wrong order: no doubt about it is worth
// a note.
func scattered(text string) bool {
	ws := strings.Fields(strings.Trim(text, "() "))
	if len(ws) == 0 {
		return true
	}
	n := 0
	for _, w := range ws {
		n += letters(w)
	}
	return n < 3 || float64(n)/float64(len(ws)) < 2.5
}
