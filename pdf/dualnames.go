package pdf

import (
	"strings"

	"github.com/LaPingvino/lexington/lex"
)

// Dual dialogue whose two sides have the same name (a speech and its
// translation: NAME and NAME ^), with PDFWriter.DualNames: the name
// printed once, centred over both columns, with what the two sides'
// cues share ("NAME (V.O.)"); what differs goes above each column as
// its label (an extension "(English)", or an opening parenthetical the
// other side does not have); an opening parenthetical both sides have is
// printed once, centred under the name. A side whose cue is marked as a
// translation (lex.IsTranslationCue: SUBTITLE, TRANSLATION) prints
// without its name, whatever name the other side has. With a
// parenthetical merge (PDFWriter.ParenMerge), a parenthetical both sides
// have at the same place in the middle prints once, centred across both
// columns, which go on level after it.

// dualPlan is how a dual dialogue's two columns print.
type dualPlan struct {
	shared bool     // printed with the name once (else as dual dialogue always is)
	name   string   // the name, centred over both columns ("" none)
	common []string // the opening parentheticals both sides have, centred under it
	labels [2][]lex.Line
	// segs are the columns' rows in parts, level with each other; merged
	// the parentheticals between them, centred across both
	segs   [][2][]lex.Line
	merged []string
}

// planDual is how the columns print (each column's rows, its speaker
// first): with the name once where the writer's option and the sides'
// names say so.
func (t *Tree) planDual(cols [2][]lex.Line) dualPlan {
	plain := dualPlan{segs: [][2][]lex.Line{cols}}
	if len(cols[0]) == 0 || len(cols[1]) == 0 || cols[0][0].Type != lex.TypeSpeaker || cols[1][0].Type != lex.TypeSpeaker {
		return plain
	}
	cue := [2]string{cols[0][0].Contents, cols[1][0].Contents}
	trans := [2]bool{lex.IsTranslationCue(cue[0]), lex.IsTranslationCue(cue[1])}
	same := lex.CueBase(cue[0]) == lex.CueBase(cue[1])
	if !t.dualNames || !same && !trans[0] && !trans[1] {
		// each side's name and opening parentheticals as they are, the
		// middle merged where the setting says so
		if !t.parenMerge.Merges(same) {
			return plain
		}
		var p dualPlan
		var body [2][]lex.Line
		for c := range 2 {
			k := 1
			for k < len(cols[c]) && cols[c][k].Type == lex.TypeParen {
				k++
			}
			p.labels[c], body[c] = cols[c][:k], cols[c][k:]
		}
		if p.merge(body); len(p.merged) == 0 {
			return plain
		}
		return p
	}
	p := dualPlan{shared: true}
	// the name: the side's that is no translation, with the extensions
	// both sides have; the rest are the columns' labels
	named := 0
	if trans[0] && !trans[1] {
		named = 1
	}
	exts := [2][]string{nonTranslation(lex.CueExtensions(cue[0])), nonTranslation(lex.CueExtensions(cue[1]))}
	if trans[0] || trans[1] { // a translation's side has no label of its own
		exts[1-named] = nil
	}
	name := lex.CueBase(cue[named])
	for _, e := range exts[named] {
		if same && !trans[0] && !trans[1] && !containsFold(exts[1-named], e) {
			continue
		}
		name += " (" + e + ")"
	}
	p.name = name
	for c := range 2 {
		for _, e := range exts[c] {
			if !strings.Contains(name, "("+e+")") {
				p.labels[c] = append(p.labels[c], lex.Line{Type: lex.TypeParen, Contents: "(" + e + ")"})
			}
		}
	}
	// the opening parentheticals: those both sides have once, the others
	// as their column's labels
	body := [2][]lex.Line{cols[0][1:], cols[1][1:]}
	var open [2][]lex.Line
	for c := range 2 {
		k := 0
		for k < len(body[c]) && body[c][k].Type == lex.TypeParen {
			k++
		}
		open[c], body[c] = body[c][:k], body[c][k:]
	}
	for len(open[0]) > 0 && len(open[1]) > 0 && sameParen(open[0][0], open[1][0]) {
		p.common = append(p.common, open[0][0].Contents)
		open[0], open[1] = open[0][1:], open[1][1:]
	}
	for c := range 2 {
		p.labels[c] = append(p.labels[c], open[c]...)
	}
	// the parentheticals in the middle, merged where the setting says so
	if t.parenMerge.Merges(same) {
		p.merge(body)
	} else {
		p.segs = [][2][]lex.Line{body}
	}
	return p
}

