package lex

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Names are the words a script writes as names, from the way it writes
// them: for setting a text's case right where it lost it (small
// capitals read in lower case, a speech typed in capitals) without
// losing its names. A word is a name by the evidence of the script:
//
//   - it is written with a capital inside a sentence (not as its first
//     word), twice or more ("the script writes Adam elsewhere");
//   - it is the name of a language, a people, a faith, a month or a day
//     (English writes those with a capital: "german", "monday");
//   - it is joined to a word that is a name by the evidence above, as a
//     pair set off from the sentence around it ("his daughters, Lidia
//     and zofia, died");
//
// and never written in lower case where its case shows: a word the
// script also writes in lower case is a word of the language that some
// sentence gives a capital ("Union" of "Soviet Union"), not a name.
//
// A word of a speaking character's cue, or one written in capitals in
// the action, is no evidence of its own that the word is a name: cues
// are as often a role (VOICE, GUARD, WOMAN, BARTENDER), and capitals in
// the action as often a sound or the camera (BANG, PULLS BACK); measured
// on 585 screenplays with their action's case hidden, either made notes
// more than half of them wrong, with or without one capital inside a
// sentence besides. They are evidence that a name with no speech under
// it is a character's (Character): one introduced in capitals in the
// action ("MARC'S WIFE too"), or one whose every word is a name or a
// speaking character's.
type Names struct {
	words map[string]*wordUse // by the word in lower case
	// introduced are the runs of words in capitals inside lines in mixed
	// case, as written ("MARC'S WIFE"), by how often
	introduced map[string]int
}

// wordUse is how a script writes a word.
type wordUse struct {
	cue, capital, lower int
	spell               map[string]int    // its spellings with a capital inside a sentence
	joined              map[string]string // the words (in lower case) joined to it, and the pair as written
}

// NameGuess is a word a script writes as a name: its spelling and the
// evidence for it, in words.
type NameGuess struct {
	Spelling string // "Adam", "McDonald"
	// Reason: "the script writes Adam elsewhere", "paired with a name,
	// “Lidia and zofia” (the script writes Lidia elsewhere)"
	Reason string
}

// CaseSpan is a piece of a line's text; Hidden: its case does not show (a
// word processor's small capitals, read in lower case: a word in lower
// case in it may be a name; one with a capital shows it).
type CaseSpan struct {
	Text   string
	Hidden bool
}

// NewNames is a script's names, none known yet: Add and AddCue tell it
// the script's words.
func NewNames() *Names {
	return &Names{words: map[string]*wordUse{}, introduced: map[string]int{}}
}

// NamesOf are the names script s writes, from its action, speeches and
// parentheticals, centred lines and lyrics, and the names of its
// speaking characters (AddCues).
func NamesOf(s Screenplay) *Names {
	n := NewNames()
	n.AddCues(s)
	for _, l := range s {
		switch l.Type {
		case TypeAction, TypeDialog, TypeParen, TypeCenter, TypeLyrics:
			n.Add(CaseSpan{Text: StripNotes(l.Contents)})
		}
	}
	return n
}

// AddCues counts the cues of s with a speech under them (AddCue).
func (n *Names) AddCues(s Screenplay) {
	cue := ""
	for _, l := range s {
		switch l.Type {
		case TypeSpeaker:
			cue = l.Contents
		case TypeDialog:
			if cue != "" {
				n.AddCue(cue)
			}
			cue = ""
		case TypeParen, TypeEmpty, TypeNewPage, TypeDualNext:
		default:
			cue = ""
		}
	}
}

// nameWord is a word: letters, with hyphens inside ("Esperanto-speakers").
var nameWord = regexp.MustCompile(`\p{L}+(?:-\p{L}*)*`)

// CueName is a cue's name without its extension ((V.O.), (CONT'D)) and
// dual dialogue's mark (^).
func CueName(cue string) string {
	if i := strings.Index(cue, "("); i >= 0 {
		cue = cue[:i]
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(cue), "^"))
}

