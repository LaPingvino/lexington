// Package fix applies corrections (rules.Correction) to a script: to
// its rows (Apply, for the command line's -fix over any format it
// reads), or to Fountain text, every line it does not change kept as it
// is (CorrectText, for an editor's undo and the writer's own text).
//
// A correction is applied line by line, from the top: each line it
// matches is changed as its actions say, the change taking in the lines
// it reaches (a cue's speech, a paragraph joined to it); a line a change
// took in is not matched again. Corrections are applied one after the
// other, each to what the one before made.
package fix

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// Env is what corrections need to know of the script: the words its
// scene headings start with (INT, EXT …), from its language.
type Env struct {
	Scenes []string
}

// EnvOf is the Env of a script in lang.
func EnvOf(lang rules.Language) Env { return Env{Scenes: lang.Scenes} }

// Change is one place a correction changes: rows [From, To) of the
// script it was applied to become After.
type Change struct {
	From, To int
	Before   lex.Screenplay
	After    lex.Screenplay
}

// Result is what one correction did: the rows it matched (of the script
// as it was before it) and its changes.
type Result struct {
	Key        string
	Correction rules.Correction
	Matched    []int
	Changes    []Change
}

// matcher is a correction ready to match rows.
type matcher struct {
	c        rules.Correction
	elements []string
	re       *regexp.Regexp
	names    []string
}

func newMatcher(c rules.Correction) (matcher, error) {
	if err := c.Validate(); err != nil {
		return matcher{}, err
	}
	re, names, err := c.Compiled()
	if err != nil {
		return matcher{}, err
	}
	return matcher{c: c, elements: c.Elements(), re: re, names: names}, nil
}

// bodyType: an element of the script's body a correction can look at.
func bodyType(t string) bool { return slices.Contains(rules.CorrectionElements, t) }

// Text is a row's text as a correction reads it: without its emphasis
// marks (and escapes), trimmed.
func Text(row lex.Line) string { return strings.TrimSpace(lex.Unstyled(row.Contents)) }

// wholeLine is the name of the part that is a row's whole text.
const wholeLine = "line"

// match is what the row's parts hold, by name ("line" its whole text),
// and whether it matches.
func (m matcher) match(row lex.Line) (map[string]string, bool) {
	if !bodyType(row.Type) || len(m.elements) > 0 && !slices.Contains(m.elements, row.Type) {
		return nil, false
	}
	if strings.TrimSpace(row.Contents) == "" {
		return nil, false
	}
	if m.c.Emphasis != "" && !hasEmphasis(row.Contents, m.c.Emphasis) {
		return nil, false
	}
	text := Text(row)
	g := map[string]string{wholeLine: text}
	switch {
	case m.c.Text != "":
		return g, exactText(row.Type, text) == m.c.Text
	case m.c.Word != "":
		return g, lex.WordAt(text, m.c.Word, 0) >= 0
	}
	if m.re == nil {
		return g, true
	}
	sub := m.re.FindStringSubmatch(text)
	if sub == nil {
		return nil, false
	}
	for k, n := range m.names {
		if k+1 < len(sub) {
			g[n] = strings.TrimSpace(sub[k+1])
		}
	}
	return g, true
}

// Matches are the rows of s the correction matches.
func Matches(s lex.Screenplay, c rules.Correction) ([]int, error) {
	m, err := newMatcher(c)
	if err != nil {
		return nil, err
	}
	var out []int
	for i, r := range s {
		if _, ok := m.match(r); ok {
			out = append(out, i)
		}
	}
	return out, nil
}

// Changes are the rows of s the correction matches and what it changes,
// in order, none overlapping.
func Changes(s lex.Screenplay, c rules.Correction, env Env) ([]int, []Change, error) {
	m, err := newMatcher(c)
	if err != nil {
		return nil, nil, err
	}
	a := applier{m: m, s: s, env: env}
	if c.Join == rules.JoinHyphens {
		a.words = wordCounts(s)
	}
	var matched []int
	var out []Change
	next := 0 // the first row not taken by a change yet
	for i, r := range s {
		g, ok := m.match(r)
		if !ok {
			continue
		}
		matched = append(matched, i)
		if i < next {
			continue
		}
		ch, ok := a.change(i, g)
		if !ok || ch.From < next || sameRows(ch.Before, ch.After) {
			continue
		}
		out = append(out, ch)
		next = ch.To
	}
	return matched, out, nil
}