// merge parts the columns' rows (after their names and opening
// parentheticals) at the parentheticals both have at the same places,
// when they have the same number of rows: each such parenthetical
// merged, the parts between them level.
func (p *dualPlan) merge(body [2][]lex.Line) {
	p.segs, p.merged = [][2][]lex.Line{body}, nil
	if len(body[0]) != len(body[1]) {
		return
	}
	for k := range body[0] {
		if (body[0][k].Type == lex.TypeParen) != (body[1][k].Type == lex.TypeParen) ||
			body[0][k].Type == lex.TypeParen && !sameParen(body[0][k], body[1][k]) {
			return
		}
	}
	p.segs = nil
	from := 0
	for k := range body[0] {
		if body[0][k].Type != lex.TypeParen || k == 0 {
			continue
		}
		p.segs = append(p.segs, [2][]lex.Line{body[0][from:k], body[1][from:k]})
		p.merged = append(p.merged, body[0][k].Contents)
		from = k + 1
	}
	p.segs = append(p.segs, [2][]lex.Line{body[0][from:], body[1][from:]})
}

// nonTranslation are a cue's extensions but those that mark a
// translation.
func nonTranslation(exts []string) []string {
	var out []string
	for _, e := range exts {
		if !lex.IsTranslationCue("(" + e + ")") {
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

// sameParen: two parentheticals with the same words (case and spaces
// aside).
func sameParen(a, b lex.Line) bool {
	norm := func(s string) string { return strings.ToUpper(strings.Join(strings.Fields(s), " ")) }
	return a.Type == lex.TypeParen && b.Type == lex.TypeParen && norm(a.Contents) == norm(b.Contents)
}

// dualSpan is where the centred lines over both columns print: from the
// left column's start to the right one's end, and its width.
func (t *Tree) dualSpan() (float64, float64) {
	sc := t.sc()
	return 2.0 * sc, 5.5 * sc
}

// dualKey is the element whose format a row of dual dialogue prints in.
func dualKey(typ lex.ElementType) string {
	switch typ {
	case lex.TypeSpeaker, lex.TypeDialog, lex.TypeParen:
		return "dual" + typ
	}
	return typ
}

// centredLines is how many lines a row centred over both columns takes.
func (t *Tree) centredLines(typ lex.ElementType, text string) int {
	_, w := t.dualSpan()
	return t.lines(t.Rules.Get(dualKey(typ)), text, w)
}

// plain: the plan prints as dual dialogue always does.
func (p dualPlan) plain() bool { return !p.shared && len(p.merged) == 0 }

// planHeight is how many lines a plan prints, its columns' heights given
// by height.
func (t *Tree) planHeight(p dualPlan, height func(c int, rows []lex.Line) int) int {
	n := 0
	if p.name != "" {
		n += t.centredLines(lex.TypeSpeaker, p.name)
	}
	for _, c := range p.common {
		n += t.centredLines(lex.TypeParen, c)
	}
	n += max(height(0, p.labels[0]), height(1, p.labels[1]))
	for k, seg := range p.segs {
		n += max(height(0, seg[0]), height(1, seg[1]))
		if k < len(p.merged) {
			n += t.centredLines(lex.TypeParen, p.merged[k])
		}
	}
	return n
}

// printCentred prints a row centred over both columns at y and returns
// the height it took.
func (t *Tree) printCentred(typ lex.ElementType, text string, y float64) float64 {
	x, w := t.dualSpan()
	f := t.Rules.Get(dualKey(typ))
	f.Align = "C"
	t.PDF.SetXY(x, y)
	return t.renderDualDialogueLine(f, text, w)
}