// AddCue counts the words of a speaking character's cue (a cue with a
// speech under it).
func (n *Names) AddCue(cue string) {
	for _, w := range nameWord.FindAllString(CueName(cue), -1) {
		if utf8.RuneCountInString(w) >= 2 {
			n.use(strings.ToLower(w)).cue++
		}
	}
}

func (n *Names) use(w string) *wordUse {
	u := n.words[w]
	if u == nil {
		u = &wordUse{}
		n.words[w] = u
	}
	return u
}

// nameTok is a word of a line given to Names.Add.
type nameTok struct {
	text   string
	before string // the text between it and the word before
	hidden bool
	mid    bool // inside a sentence
}

// nameToks are a line's words.
type nameToks []nameTok

// tokens are the words of spans, and whether any is in lower case
// (shown or not).
func tokens(spans []CaseSpan) (ws nameToks, mixed bool) {
	sep := ""
	for _, sp := range spans {
		last := 0
		for _, m := range nameWord.FindAllStringIndex(sp.Text, -1) {
			sep += sp.Text[last:m[0]]
			w := sp.Text[m[0]:m[1]]
			ws = append(ws, nameTok{text: w, before: sep, hidden: sp.Hidden, mid: len(ws) > 0 && midSentence(sep)})
			sep, last = "", m[1]
			mixed = mixed || strings.ContainsFunc(w, unicode.IsLower)
		}
		sep += sp.Text[last:] + " "
	}
	return ws, mixed
}

func (ws nameToks) upper(i int) bool { return !strings.ContainsFunc(ws[i].text, unicode.IsLower) }

// sepIs: the text before word i, without spaces, is one of s.
func (ws nameToks) sepIs(i int, s ...string) bool {
	t := strings.TrimSpace(ws[i].before)
	for _, x := range s {
		if t == x {
			return true
		}
	}
	return false
}

// conj: word i is "and", "or" or "nor", between two words.
func (ws nameToks) conj(i int) bool {
	switch strings.ToLower(ws[i].text) {
	case "and", "or", "nor":
		return i > 0 && i+1 < len(ws) && ws.sepIs(i, "", ",") && ws.sepIs(i+1, "")
	}
	return false
}

// apart: word i is set off on its left (or right) side: the line's start
// or end, or punctuation.
func (ws nameToks) apart(i int, left bool) bool {
	if left {
		if i == 0 {
			return true
		}
		t := strings.TrimSpace(ws[i].before)
		return t != "" && strings.ContainsAny(t[len(t)-1:], ",;:(")
	}
	if i+1 == len(ws) {
		return true
	}
	t := strings.TrimSpace(ws[i+1].before)
	return t != "" && strings.ContainsAny(t[:1], ",;:.!?)")
}

// pairAt is the word word i is joined to as a pair of single words, set
// off from the sentence around them, and the pair as written: "his
// daughters, Lidia and zofia, died", "Anna, Ben and carl." (not "the
// door opens and Beth comes in", "Beth, pale and trembling,"); -1 if
// none.
func (ws nameToks) pairAt(i int) (int, string) {
	j := -1
	switch {
	case i >= 1 && ws.sepIs(i, "&"):
		j = i - 1
	case i >= 2 && ws.conj(i-1):
		j = i - 2
	}
	if j < 0 || ws.conj(j) || !ws.apart(j, true) || !ws.apart(i, false) {
		return -1, ""
	}
	pair := ws[j].text
	if j < i-1 {
		pair += ws[i-1].before + ws[i-1].text
	}
	return j, strings.Join(strings.Fields(pair+ws[i].before+ws[i].text), " ")
}

// count counts how word w is written.
func (n *Names) count(w nameTok, upper bool) {
	lw := strings.ToLower(w.text)
	u := n.use(lw)
	first, size := utf8.DecodeRuneInString(w.text)
	switch {
	case upper:
	case unicode.IsUpper(first) && w.mid && strings.ContainsFunc(w.text[size:], unicode.IsLower):
		u.capital++
		if u.spell == nil {
			u.spell = map[string]int{}
		}
		u.spell[w.text]++
	case w.text == lw && !w.hidden:
		u.lower++
	}
}