// ApplyChanges is s with the changes made.
func ApplyChanges(s lex.Screenplay, cs []Change) lex.Screenplay {
	out := make(lex.Screenplay, 0, len(s))
	at := 0
	for _, c := range cs {
		out = append(out, s[at:c.From]...)
		out = append(out, c.After...)
		at = c.To
	}
	return append(out, s[at:]...)
}

// Apply is s with the corrections applied one after the other, and what
// each did. keys name them in the results (none: "1", "2"…).
func Apply(s lex.Screenplay, keys []string, cs []rules.Correction, env Env) (lex.Screenplay, []Result, error) {
	var res []Result
	for k, c := range cs {
		key := fmt.Sprint(k + 1)
		if k < len(keys) {
			key = keys[k]
		}
		matched, changes, err := Changes(s, c, env)
		if err != nil {
			return s, res, fmt.Errorf("%s: %w", key, err)
		}
		res = append(res, Result{Key: key, Correction: c, Matched: matched, Changes: changes})
		s = ApplyChanges(s, changes)
	}
	return s, res, nil
}

func sameRows(a, b lex.Screenplay) bool { return slices.Equal(a, b) }

// applier makes the changes of one correction to one script.
type applier struct {
	m     matcher
	s     lex.Screenplay
	env   Env
	words map[string]int
}

func blankRow(r lex.Line) bool { return r.Type == lex.TypeEmpty }

// emptyRow is a blank line.
var emptyRow = lex.Line{Type: lex.TypeEmpty}

// change is what the correction makes of the row i it matched (its parts
// g), and whether it changes it: its actions done in their order (Drop
// alone, or Result … Cue, Join), then the blank lines the rows made need.
func (a applier) change(i int, g map[string]string) (Change, bool) {
	c, s := a.m.c, a.s
	if c.Drop && c.Does() == rules.DoesDrop {
		return a.drop(i), true
	}
	cur := s[i]
	oldType := cur.Type
	cur.Contents = a.result(cur.Contents, g)
	if c.RemoveEmphasis != "" {
		cur.Contents = RemoveEmphasis(cur.Contents, c.RemoveEmphasis)
	}
	if c.Spaces != "" {
		cur.Contents = collapseSpaces(cur.Contents)
	}
	cur, split, splitKind := splitOff(cur, c.Split)
	if c.Word == "" {
		cur.Contents = WithCase(cur.Contents, c.Case)
	}
	if c.Element != "" {
		cur.Type, _ = rules.CorrectionElement(c.Element)
	}
	if cur.Type != oldType {
		cur.Element = "" // another program's type of action line
	}
	if cur.Type == lex.TypeScene {
		cur.Contents = headingWord(cur.Contents)
	}
	if inSpeech(oldType) && !inSpeech(cur.Type) && cur.Type != lex.TypeSpeaker && split == nil &&
		c.Cue == "" && c.Join == "" {
		if ch, ok := a.outOfSpeech(i, cur, oldType); ok {
			return ch, true
		}
	}
	after, to := a.retyped(cur, oldType, split, splitKind, i+1)
	if c.Cue != "" {
		after, to = a.underCue(lex.Line{Type: lex.TypeSpeaker, Contents: Fill(c.Cue, g)}, after, to)
	}
	switch c.Join {
	case rules.JoinLines:
		to = a.joinLines(after, to)
	case rules.JoinBlank:
		to = a.joinBlank(after, to)
	case rules.JoinHyphens:
		to = a.joinHyphens(after, to)
	}
	return Change{From: i, To: to, Before: s[i:to], After: a.paragraphs(after, i, to)}, true
}

// result is a row's text s (its parts g) with the correction's Result:
// the line rewritten from the parts; with Word, the word rewritten each
// place (and in Case); with Text, the text in its place, the line's
// notes and emphasis kept. As it is if none.
func (a applier) result(s string, g map[string]string) string {
	c := a.m.c
	switch {
	case c.Word != "":
		return a.rewritten(s, c.Word, cmp.Or(c.Result, c.Word), c.Case)
	case c.Text != "" && c.Result != "":
		if lex.WordAt(s, c.Text, 0) >= 0 {
			return a.rewritten(s, c.Text, c.Result, "")
		}
		return c.Result
	case c.Result != "":
		return Fill(c.Result, g)
	}
	return s
}

// drop is the change that takes row i out: one blank line left where it
// was between two.
func (a applier) drop(i int) Change {
	s := a.s
	ch := Change{From: i, To: i + 1}
	rest := i + 1
	for rest < len(s) && blankRow(s[rest]) {
		rest++
	}
	switch {
	case (i == 0 || blankRow(s[i-1]) || !bodyType(s[i-1].Type)) && i+1 < len(s) && blankRow(s[i+1]) && rest < len(s):
		ch.To = i + 2
	case i > 0 && blankRow(s[i-1]) && rest == len(s):
		ch.From = i - 1 // the last line: the blank line before it too
	}
	ch.Before = s[ch.From:ch.To]
	return ch
}

