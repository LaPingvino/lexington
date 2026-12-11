// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package timing

import (
	"cmp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/textfrag"
)

// Matching a cut's timed lines to a script's (Align): Accolade's
// adaptation links the other way round. Each entry's words are looked
// for in the script's speeches (and its action, for SDH), compared as
// textfrag.Words reads them (case, quotes and punctuation aside), in
// the order of the film:
//
//  1. Anchors: entries of three words or more whose words are in the
//     script once, word for word. Those in the script's order (the
//     longest run of them that is) fix the film to the script; an
//     anchor out of that order is matched as the others are.
//  2. Between two anchors, each entry is looked for after the one
//     before it: word for word first, then near (a line changed on the
//     set or in the cut: four words or more, at most a quarter of them
//     added, dropped or changed), the first that fits; then before it,
//     back to the anchor, among the words no entry took. So a "Yes."
//     said twice lands on each of the script's in turn, and an
//     improvised one where the script has none between the anchors is
//     an added line, not the next scene's.
//  3. An entry of four words or more found nowhere there is looked for
//     in the whole script, among the words no entry took: one place is
//     its match (a scene moved in the cut), several are ambiguous, said
//     as such with the places.
//
// An entry that matches nothing is an added line; a script line (a
// speech, or an action paragraph) whose words no entry matched is cut.

// Unit is a line of the script the entries are matched to: a speech
// (its dialogue and lyrics; not its parentheticals) or, with SDH, an
// action paragraph.
type Unit struct {
	Kind    lex.ElementType // lex.TypeDialog for a speech, lex.TypeAction
	Speaker string          // the character, in capitals, as cues name them; "" for action
	Cue     string          // the cue as written
	Text    string          // its text, plain: rows joined by a space
	Rows    []int           // its rows in the screenplay
	Source  int             // the Fountain line of its first row (0: not known)
	Scene   string          // the heading of the scene it is in
	// Translation is the unit that translates it (the dual dialogue side
	// whose cue is marked (TRANSLATION) or (SUBTITLE)), Translates the
	// one it translates; -1 for none.
	Translation, Translates int
	// Words are its words in the Script's Text.
	textfrag.Range
}

// Script is a screenplay's units, and their text with its words indexed
// (the units' texts, each after a blank line).
type Script struct {
	Units []Unit
	// Action: its action paragraphs are units too (SDH).
	Action bool
	*textfrag.Text
	unitOf []int    // each word's unit
	spans  [][2]int // each unit's place in Text, in bytes
}

// NewScript is a screenplay's units: its speeches, and its action
// paragraphs too with action (for SDH).
func NewScript(s lex.Screenplay, action bool) *Script {
	r := unitReader{action: action, cur: -1}
	for i, l := range s {
		r.row(i, l)
	}
	return newScript(r.units, action)
}

// unitReader reads a screenplay's rows into units.
type unitReader struct {
	action bool
	units  []Unit
	scene  string
	cur    int   // the unit being read, -1 none
	dual   []int // the units of the dual dialogue being read
	inDual bool
}

// plain is a row's text without notes and emphasis.
func plain(c string) string { return strings.TrimSpace(lex.Unstyled(lex.StripNotes(c))) }

// open starts a unit.
func (r *unitReader) open(u Unit) {
	u.Scene, u.Translation, u.Translates = r.scene, -1, -1
	r.units = append(r.units, u)
	r.cur = len(r.units) - 1
}

// add adds a row's text to the unit being read.
func (r *unitReader) add(row int, text string) {
	if text == "" {
		return
	}
	u := &r.units[r.cur]
	if u.Text != "" {
		u.Text += " "
	}
	u.Text += text
	u.Rows = append(u.Rows, row)
}

// reading reports whether a unit of a kind is being read.
func (r *unitReader) reading(kind lex.ElementType) bool {
	return r.cur >= 0 && r.units[r.cur].Kind == kind
}