// Add counts the words of a line (or a paragraph) of action or speech,
// set out in spans.
func (n *Names) Add(spans ...CaseSpan) {
	ws, mixed := tokens(spans)
	var phrase []string // the run of words in capitals going on
	introduce := func() {
		long := false
		for _, w := range phrase {
			long = long || utf8.RuneCountInString(w) >= 2
		}
		if long && mixed {
			n.introduced[strings.Join(phrase, " ")]++
		}
		phrase = phrase[:0]
	}
	for i, w := range ws {
		upper := ws.upper(i)
		n.count(w, upper)
		if !upper || len(phrase) > 0 && !ws.sepIs(i, "", "'", "’") {
			introduce()
		}
		if upper {
			phrase = append(phrase, w.text)
		}
		if j, pair := ws.pairAt(i); j >= 0 {
			a, b := strings.ToLower(ws[j].text), strings.ToLower(w.text)
			n.join(a, b, pair)
			n.join(b, a, pair)
		}
	}
	introduce()
}

// join records words a and b (in lower case) joined as a pair, as
// written ("Lidia and zofia").
func (n *Names) join(a, b, pair string) {
	u := n.use(a)
	if u.joined == nil {
		u.joined = map[string]string{}
	}
	if _, ok := u.joined[b]; !ok {
		u.joined[b] = pair
	}
}