// splitOff is cur with the part Split (how) puts on a line of its own
// taken off, that part, and what it is (none: cur as it is).
func splitOff(cur lex.Line, how string) (lex.Line, []lex.Line, string) {
	switch how {
	case rules.SplitParen:
		m := gluedParen.FindStringSubmatch(cur.Contents)
		if m != nil && !cueExtension.MatchString(strings.TrimSpace(m[2])) {
			cur.Contents = strings.TrimSpace(m[1])
			return cur, []lex.Line{{Type: cur.Type, Contents: "(" + strings.TrimSpace(m[2]) + ")"}}, lex.TypeParen
		}
	case rules.SplitColon:
		before, after, ok := strings.Cut(cur.Contents, ":")
		if ok && strings.TrimSpace(before) != "" && strings.TrimSpace(after) != "" {
			cur.Contents = strings.TrimSpace(before)
			return cur, []lex.Line{{Type: cur.Type, Contents: strings.TrimSpace(after)}}, lex.TypeDialog
		}
	}
	return cur, nil, ""
}

// retyped are the rows the changed row cur (oldType before) and the part
// split off it make, with the speech a cue made takes in (the split part
// as splitKind) or a cue made something else gives up as action, from
// row to; and the first row after them.
func (a applier) retyped(cur lex.Line, oldType string, split []lex.Line, splitKind string,
	to int) (lex.Screenplay, int) {
	s := a.s
	after := lex.Screenplay{}
	if cur.Type == lex.TypeSpeaker {
		for k := range split {
			split[k].Type = splitKind
		}
		after = append(append(after, cur), split...)
		if oldType != lex.TypeSpeaker {
			// made a cue: the lines under it its speech
			var speech lex.Screenplay
			speech, to = a.speechUnder(to, allParens(split))
			after = append(after, speech...)
		}
		return after, to
	}
	for k := range split {
		split[k].Type = cur.Type
	}
	after = append(after, cur)
	after = append(after, split...)
	if oldType == lex.TypeSpeaker {
		// a cue no more: its speech is action
		for to < len(s) && (s[to].Type == lex.TypeDialog || s[to].Type == lex.TypeParen) {
			r := s[to]
			r.Type, r.Element = lex.TypeAction, ""
			after = append(after, r)
			to++
		}
	}
	return after, to
}

// inSpeech: a row of type t is part of a speech (its dialogue, a
// parenthetical).
func inSpeech(t string) bool { return t == lex.TypeDialog || t == lex.TypeParen }

// outOfSpeech is the change that takes row i out of its speech, made
// cur (an element no speech has: a long parenthetical that is really a
// direction made action), with the rows of the speech right after it
// the correction matches too: where a script would have them. Before
// the speech's first words, above its cue (above dual dialogue, the
// two columns running together); between its words, between two
// speeches, the second under its name again with (CONT'D); after its
// words, after it (after dual dialogue). A parenthetical made action
// loses its parentheses. Not ok for a row under no cue.
func (a applier) outOfSpeech(i int, cur lex.Line, oldType string) (Change, bool) {
	s := a.s
	cue, end, ok := speechAround(s, i)
	if !ok {
		return Change{}, false
	}
	moved, k := a.movedOut(i, end, cur, oldType)
	open, closeAt, ok := dualAround(s, cue, end)
	if !ok {
		return Change{}, false
	}
	pre, post := s[cue+1:i], s[k:end]
	var after lex.Screenplay
	from, to := cue, end
	switch {
	case !hasWords(pre) && open >= 0: // above dual dialogue
		from = open
		after = append(append(after, moved...), emptyRow)
		after = append(append(append(after, s[open:cue+1]...), pre...), post...)
	case !hasWords(pre): // above the cue
		after = append(append(after, moved...), emptyRow, s[cue])
		after = append(append(after, pre...), post...)
	case open >= 0: // after dual dialogue
		from, to = i, closeAt
		after = append(append(append(after, post...), s[end:closeAt]...), emptyRow)
		after = append(after, moved...)
	case hasWords(post): // between two speeches
		after = append(append(append(after, s[cue]), pre...), emptyRow)
		after = append(append(after, moved...), emptyRow, contdCue(s[cue]))
		after = append(after, post...)
	default: // after the speech
		from = i
		after = append(append(append(after, post...), emptyRow), moved...)
	}
	if to < len(s) && !blankRow(s[to]) && bodyType(s[to].Type) {
		after = append(after, emptyRow)
	}
	return Change{From: from, To: to, Before: s[from:to], After: after}, true
}