func (r *unitReader) row(i int, l lex.Line) {
	switch l.Type {
	case lex.TypeScene:
		r.scene, _ = lex.SceneNumber(l.Contents)
		r.scene, r.cur = strings.TrimSpace(r.scene), -1
	case lex.TypeSpeaker:
		r.open(Unit{Kind: lex.TypeDialog, Speaker: CueName(l.Contents), Cue: plain(l.Contents), Source: l.Source})
		if r.inDual {
			r.dual = append(r.dual, r.cur)
		}
	case lex.TypeDialog, lex.TypeLyrics:
		if r.reading(lex.TypeDialog) {
			r.add(i, plain(l.Contents))
		}
	case lex.TypeParen, lex.TypeDualNext:
	case lex.TypeAction:
		switch {
		case !r.action:
			r.cur = -1
		case !r.reading(lex.TypeAction):
			r.open(Unit{Kind: lex.TypeAction, Source: l.Source})
			fallthrough
		default:
			r.add(i, plain(l.Contents))
		}
	case lex.TypeDualOpen:
		r.inDual, r.dual = true, nil
	case lex.TypeDualClose:
		r.inDual, r.cur = false, -1
		pairTranslations(r.units, r.dual)
	default:
		r.cur = -1
	}
}

// newScript is the script of units: those with text, their words
// indexed.
func newScript(units []Unit, action bool) *Script {
	var b strings.Builder
	var kept []Unit
	var spans [][2]int
	index := map[int]int{} // each unit kept's place among them
	for i, u := range units {
		if u.Text == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		spans = append(spans, [2]int{b.Len(), b.Len() + len(u.Text)})
		b.WriteString(u.Text)
		index[i] = len(kept)
		kept = append(kept, u)
	}
	re := func(i int) int {
		if j, ok := index[i]; ok {
			return j
		}
		return -1
	}
	for i := range kept {
		kept[i].Translation, kept[i].Translates = re(kept[i].Translation), re(kept[i].Translates)
	}
	sc := &Script{Units: kept, Action: action, Text: textfrag.NewText(b.String()), spans: spans}
	sc.unitOf = make([]int, len(sc.Words))
	end, u := 0, 0 // the unit's end in the text, in bytes
	if len(kept) > 0 {
		end = len(kept[0].Text)
	}
	for w := range sc.Words {
		for u < len(kept)-1 && sc.Spans[w][0] >= end {
			u++
			end += 2 + len(kept[u].Text)
		}
		sc.unitOf[w] = u
	}
	for i := range kept {
		kept[i].From, kept[i].To = 0, 0 // (no words: punctuation only)
	}
	for w := len(sc.unitOf) - 1; w >= 0; w-- {
		u := sc.unitOf[w]
		if kept[u].To == 0 {
			kept[u].To = w + 1
		}
		kept[u].From = w
	}
	return sc
}

// pairTranslations ties the two sides of a dual dialogue when one's cue
// is marked as the other's translation.
func pairTranslations(units []Unit, sides []int) {
	if len(sides) != 2 {
		return
	}
	a, b := sides[0], sides[1]
	switch {
	case lex.IsTranslationCue(units[b].Cue) && !lex.IsTranslationCue(units[a].Cue):
		units[a].Translation, units[b].Translates = b, a
	case lex.IsTranslationCue(units[a].Cue) && !lex.IsTranslationCue(units[b].Cue):
		units[b].Translation, units[a].Translates = a, b
	}
}

// CueName is the character a cue (or a timing file's speaker) names: in
// capitals, without notes, extension ((V.O.)) and Fountain's @ and ^.
func CueName(cue string) string {
	n := strings.TrimSpace(lex.StripNotes(cue))
	n = strings.TrimSpace(strings.TrimSuffix(n, "^"))
	n = strings.TrimPrefix(n, "@")
	if i := strings.Index(n, "("); i >= 0 {
		n = n[:i]
	}
	return strings.ToUpper(strings.Join(strings.Fields(n), " "))
}

// UnitsIn are the units a range of the script's words is in, in order.
func (sc *Script) UnitsIn(r textfrag.Range) []int {
	var out []int
	for w := r.From; w < r.To && w < len(sc.unitOf); w++ {
		if u := sc.unitOf[w]; len(out) == 0 || out[len(out)-1] != u {
			out = append(out, u)
		}
	}
	return out
}

