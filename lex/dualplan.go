package lex

import (
	"strings"
)

// Dual dialogue whose two sides have the same name (a speech and its
// translation: NAME and NAME ^), with DualOptions.Names: the name printed
// once, as a speech's name is (the format's Character rule, so a format
// of one's own is kept), with what the two sides' cues share ("NAME
// (V.O.)"); what differs goes above each column as its label (an
// extension "(English)", or an opening parenthetical the other side does
// not have); an opening parenthetical both sides have is printed once
// under it, at the format's Parenthetical indent. A side whose cue is
// marked as a translation (IsTranslationCue: SUBTITLE, TRANSLATION)
// prints without its name, whatever name the other side has. With a
// parenthetical merge (DualOptions.ParenMerge), a parenthetical both
// sides have at the same place in the middle prints once, at the
// Parenthetical indent, the columns going on level after it.
//
// PlanDual is that plan, for the PDF, which lays the columns out itself;
// DualPrinted is the same as rows, for the writers that print a script's
// rows one after another (HTML, DOCX, ODT). Both print the same.

// DualOptions are how the writers that lay a script out print dual
// dialogue.
type DualOptions struct {
	// Names prints the name of two sides with the same name once (the
	// writers' DualNames).
	Names bool
	// SideParen keeps an opening parenthetical only one side has over its
	// column, with Names; by default it prints once in the middle.
	SideParen bool
	// ParenMerge is when a parenthetical both sides have at the same place
	// in the middle prints once.
	ParenMerge ParenMerge
}

// DualPlan is how a dual dialogue's two columns print.
type DualPlan struct {
	Shared bool     // printed with the name once (else as dual dialogue always is)
	Name   string   // the name, printed once ("" none)
	Named  int      // the column whose cue Name is
	Common []string // the opening parentheticals both sides have, under it
	Both   int      // of Common, the first both sides had (the rest one side's)
	Labels [2][]Line
	Exts   [2]int // of each column's Labels, the first its cue's extensions
	// Segs are the columns' rows in parts, level with each other; Merged
	// the parentheticals between them, printed once
	Segs   [][2][]Line
	Merged []string
	// where the columns' own rows are among their rows as given
	// (PlanDual's cols): each seg's first row in each column (a merged
	// parenthetical is the row before the next seg's), and the first of
	// each column's Labels that is a row of its own (after its Exts)
	SegAt   [][2]int
	LabelAt [2]int
}

// PlanDual is how the columns print (each column's rows, its speaker
// first): with the name once where the options and the sides' names say
// so.
func PlanDual(cols [2][]Line, o DualOptions) DualPlan {
	plain := DualPlan{Segs: [][2][]Line{cols}, SegAt: [][2]int{{0, 0}}}
	if len(cols[0]) == 0 || len(cols[1]) == 0 || cols[0][0].Type != TypeSpeaker || cols[1][0].Type != TypeSpeaker {
		return plain
	}
	cue := [2]string{cols[0][0].Contents, cols[1][0].Contents}
	trans := [2]bool{IsTranslationCue(cue[0]), IsTranslationCue(cue[1])}
	same := CueBase(cue[0]) == CueBase(cue[1])
	if !o.Names || !same && !trans[0] && !trans[1] {
		// each side's name and opening parentheticals as they are, the
		// middle merged where the setting says so
		if !o.ParenMerge.Merges(same) {
			return plain
		}
		var p DualPlan
		var body [2][]Line
		var at [2]int
		for c := range 2 {
			k := 1 + parens(cols[c][1:])
			p.Labels[c], body[c], at[c] = cols[c][:k], cols[c][k:], k
		}
		if p.merge(body, at); len(p.Merged) == 0 {
			return plain
		}
		return p
	}
	p := DualPlan{Shared: true}
	p.name(cue, trans, same)
	body, at := p.openers(cols, o.SideParen)
	// the parentheticals in the middle, merged where the setting says so
	if o.ParenMerge.Merges(same) {
		p.merge(body, at)
	} else {
		p.Segs, p.SegAt = [][2][]Line{body}, [][2]int{at}
	}
	return p
}