// speechAround is the cue of the speech row i is in and the first row
// after the speech; not ok for a row under no cue.
func speechAround(s lex.Screenplay, i int) (int, int, bool) {
	cue := i - 1
	for cue >= 0 && inSpeech(s[cue].Type) {
		cue--
	}
	if cue < 0 || s[cue].Type != lex.TypeSpeaker {
		return 0, 0, false
	}
	end := i + 1
	for end < len(s) && inSpeech(s[end].Type) {
		end++
	}
	return cue, end, true
}

// movedOut are the rows that leave the speech: cur (row i made
// something else) and the rows right after it, up to end, that the
// correction makes something else too; and the first row it leaves in.
func (a applier) movedOut(i, end int, cur lex.Line, oldType string) (lex.Screenplay, int) {
	s := a.s
	moved := lex.Screenplay{outOfParens(cur, oldType)}
	k := i + 1
	for ; k < end; k++ {
		g, ok := a.m.match(s[k])
		if !ok {
			break
		}
		r := a.retext(s[k], g)
		if inSpeech(r.Type) {
			break
		}
		moved = append(moved, outOfParens(r, s[k].Type))
	}
	return moved, k
}

// dualAround is the dual dialogue a speech (its cue, the row after it
// end) is a column of: its first row and the row after it; -1, -1 for a
// speech of its own. Not ok for a block not closed.
func dualAround(s lex.Screenplay, cue, end int) (int, int, bool) {
	if cue == 0 || s[cue-1].Type != lex.TypeDualOpen && s[cue-1].Type != lex.TypeDualNext {
		return -1, -1, true
	}
	open := cue - 1
	for open >= 0 && s[open].Type != lex.TypeDualOpen {
		open--
	}
	closeAt := end
	for closeAt < len(s) && s[closeAt].Type != lex.TypeDualClose {
		closeAt++
	}
	if open < 0 || closeAt >= len(s) {
		return 0, 0, false
	}
	return open, closeAt + 1, true
}

// retext is row r with the correction's changes to a line's own text and
// element (Result, RemoveEmphasis, Spaces, Case, Element), its parts g.
func (a applier) retext(r lex.Line, g map[string]string) lex.Line {
	c := a.m.c
	r.Contents = a.result(r.Contents, g)
	if c.RemoveEmphasis != "" {
		r.Contents = RemoveEmphasis(r.Contents, c.RemoveEmphasis)
	}
	if c.Spaces != "" {
		r.Contents = collapseSpaces(r.Contents)
	}
	if c.Word == "" {
		r.Contents = WithCase(r.Contents, c.Case)
	}
	if c.Element != "" {
		old := r.Type
		r.Type, _ = rules.CorrectionElement(c.Element)
		if r.Type != old {
			r.Element = ""
		}
	}
	return r
}

// hasWords: the rows have a line of dialogue.
func hasWords(rs lex.Screenplay) bool {
	return slices.ContainsFunc(rs, func(r lex.Line) bool { return r.Type == lex.TypeDialog })
}

// outOfParens is r, a parenthetical once (oldType), without the
// parentheses around its text, where they hold all of it ("(TO IMAGES
// OF …)"); its notes kept. As it is otherwise.
func outOfParens(r lex.Line, oldType string) lex.Line {
	if oldType != lex.TypeParen {
		return r
	}
	body, notes := r.Contents, ""
	if m := endNotes.FindStringIndex(body); m != nil {
		body, notes = body[:m[0]], body[m[0]:]
	}
	t := strings.TrimSpace(body)
	if !strings.HasPrefix(t, "(") || !strings.HasSuffix(t, ")") {
		return r
	}
	depth := 0
	for k, ch := range t {
		switch ch {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 && k < len(t)-1 {
				return r // "(A)(B)": two of them
			}
		}
	}
	r.Contents = strings.TrimSpace(t[1:len(t)-1]) + notes
	return r
}

// endNotes are the notes at a row's end.
var endNotes = regexp.MustCompile(`(?s)(\s*\[\[.*?\]\])+\s*$`)

// contdCue is a cue again over the rest of its speech: its name with
// (CONT'D), its notes and a dual mark left off.
func contdCue(r lex.Line) lex.Line {
	t := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(withoutNotes(r.Contents)), "^"))
	if !strings.Contains(strings.ToUpper(t), "CONT") {
		t += " (CONT'D)"
	}
	return lex.Line{Type: lex.TypeSpeaker, Contents: t}
}