// Line is the script's text of a range of its words as a line to say:
// with the punctuation around the words (a closing full stop, an
// opening quote), the units' breaks as spaces. From a unit's first word
// it is from the unit's start, to its last to its end, and at the end of
// a sentence to the next one's opening: what is written before or after
// the words (a symbol, an emoji, a dash) is the line's.
func (sc *Script) Line(r textfrag.Range) string {
	if r.From >= r.To || r.To > len(sc.Words) {
		return ""
	}
	start, end := sc.lead(r.From), sc.Spans[r.To-1][1]
	if u := sc.Units[sc.unitOf[r.From]]; r.From == u.From {
		start = sc.spans[sc.unitOf[r.From]][0]
	}
	switch u := sc.Units[sc.unitOf[r.To-1]]; {
	case r.To == u.To:
		end = sc.spans[sc.unitOf[r.To-1]][1]
	case sc.sentenceEnd(r.To - 1):
		end = sc.lead(r.To)
	default:
		for end < len(sc.Text.Text) && !unicode.IsSpace(rune(sc.Text.Text[end])) {
			end++
		}
	}
	return strings.Join(strings.Fields(sc.Text.Text[start:end]), " ")
}

// abbreviations are the words a full stop after does not end a sentence
// with (as Words reads them).
var abbreviations = map[string]bool{"mr": true, "mrs": true, "ms": true, "dr": true, "st": true, "prof": true,
	"jr": true, "sr": true, "mt": true, "vs": true, "ft": true, "lt": true, "sgt": true, "capt": true,
	"col": true, "gen": true, "rev": true, "hon": true, "messrs": true}

// sentenceEnd reports whether a sentence ends after word w: its unit
// ends there, or a . ! ? or … followed by a space comes before the next
// word (not the full stop of an abbreviation: Mr., Dr.).
func (sc *Script) sentenceEnd(w int) bool {
	if w+1 >= len(sc.Words) || sc.unitOf[w+1] != sc.unitOf[w] {
		return true
	}
	gap := sc.Text.Text[sc.Spans[w][1]:sc.Spans[w+1][0]]
	stop := strings.IndexAny(gap, ".!?…")
	if stop < 0 || !strings.ContainsAny(gap[stop:], " \t\n") {
		return false
	}
	if abbreviations[sc.Words[w]] && strings.HasPrefix(gap, ".") && !strings.ContainsAny(gap, "!?…") &&
		strings.Count(gap, ".") == 1 {
		return false
	}
	return true
}

// lead is where word w starts with the opening punctuation before it (a
// quote, a bracket), in bytes.
func (sc *Script) lead(w int) int {
	start := sc.Spans[w][0]
	for start > 0 {
		c := rune(sc.Text.Text[start-1])
		if c >= 0x80 || unicode.IsSpace(c) || unicode.IsLetter(c) || unicode.IsDigit(c) || c == ',' || c == '.' {
			break
		}
		start--
	}
	return start
}

// Quality is how an entry was found in the script.
type Quality string

// The qualities.
const (
	Exact     Quality = "exact"     // its words, word for word
	Near      Quality = "near"      // nearly its words: the line was changed
	Ambiguous Quality = "ambiguous" // more than one place fits as well
	Added     Quality = "added"     // nowhere: a line not in the script
)

// Match is where an entry is in the script.
type Match struct {
	Quality Quality
	// Range is the script's words it matched (exact, near).
	textfrag.Range
	// Distance is how many words differ (near).
	Distance int
	// Candidates are the places that fit as well (ambiguous).
	Candidates []textfrag.Range
}

// Found reports whether the entry has its place in the script.
func (m Match) Found() bool { return m.Quality == Exact || m.Quality == Near }

// Result is a timing matched to a script: a match per entry, and the
// units no entry matched (cut).
type Result struct {
	Script  *Script
	Entries []Entry
	Matches []Match
	Cut     []int
}

// matcher is Align's state.
type matcher struct {
	sc   *Script
	es   []Entry
	ws   [][]string
	used []bool // the script's words an entry took
}