// parens is how many parentheticals rows start with.
func parens(rows []Line) int {
	k := 0
	for k < len(rows) && rows[k].Type == TypeParen {
		k++
	}
	return k
}

// name sets the name printed once: the side's that is no translation,
// with the extensions both sides have; the rest are the columns' labels.
func (p *DualPlan) name(cue [2]string, trans [2]bool, same bool) {
	named := 0
	if trans[0] && !trans[1] {
		named = 1
	}
	exts := [2][]string{nonTranslation(CueExtensions(cue[0])), nonTranslation(CueExtensions(cue[1]))}
	if trans[0] || trans[1] { // a translation's side has no label of its own
		exts[1-named] = nil
	}
	name := CueBase(cue[named])
	for _, e := range exts[named] {
		if same && !trans[0] && !trans[1] && !containsFold(exts[1-named], e) {
			continue
		}
		name += " (" + e + ")"
	}
	p.Name, p.Named = name, named
	for c := range 2 {
		for _, e := range exts[c] {
			if !strings.Contains(name, "("+e+")") {
				p.Labels[c] = append(p.Labels[c], Line{Type: TypeParen, Contents: "(" + e + ")"})
			}
		}
		p.Exts[c] = len(p.Labels[c])
	}
}

// openers sets where the opening parentheticals print: those both sides
// have once, under the name, the others as their column's labels (but
// those only one side has, which go under the name too unless
// sideParen). It returns the columns' rows after them, and where those
// start among the columns' rows.
func (p *DualPlan) openers(cols [2][]Line, sideParen bool) (body [2][]Line, at [2]int) {
	var open [2][]Line
	for c := range 2 {
		k := parens(cols[c][1:])
		open[c], body[c], at[c] = cols[c][1:1+k], cols[c][1+k:], 1+k
	}
	for len(open[0]) > 0 && len(open[1]) > 0 && SameParen(open[0][0], open[1][0]) {
		p.Common = append(p.Common, open[0][0].Contents)
		open[0], open[1] = open[0][1:], open[1][1:]
	}
	p.Both = len(p.Common)
	p.LabelAt = [2]int{1 + p.Both, 1 + p.Both}
	// the parentheticals under the name on one side only, however many, go
	// in the middle too, under the name they belong with, not over one
	// column; when both sides have their own, each keeps its column
	if (len(open[0]) == 0) != (len(open[1]) == 0) && !sideParen {
		c := 0
		if len(open[1]) > 0 {
			c = 1
		}
		for _, l := range open[c] {
			p.Common = append(p.Common, l.Contents)
		}
		open[c] = nil
	}
	for c := range 2 {
		p.Labels[c] = append(p.Labels[c], open[c]...)
	}
	return body, at
}

// merge parts the columns' rows (after their names and opening
// parentheticals, from at in each column) at the parentheticals both
// have at the same places, when they have the same number of rows: each
// such parenthetical merged, the parts between them level.
func (p *DualPlan) merge(body [2][]Line, at [2]int) {
	p.Segs, p.Merged, p.SegAt = [][2][]Line{body}, nil, [][2]int{at}
	// a column's blank rows at its end don't count (the last column
	// of a script has none)
	n := untilBlankEnd(body[0])
	if n != untilBlankEnd(body[1]) {
		return
	}
	for k := range n {
		if (body[0][k].Type == TypeParen) != (body[1][k].Type == TypeParen) ||
			body[0][k].Type == TypeParen && !SameParen(body[0][k], body[1][k]) {
			return
		}
	}
	p.Segs, p.SegAt = nil, nil
	from := 0
	for k := range n {
		if body[0][k].Type != TypeParen || k == 0 {
			continue
		}
		p.Segs = append(p.Segs, [2][]Line{body[0][from:k], body[1][from:k]})
		p.SegAt = append(p.SegAt, [2]int{at[0] + from, at[1] + from})
		p.Merged = append(p.Merged, body[0][k].Contents)
		from = k + 1
	}
	p.Segs = append(p.Segs, [2][]Line{body[0][from:], body[1][from:]})
	p.SegAt = append(p.SegAt, [2]int{at[0] + from, at[1] + from})
}