// underCue are the rows after under the cue, as its speech with the rest
// of their paragraph from row to; and the first row after them.
func (a applier) underCue(cue lex.Line, after lex.Screenplay, to int) (lex.Screenplay, int) {
	s := a.s
	var sp lex.Screenplay
	for _, r := range after {
		sp = append(sp, asSpeech(r))
	}
	for to < len(s) && bodyType(s[to].Type) && !blankRow(s[to]) &&
		s[to].Type != lex.TypeScene && s[to].Type != lex.TypeSpeaker {
		sp = append(sp, asSpeech(s[to]))
		to++
	}
	return append(lex.Screenplay{cue}, sp...), to
}

// joinLines joins the lines of the paragraph from row to into the last
// of after; it is the first row after them.
func (a applier) joinLines(after lex.Screenplay, to int) int {
	s := a.s
	last := &after[len(after)-1]
	for to < len(s) && s[to].Type == last.Type && !blankRow(s[to]) {
		last.Contents = strings.TrimRight(last.Contents, " \t") + " " + strings.TrimSpace(s[to].Contents)
		to++
	}
	return to
}

// joinBlank joins to the last of after the next paragraph of its element
// across the blank lines from row to, where it goes on in small letters,
// again while it still matches; it is the first row after what it took.
func (a applier) joinBlank(after lex.Screenplay, to int) int {
	s := a.s
	last := &after[len(after)-1]
	for {
		k := to
		for k < len(s) && blankRow(s[k]) {
			k++
		}
		if k == to || k >= len(s) || s[k].Type != last.Type || !bodyType(s[k].Type) || !startsLower(s[k].Contents) {
			return to
		}
		last.Contents = strings.TrimRight(last.Contents, " \t") + " " + strings.TrimSpace(s[k].Contents)
		to = k + 1
		// again while it still matches, and only from a paragraph's last line
		if _, ok := a.m.match(*last); !ok || to < len(s) && !blankRow(s[to]) {
			return to
		}
	}
}

// joinHyphens joins to the last of after the lines from row to while it
// ends in a word broken by a hyphen, the broken words joined; it is the
// first row after them.
func (a applier) joinHyphens(after lex.Screenplay, to int) int {
	s := a.s
	last := &after[len(after)-1]
	t := last.Contents
	for to < len(s) && s[to].Type == last.Type && hyphenEnd.MatchString(t) && startsLower(s[to].Contents) {
		t = strings.TrimRight(t, " \t") + "\x00" + strings.TrimSpace(s[to].Contents)
		to++
	}
	last.Contents = dehyphenate(strings.ReplaceAll(t, "\x00", " "), a.words)
	return to
}

// paragraphs are the rows after that take the place of rows [i, to),
// with the blank lines they need: a heading, a transition, a section a
// paragraph of its own; a cue after a blank line.
func (a applier) paragraphs(after lex.Screenplay, i, to int) lex.Screenplay {
	s := a.s
	first := after[0].Type
	if (first == lex.TypeScene || first == lex.TypeTrans || first == lex.TypeSpeaker || first == lex.TypeSection) &&
		i > 0 && !blankRow(s[i-1]) && s[i-1].Type != lex.TypeNewPage && bodyType(s[i-1].Type) {
		after = append(lex.Screenplay{emptyRow}, after...)
	}
	if last := after[len(after)-1].Type; (last == lex.TypeScene || last == lex.TypeTrans || last == lex.TypeSection) &&
		to < len(s) && !blankRow(s[to]) && bodyType(s[to].Type) {
		after = append(after, emptyRow)
	}
	return after
}

// speechUnder is the speech under a cue whose next row is at: the rows
// of its paragraph as dialogue (a parenthetical as one); when there are
// none (or only parentheticals, and pullUp) and the paragraph after a
// blank line can be a speech, that one, the blank lines dropped. It is
// the rows and the first row after them.
func (a applier) speechUnder(at int, pullUp bool) (lex.Screenplay, int) {
	s := a.s
	var out lex.Screenplay
	j := at
	take := func() {
		for j < len(s) && canSpeak(s[j]) {
			out = append(out, asSpeech(s[j]))
			j++
		}
	}
	take()
	if pullUp && allParens(out) {
		k := j
		for k < len(s) && blankRow(s[k]) {
			k++
		}
		if k > j && k < len(s) && (s[k].Type == lex.TypeAction || s[k].Type == lex.TypeCenter) &&
			!allParens(lex.Screenplay{s[k]}) {
			j = k
			take()
		}
	}
	return out, j
}