// midSentence: a word after a word, with sep between them, is inside a
// sentence: no sentence's end or colon, quote or dash between.
func midSentence(sep string) bool {
	t := strings.TrimSpace(sep)
	if t == "" {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(t)
	return unicode.IsDigit(r) || r == ','
}

// Guess is word w (in any case) as a name, if the script's evidence
// makes it one (see Names).
func (n *Names) Guess(w string) (NameGuess, bool) {
	if n == nil {
		return NameGuess{}, false
	}
	lw := strings.ToLower(w)
	if g, ok := n.own(lw); ok {
		return g, true
	}
	u := n.words[lw]
	if u == nil || u.lower > 0 {
		return NameGuess{}, false
	}
	var by []string
	for o := range u.joined {
		if _, ok := n.own(o); ok {
			by = append(by, o)
		}
	}
	if len(by) == 0 {
		return NameGuess{}, false
	}
	sort.Strings(by)
	g, _ := n.own(by[0])
	reason := "paired with a name, “" + u.joined[by[0]] + "” (" + g.Reason + ")"
	return NameGuess{Spelling: n.spelling(lw), Reason: reason}, true
}

// Speaking: word w (in any case) is a word of a speaking character's
// cue and never written in lower case where its case shows: a word to
// keep as the cue writes it where the character is named ("(to Megumi)"),
// not a word of the language that a cue has too ("AND", "OF", "FRIEND":
// written in lower case elsewhere). Not evidence of a name on its own
// (see Names): a cue is as often a role.
func (n *Names) Speaking(w string) bool {
	if n == nil {
		return false
	}
	u := n.words[strings.ToLower(w)]
	return u != nil && u.cue > 0 && u.lower == 0
}

// own is word lw (in lower case) as a name by its own evidence, not by
// the words joined to it.
func (n *Names) own(lw string) (NameGuess, bool) {
	u := n.words[lw]
	if u == nil {
		u = &wordUse{}
	}
	if u.lower > 0 {
		return NameGuess{}, false
	}
	sp := n.spelling(lw)
	switch {
	case u.capital >= 2:
		return NameGuess{Spelling: sp, Reason: "the script writes " + sp + " elsewhere"}, true
	case properWords[lw]:
		return NameGuess{Spelling: sp, Reason: "a name of a language, people or faith, a month or a day"}, true
	}
	return NameGuess{}, false
}

// spelling is how the script writes word lw with a capital: its most
// usual spelling inside a sentence ("McDonald"), else its first letter
// a capital.
func (n *Names) spelling(lw string) string {
	best, most := "", 0
	if u := n.words[lw]; u != nil {
		for s, c := range u.spell {
			if c > most || c == most && s < best {
				best, most = s, c
			}
		}
	}
	if best != "" {
		return best
	}
	return capitalFirst(lw)
}

// Character is the evidence that name (a cue's, in capitals, its
// extension left out) is a character's, if there is any: it is
// introduced in capitals in a line in mixed case ("MARC'S WIFE too"),
// or every word of it is a name.
func (n *Names) Character(name string) (string, bool) {
	if n == nil {
		return "", false
	}
	name = CueName(name)
	ws := nameWord.FindAllString(name, -1)
	if n.introduced[strings.Join(ws, " ")] > 0 {
		return fmt.Sprintf("introduced in capitals in the action (%s)", name), true
	}
	var why []string
	for _, w := range ws {
		if utf8.RuneCountInString(w) < 2 {
			continue
		}
		if g, ok := n.Guess(w); ok {
			why = append(why, g.Spelling+": "+g.Reason)
			continue
		}
		if u := n.words[strings.ToLower(w)]; u != nil && u.cue > 0 {
			why = append(why, w+": a speaking character's name")
			continue
		}
		return "", false
	}
	if len(why) == 0 {
		return "", false
	}
	return strings.Join(why, "; "), true
}

func capitalFirst(text string) string {
	for k, r := range text {
		if unicode.IsLetter(r) {
			return text[:k] + string(unicode.ToUpper(r)) + text[k+utf8.RuneLen(r):]
		}
	}
	return text
}

// ProperWord: English writes word w (in lower case) with a capital: the
// name of a language, a people or a faith, a month or a day.
func ProperWord(w string) bool { return properWords[w] }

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

// Case is a way of setting a text's letters (Names.Recase).
type Case int

const (
	CaseUpper    Case = iota // all in capitals
	CaseLower                // all in lower case
	CaseSentence             // a capital at each sentence's start, the names and "I"
	CaseTitle                // a capital at each word's start but the short words inside ("of", "the"); names as spelled
)

// minorWords are the words title case leaves in lower case inside a
// title.
var minorWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an the and but or nor for so yet of in on at to by up as
		from with into onto over per via vs`) {
		minorWords[w] = true
	}
}

// Recase is text set in case c (its notes, [[…]], as they are in
// sentence and title case). In sentence and title case, the words
// the script writes as names (Guess) take its spelling, and the pronoun
// I its capital ("I'm"); n may be nil (no names known).
func (n *Names) Recase(text string, c Case) string {
	switch c {
	case CaseUpper:
		return strings.ToUpper(text)
	case CaseLower:
		return strings.ToLower(text)
	}
	ms := nameWord.FindAllStringIndex(text, -1)
	var b strings.Builder
	last := 0
	for k, m := range ms {
		w := strings.ToLower(text[m[0]:m[1]])
		before := text[last:m[0]]
		// a word's end after an apostrophe ("don't", "Anna's") goes on
		// in lower case
		inside := k > 0 && (before == "'" || before == "’")
		start := k == 0 || sentenceEnd(before, c == CaseTitle)
		out := w
		switch g, name := n.Guess(w); {
		case strings.LastIndex(text[:m[0]], "[[") > strings.LastIndex(text[:m[0]], "]]"):
			out = text[m[0]:m[1]] // (a note's, as it is)
		case inside:
		case name:
			out = g.Spelling
		case w == "i":
			out = "I"
		case start:
			out = capitalFirst(w)
		case c == CaseTitle && (!minorWords[w] || k == len(ms)-1):
			out = capitalFirst(w)
		}
		b.WriteString(before)
		b.WriteString(out)
		last = m[1]
	}
	b.WriteString(text[last:])
	return b.String()
}

// sentenceEnd: text between two words ends a sentence; in a title, a
// colon or a dash starts its part again.
func sentenceEnd(text string, title bool) bool {
	return strings.ContainsAny(text, ".!?\n") || title && strings.ContainsAny(text, ":—–")
}