// untilBlankEnd is how many rows there are before the blank rows that
// end rows.
func untilBlankEnd(rows []Line) int {
	n := len(rows)
	for n > 0 && rows[n-1].Type == TypeEmpty {
		n--
	}
	return n
}

// DualPrinted is a screenplay with its dual dialogue as PlanDual prints
// it, for the writers that print rows one after another: the name
// printed once a speaker's row before the columns, the opening
// parentheticals under it rows of their own (both where a speech's
// would stand); each column its labels and its rows; a merged
// parenthetical a row between two dual dialogues, the columns going on
// in the second. The rows made keep what their row in the script has
// (its revision, color, source), the name its cue's. Dual dialogue the
// plan leaves as it is is left so. A writer arranges the rows after
// (rules.Set.Arrange), to join the name and what is under it as a
// speech's.
func DualPrinted(s Screenplay, o DualOptions) Screenplay {
	if !o.Names && !o.ParenMerge.Merges(true) {
		return s // (nothing to plan)
	}
	var out Screenplay
	for i := 0; i < len(s); i++ {
		if s[i].Type != TypeDualOpen {
			out = append(out, s[i])
			continue
		}
		next, end := -1, -1
		for j := i + 1; j < len(s) && end < 0; j++ {
			switch s[j].Type {
			case TypeDualNext:
				if next < 0 {
					next = j
				}
			case TypeDualClose:
				end = j
			case TypeDualOpen, TypeNewPage:
				j = len(s) // (not one whole block: as it is)
			}
		}
		if next < 0 || end < 0 {
			out = append(out, s[i])
			continue
		}
		cols := [2][]Line{s[i+1 : next], s[next+1 : end]}
		out = append(out, dualRows(PlanDual(cols, o), cols, s[i], s[next], s[end])...)
		i = end
	}
	return out
}

// dualRows are a plan's rows (DualPrinted), its block opened, parted and
// closed with the rows given.
func dualRows(p DualPlan, cols [2][]Line, open, next, end Line) Screenplay {
	var out Screenplay
	if p.Shared {
		name := cols[p.Named][0]
		name.Contents = p.Name
		out = append(out, name)
		for _, c := range p.Common {
			out = append(out, parenLike(cols, c))
		}
	}
	block := func(c [2][]Line) {
		if len(c[0])+len(c[1]) == 0 {
			return
		}
		out = append(out, open)
		out = append(out, c[0]...)
		out = append(out, next)
		out = append(out, c[1]...)
		out = append(out, end)
	}
	for k, seg := range p.Segs {
		if k == 0 {
			seg = [2][]Line{append(append([]Line(nil), p.Labels[0]...), seg[0]...),
				append(append([]Line(nil), p.Labels[1]...), seg[1]...)}
		}
		block(seg)
		if k < len(p.Merged) {
			out = append(out, parenLike(cols, p.Merged[k]))
		}
	}
	return out
}

// parenLike is a parenthetical a plan prints once as a row: the first of
// the columns' with its words, for what that row has (its revision,
// color, source).
func parenLike(cols [2][]Line, text string) Line {
	made := Line{Type: TypeParen, Contents: text}
	for c := range 2 {
		for _, l := range cols[c] {
			if SameParen(l, made) {
				return l
			}
		}
	}
	return made
}

// nonTranslation are a cue's extensions but those that mark a
// translation.
func nonTranslation(exts []string) []string {
	var out []string
	for _, e := range exts {
		if !IsTranslationCue("(" + e + ")") {
			out = append(out, strings.TrimSpace(e))
		}
	}
	return out
}

func containsFold(list []string, s string) bool {
	for _, e := range list {
		if strings.EqualFold(e, s) {
			return true
		}
	}
	return false
}

// SameParen tells whether two rows are parentheticals with the same words
// (case and spaces aside).
func SameParen(a, b Line) bool {
	norm := func(s string) string { return strings.ToUpper(strings.Join(strings.Fields(s), " ")) }
	return a.Type == TypeParen && b.Type == TypeParen && norm(a.Contents) == norm(b.Contents)
}