// Align matches entries to the script's units, in the film's order:
// by their start times (the result's Entries are so ordered).
func Align(sc *Script, es []Entry) *Result {
	es = slices.Clone(es)
	slices.SortStableFunc(es, func(a, b Entry) int { return cmp.Compare(a.Start, b.Start) })
	m := &matcher{sc: sc, es: es, ws: make([][]string, len(es)), used: make([]bool, len(sc.Words))}
	for i, e := range es {
		m.ws[i] = textfrag.Words(e.Text)
	}
	anchors := m.anchors()
	res := &Result{Script: sc, Entries: es, Matches: make([]Match, len(es))}
	cursor, back := 0, 0
	for i := range es {
		var mt Match
		if a, ok := anchors[i]; ok {
			mt = Match{Quality: Exact, Range: a}
			back = a.From
		} else {
			mt = m.search(i, cursor, back, m.regionEnd(anchors, i, cursor))
		}
		m.take(mt)
		if mt.Found() {
			cursor = mt.To
		}
		res.Matches[i] = mt
	}
	m.whole(res.Matches)
	res.Cut = m.cut()
	return res
}

// whole widens each near match to the edges of the sentences it is in,
// over the words no entry took: a line changed at its first or last
// word is found short of that word (dropping it costs what changing it
// does), and the line to say is the script's whole sentence. Not past
// a sentence: a speech's other sentences may be cut from the film.
// Done once all entries have their places, so that a speech said in
// several cues keeps each its part.
func (m *matcher) whole(ms []Match) {
	for i := range ms {
		mt := &ms[i]
		if mt.Quality != Near || mt.From >= mt.To {
			continue
		}
		for mt.From > 0 && !m.used[mt.From-1] && !m.sc.sentenceEnd(mt.From-1) {
			mt.From--
			m.used[mt.From] = true
		}
		for mt.To < len(m.sc.Words) && !m.used[mt.To] && !m.sc.sentenceEnd(mt.To-1) {
			m.used[mt.To] = true
			mt.To++
		}
		mt.Distance = textfrag.Distance(m.ws[i], m.sc.Words[mt.From:mt.To])
	}
}

// take marks a found match's words as taken.
func (m *matcher) take(mt Match) {
	if !mt.Found() {
		return
	}
	for w := mt.From; w < mt.To; w++ {
		m.used[w] = true
	}
}

// cut are the units none of whose words was taken, nor of the
// translation beside them (a speech and its translation are one line).
func (m *matcher) cut() []int {
	taken := func(i int) bool {
		if i < 0 {
			return false
		}
		u := m.sc.Units[i]
		for w := u.From; w < u.To; w++ {
			if m.used[w] {
				return true
			}
		}
		return false
	}
	var out []int
	for i, u := range m.sc.Units {
		if u.To > u.From && !taken(i) && !taken(u.Translation) && !taken(u.Translates) {
			out = append(out, i)
		}
	}
	return out
}