// canSpeak: a row that can be part of a cue's speech.
func canSpeak(r lex.Line) bool {
	switch r.Type {
	case lex.TypeAction, lex.TypeDialog, lex.TypeParen, lex.TypeCenter:
		return strings.TrimSpace(r.Contents) != ""
	}
	return false
}

// asSpeech is a row as part of a speech: a parenthetical if it is in
// parentheses, else dialogue.
func asSpeech(r lex.Line) lex.Line {
	t := strings.TrimSpace(Text(r))
	r.Element = ""
	if strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")") {
		r.Type = lex.TypeParen
	} else {
		r.Type = lex.TypeDialog
	}
	return r
}

// allParens: the rows are all parentheticals (or none).
func allParens(rs lex.Screenplay) bool {
	for _, r := range rs {
		t := Text(r)
		if !strings.HasPrefix(t, "(") || !strings.HasSuffix(t, ")") {
			return false
		}
	}
	return true
}

// Fill is a template (a Result, a Cue) with a match's parts put in, the
// dashes, colons and commas around each part taken off (a heading's
// "Scene 6 - int. day -"); <line> is the whole text, as it is. The
// longer names first: <text 2> before <text>.
func Fill(template string, g map[string]string) string {
	if template == "" {
		template = "<line>"
	}
	names := make([]string, 0, len(g))
	for n := range g {
		names = append(names, n)
	}
	slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) })
	out := template
	for _, n := range names {
		v := g[n]
		if n != wholeLine {
			v = strings.Trim(v, " -–—:,;")
		}
		out = strings.ReplaceAll(out, "<"+n+">", v)
	}
	return strings.Join(strings.Fields(out), " ")
}

// WithCase is s written upper, lower or title (each word's first letter a
// capital, the rest small); "" as it is. Notes ([[…]]) keep theirs.
func WithCase(s, c string) string {
	if c == "" {
		return s
	}
	return outsideNotes(s, func(t string) string {
		switch c {
		case rules.CaseUpper:
			return strings.ToUpper(t)
		case rules.CaseLower:
			return strings.ToLower(t)
		case rules.CaseTitle:
			rs := []rune(strings.ToLower(t))
			start := true
			for k, r := range rs {
				if start && unicode.IsLetter(r) {
					rs[k] = unicode.ToUpper(r)
				}
				start = unicode.IsSpace(r) || r == '-' || r == '(' || r == '"' || r == '“'
			}
			return string(rs)
		}
		return t
	})
}

// noteRe is a Fountain note.
var noteRe = regexp.MustCompile(`\[\[.*?\]\]`)

// anyNote is a note with the spaces before it.
var anyNote = regexp.MustCompile(`\s*\[\[.*?\]\]`)

// withoutNotes is text without its notes (and the spaces before them).
func withoutNotes(text string) string {
	if !strings.Contains(text, "[[") {
		return text
	}
	return strings.TrimSpace(anyNote.ReplaceAllString(text, ""))
}

// exactText is a row's text (of type typ) as Text matches it: without
// its notes; a cue's, its name, without its extensions ("(V.O.)") and
// the mark of dual dialogue's second speaker.
func exactText(typ, text string) string {
	t := withoutNotes(text)
	if typ == lex.TypeSpeaker {
		if i := strings.Index(t, "("); i > 0 {
			t = t[:i]
		}
		t = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(t), "^"))
	}
	return t
}

// rewriteWord is s with word written as to, in that case, each place s
// has it as a word (lex.WordAt: not inside a note).
func rewriteWord(s, word, to, cs string) string {
	to = WithCase(to, cs)
	var b strings.Builder
	at := 0
	for i := lex.WordAt(s, word, 0); i >= 0; i = lex.WordAt(s, word, at) {
		b.WriteString(s[at:i])
		b.WriteString(to)
		at = i + len(word)
	}
	b.WriteString(s[at:])
	return b.String()
}

// rewritten is a row's text s with an exact correction's rewrite (word
// as to, in that case) made, and its import notes (lex.Doubt) brought
// along: a note's reading and alternatives rewritten as the text is
// (rows: corrected as the script's rows are), so that it still says
// what its text reads; one this settles (its reading now one of its
// alternatives) taken out, as taking that alternative takes it out.
func (a applier) rewritten(s, word, to, cs string) string {
	rw := func(t string) string { return rewriteWord(t, word, to, cs) }
	out := rw(s)
	if !strings.Contains(out, "[[") {
		return out
	}
	const gone = "\x00"
	out = noteRe.ReplaceAllStringFunc(out, func(n string) string {
		d, err := lex.ParseDoubt(n[2 : len(n)-2])
		if err != nil {
			return n
		}
		re := rw
		if d.Rows {
			re = a.correctedRows
		}
		nd := d
		nd.Reading, nd.Alternatives = re(d.Reading), make([]string, len(d.Alternatives))
		for k, alt := range d.Alternatives {
			nd.Alternatives[k] = re(alt)
		}
		switch {
		case slices.Contains(nd.Alternatives, nd.Reading):
			return gone
		case nd.Reading == d.Reading && slices.Equal(nd.Alternatives, d.Alternatives):
			return n
		}
		return "[[" + nd.Note() + "]]"
	})
	if !strings.Contains(out, gone) {
		return out
	}
	trimmed := goneNote.ReplaceAllString(out, "")
	if strings.HasPrefix(trimmed, " ") && !strings.HasPrefix(s, " ") {
		trimmed = strings.TrimLeft(trimmed, " ")
	}
	return trimmed
}

// goneNote is a note taken out (rewritten's mark), with the spaces
// before it.
var goneNote = regexp.MustCompile("[ \t]*\x00")

// correctedRows is a rows doubt's reading or alternative (.lex form)
// with the correction applied to its rows as to the script's; as it is
// if it changes none.
func (a applier) correctedRows(t string) string {
	_, chs, err := Changes(lex.DoubtRows(t), a.m.c, a.env)
	if err != nil || len(chs) == 0 {
		return t
	}
	return lex.RowsText(ApplyChanges(lex.DoubtRows(t), chs))
}

// outsideNotes is s with f applied to its text between notes.
func outsideNotes(s string, f func(string) string) string {
	locs := noteRe.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		return f(s)
	}
	var b strings.Builder
	at := 0
	for _, l := range locs {
		b.WriteString(f(s[at:l[0]]))
		b.WriteString(s[l[0]:l[1]])
		at = l[1]
	}
	b.WriteString(f(s[at:]))
	return b.String()
}

// hasEmphasis: s has that emphasis (underline, bold, italic, any)
// somewhere.
func hasEmphasis(s, kind string) bool {
	if !strings.ContainsAny(s, "*_") {
		return false
	}
	for _, sp := range lex.Emphasis(noteRe.ReplaceAllString(s, "")) {
		if strings.TrimSpace(sp.Text) == "" {
			continue
		}
		switch kind {
		case rules.EmphasisUnderline:
			if sp.Underline {
				return true
			}
		case rules.EmphasisBold:
			if sp.Bold {
				return true
			}
		case rules.EmphasisItalic:
			if sp.Italic {
				return true
			}
		default:
			if sp.Underline || sp.Bold || sp.Italic {
				return true
			}
		}
	}
	return false
}

// RemoveEmphasis is s without that emphasis (underline, bold, italic,
// all), the rest of it kept, written back as Fountain reads it.
func RemoveEmphasis(s, kind string) string {
	if !strings.ContainsAny(s, "*_") {
		return s
	}
	return outsideNotes(s, func(t string) string {
		if !strings.ContainsAny(t, "*_") {
			return t
		}
		spans := lex.Emphasis(t)
		runs := make([]lex.Run, 0, len(spans))
		changed := false
		for _, sp := range spans {
			was := sp
			switch kind {
			case rules.EmphasisUnderline:
				sp.Underline = false
			case rules.EmphasisBold:
				sp.Bold = false
			case rules.EmphasisItalic:
				sp.Italic = false
			default:
				sp.Underline, sp.Bold, sp.Italic = false, false, false
			}
			changed = changed || sp != was
			runs = append(runs, lex.Run{Span: sp})
		}
		if !changed {
			return t
		}
		// the spaces at the ends are the text's, which runs keep
		return lex.FountainRuns(runs)
	})
}

// spaceRun is two spaces or more after a word.
var spaceRun = regexp.MustCompile(`(\S)[ \t]{2,}`)

// collapseSpaces makes the runs of spaces inside s one space.
func collapseSpaces(s string) string {
	return strings.TrimRight(spaceRun.ReplaceAllString(strings.TrimLeft(s, " \t"), "$1 "), " \t")
}

// cueExtension: a parenthetical that belongs with the name (V.O.).
var cueExtension = regexp.MustCompile(`^(?i)(v\.?\s?o\.?|o\.?\s?s\.?|o\.?\s?c\.?|cont['’]?d\.?|cont\.?|` +
	`off|on phone|filtered|pre-?lap)$`)

// gluedParen is text with a parenthetical at its end: "THE WOMAN(very calmly)".
var gluedParen = regexp.MustCompile(`^(.*?\S)\s*\(([^()]*)\)\s*$`)