// anchors are the entries that fix the film to the script (step 1).
func (m *matcher) anchors() map[int]textfrag.Range {
	type cand struct {
		entry int
		at    textfrag.Range
	}
	var cs []cand
	for i, ws := range m.ws {
		if len(ws) < 3 {
			continue
		}
		if occ := m.sc.Occurrences(ws); len(occ) == 1 {
			cs = append(cs, cand{i, textfrag.Range{From: occ[0], To: occ[0] + len(ws)}})
		}
	}
	// the longest run of them in the script's order
	tails := []int{} // tails[k]: the cs index ending a run of k+1 with the lowest place
	prev := make([]int, len(cs))
	for i, c := range cs {
		k := sort.Search(len(tails), func(k int) bool { return cs[tails[k]].at.From >= c.at.From })
		if k > 0 {
			prev[i] = tails[k-1]
		} else {
			prev[i] = -1
		}
		if k == len(tails) {
			tails = append(tails, i)
		} else {
			tails[k] = i
		}
	}
	out := map[int]textfrag.Range{}
	if len(tails) == 0 {
		return out
	}
	for i := tails[len(tails)-1]; i >= 0; i = prev[i] {
		out[cs[i].entry] = cs[i].at
	}
	// overlapping anchors (one line said twice): the first only
	last := -1
	keys := make([]int, 0, len(out))
	for k := range out {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	for _, k := range keys {
		if out[k].From < last {
			delete(out, k)
			continue
		}
		last = out[k].To
	}
	return out
}

// window is how far after a match a line is looked for when no anchor
// lies ahead in the script (after a scene the cut moved).
const window = 300

// regionEnd is where entry i is looked for up to: the next anchor's
// place, when it is after cursor.
func (m *matcher) regionEnd(anchors map[int]textfrag.Range, i, cursor int) int {
	next := len(m.sc.Words)
	for j := i + 1; j < len(m.ws); j++ {
		if a, ok := anchors[j]; ok {
			next = a.From
			break
		}
	}
	if next < cursor {
		next = min(len(m.sc.Words), cursor+window)
	}
	return next
}

// free reports whether no entry took a range's words.
func (m *matcher) free(r textfrag.Range) bool {
	for w := r.From; w < r.To; w++ {
		if m.used[w] {
			return false
		}
	}
	return true
}

// search looks for entry i (steps 2 and 3): after cursor up to end,
// then from back to cursor, then (four words or more) anywhere.
func (m *matcher) search(i, cursor, back, end int) Match {
	ws := m.ws[i]
	if len(ws) == 0 {
		return Match{Quality: Added}
	}
	speaker := CueName(m.es[i].Speaker)
	if mt, ok := m.within(ws, speaker, cursor, end); ok {
		return mt
	}
	if mt, ok := m.within(ws, speaker, back, cursor); ok {
		return mt
	}
	if len(ws) < 4 {
		return Match{Quality: Added}
	}
	var exact []textfrag.Range
	for _, w := range m.sc.Occurrences(ws) {
		if r := (textfrag.Range{From: w, To: w + len(ws)}); m.free(r) {
			exact = append(exact, r)
		}
	}
	switch {
	case len(exact) == 1:
		return Match{Quality: Exact, Range: exact[0]}
	case len(exact) > 1:
		return Match{Quality: Ambiguous, Candidates: exact}
	}
	var near []textfrag.Near
	for _, n := range m.sc.Nearest(ws, 0, len(m.sc.Words), nearLimit(ws)) {
		if m.free(n.Range) {
			near = append(near, n)
		}
	}
	switch {
	case len(near) == 1:
		return Match{Quality: Near, Range: near[0].Range, Distance: near[0].Distance}
	case len(near) > 1:
		mt := Match{Quality: Ambiguous}
		for _, n := range near {
			mt.Candidates = append(mt.Candidates, n.Range)
		}
		return mt
	}
	return Match{Quality: Added}
}

// nearLimit is how many words may differ for a near match: a quarter
// (at least one), and none under four words.
func nearLimit(ws []string) int {
	if len(ws) < 4 {
		return 0
	}
	return max(1, len(ws)/4)
}

// within looks for words in the script's words [from, to) no entry
// took: word for word, the first (the first of the speaker's, when the
// entry names one and a unit of theirs has them); else near, the
// nearest, the first of those.
func (m *matcher) within(ws []string, speaker string, from, to int) (Match, bool) {
	if from >= to {
		return Match{}, false
	}
	var first, theirs *textfrag.Range
	for _, w := range m.sc.Occurrences(ws) {
		r := textfrag.Range{From: w, To: w + len(ws)}
		if w < from || r.To > to || !m.free(r) {
			continue
		}
		if first == nil {
			first = &r
		}
		if speaker != "" && m.sc.Units[m.sc.unitOf[w]].Speaker == speaker {
			theirs = &r
			break
		}
		if speaker == "" {
			break
		}
	}
	switch {
	case theirs != nil:
		return Match{Quality: Exact, Range: *theirs}, true
	case first != nil:
		return Match{Quality: Exact, Range: *first}, true
	}
	if limit := nearLimit(ws); limit > 0 {
		for _, n := range m.sc.Nearest(ws, from, to, limit) {
			if m.free(n.Range) {
				return Match{Quality: Near, Range: n.Range, Distance: n.Distance}, true
			}
		}
	}
	return Match{}, false
}