// sceneStart is a heading's scene word at its start.
var sceneStart = regexp.MustCompile(`^(?i)(INT\.?\s*/\s*EXT|EXT\.?\s*/\s*INT|I/E|INT|EXT|EST)(?:\.|\b)\s*[-–—:]?\s*`)

// headingWord is a heading with its scene word written as Fountain reads
// it: "EXT – STREET" is "EXT. STREET", "int/ext house" "INT./EXT. house".
func headingWord(s string) string {
	s = strings.TrimSpace(s)
	m := sceneStart.FindStringSubmatch(s)
	if m == nil {
		return s
	}
	rest := strings.TrimSpace(s[len(m[0]):])
	if rest == "" || strings.HasPrefix(rest, "#") {
		return s
	}
	w := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(m[1], " ", ""), ".", ""))
	switch a, b, two := strings.Cut(w, "/"); {
	case w == "I/E":
		w = "I/E."
	case two:
		w = a + "./" + b + "."
	default:
		w += "."
	}
	return w + " " + rest
}

// hyphenEnd is a line ending in a word broken with a hyphen.
var hyphenEnd = regexp.MustCompile(`\p{L}-\s*$`)

// startsLower: the text starts with a small letter.
func startsLower(s string) bool {
	r, _ := utf8.DecodeRuneInString(strings.TrimSpace(lex.Unstyled(s)))
	return unicode.IsLower(r)
}

// brokenWord is a word broken at a line's end and joined with a space:
// "sol- diers".
var brokenWord = regexp.MustCompile(`(\p{L}+)- (\p{L}+)`)

// dehyphenate joins the words broken at line ends in s, the script's own
// words saying how: one it has whole elsewhere is joined ("soldiers"),
// one whose second part it has as a word of its own keeps its hyphen
// ("self-control"), the rest are joined. Only where the second part goes
// on in the same case (a small letter after letters, or both in
// capitals): "Anna- Maria" stays.
func dehyphenate(s string, words map[string]int) string {
	return brokenWord.ReplaceAllStringFunc(s, func(w string) string {
		m := brokenWord.FindStringSubmatch(w)
		a, b := m[1], m[2]
		br, _ := utf8.DecodeRuneInString(b)
		upper := a == strings.ToUpper(a) && b == strings.ToUpper(b)
		if !unicode.IsLower(br) && !upper {
			return w
		}
		switch {
		case words[strings.ToLower(a+b)] > 0:
			return a + b
		case words[strings.ToLower(a)+"-"+strings.ToLower(b)] > 0, words[strings.ToLower(b)] > 0 && len([]rune(b)) >= 3:
			return a + "-" + b
		}
		return a + b
	})
}

// wordRe is a word, with the hyphens inside it.
var wordRe = regexp.MustCompile(`\p{L}+(?:-\p{L}+)*`)

// wordCounts are the script's words (small letters), and the parts of
// its hyphenated ones too, as dehyphenate asks.
func wordCounts(s lex.Screenplay) map[string]int {
	out := map[string]int{}
	for _, r := range s {
		if !bodyType(r.Type) {
			continue
		}
		l := lex.Unstyled(r.Contents)
		l = brokenWord.ReplaceAllString(l, " ")
		for _, w := range wordRe.FindAllString(l, -1) {
			w = strings.ToLower(w)
			out[w]++
			if strings.Contains(w, "-") {
				for _, p := range strings.Split(w, "-") {
					out[p]++
				}
			}
		}
	}
	return out
}

// FormatEmphasis are the elements (among those c looks at) that the
// format set prints with the emphasis c takes off, by its own Style, not
// the text's: what c cannot change, as it is no part of the text. A
// script read from Final Draft keeps its template's underlined headings
// and transitions so (fdx.FormatOf), and a writer who wants them gone
// changes the format (or takes the standard one) instead. Sorted.
func FormatEmphasis(set rules.Set, c rules.Correction) []string {
	letters := map[string]string{rules.EmphasisUnderline: "u", rules.EmphasisBold: "b", rules.EmphasisItalic: "i",
		rules.RemoveAll: "ubi"}[c.RemoveEmphasis]
	if letters == "" {
		return nil
	}
	var out []string
	for _, e := range rules.CorrectionElements {
		if es := c.Elements(); len(es) > 0 && !slices.Contains(es, e) {
			continue
		}
		f, ok := set[e]
		if ok && !f.Hide && strings.ContainsAny(strings.ToLower(f.Style), letters) {
			out = append(out, e)
		}
	}
	slices.Sort(out)
	return out
}
