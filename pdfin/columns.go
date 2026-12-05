package pdfin

import (
	"math"
	"regexp"
	"sort"
	"strings"
)

// Where the usual windows (dialogueFrom, parenFrom, nameFrom) expect a
// script's speech, parentheticals and names, in inches from the margin:
// a script whose own columns stand elsewhere has them moved here.
const (
	speechAt = 1.0
	parenAt  = 1.5
	nameAt   = 2.2
)

// columns is a script's own indent model, learnt from the script where
// the usual windows fit it badly: the speech 0.5" in (jurassic-park),
// the names 1.3" in (a sitcom's), the parentheticals deeper than the
// names, the names in the speech's own column. Its moves put each
// column's lines where the usual windows expect them; the zero value
// moves nothing.
type columns struct {
	moves []columnMove
}

// columnMove moves the lines that start between from and to (inches
// from the margin) by by.
type columnMove struct {
	from, to, by float64
}

// cuePair is a name that says what it is (a short line in capitals, the
// same name more than once in the script) with its speech under it:
// where the name, the speech and its parenthetical (-1 for none) stand,
// and the name's page.
type cuePair struct {
	name, speech, paren float64
	page                int
}

// cuePairs are the script's names over their speeches, wherever they
// stand: names in capitals over a line of speech, not in capitals (or
// in parentheses, with the speech under it), a little in from the
// margin and not left of the speech.
func cuePairs(ls []line, margin, step float64, scene *regexp.Regexp) []cuePair {
	type cand struct {
		key string
		p   cuePair
	}
	var cands []cand
	seen := map[string]int{}
	near := func(i, j int) bool {
		return j < len(ls) && ls[j].Page == ls[i].Page && ls[j].Y-ls[i].Y > 0 && ls[j].Y-ls[i].Y <= 2.6*step
	}
	for i, l := range ls {
		t := l.text()
		if !near(i, i+1) || !l.upper() || parenLine(t) || scene.MatchString(t) || transition.MatchString(t) ||
			!nameLike(cueName(t)) {
			continue
		}
		p := cuePair{name: l.x() - margin, paren: -1, page: l.Page}
		j := i + 1
		if parenLine(ls[j].text()) {
			p.paren = ls[j].x() - margin
			if !near(j, j+1) {
				continue
			}
			j++
		}
		n := ls[j]
		if n.upper() || strings.HasPrefix(n.text(), "(") {
			continue
		}
		p.speech = n.x() - margin
		if p.speech < 0.25 || p.name < p.speech-0.05 {
			continue
		}
		key := baseName(contd.ReplaceAllString(cueName(t), ""))
		seen[key]++
		cands = append(cands, cand{key, p})
	}
	var out []cuePair
	for _, c := range cands {
		if seen[c.key] >= 2 { // a name the script uses again, not a shot or a sound
			out = append(out, c.p)
		}
	}
	return out
}

// usualFit is the share of the pairs that the usual windows read as a
// name over its speech.
func usualFit(ps []cuePair) float64 {
	if len(ps) == 0 {
		return 1
	}
	n := 0
	for _, p := range ps {
		if cueAt(p.name, "") && p.speech >= dialogueFrom && p.speech < nameFrom {
			n++
		}
	}
	return float64(n) / float64(len(ps))
}

// modeOf is the most common of xs, to a twentieth of an inch (with the
// twentieths beside it), and the share of xs within a tenth of it.
func modeOf(xs []float64) (float64, float64) {
	if len(xs) == 0 {
		return 0, 0
	}
	bins := map[int]int{}
	for _, x := range xs {
		bins[int(math.Round(x*20))]++
	}
	best, n := 0, -1
	for b := range bins {
		if c := bins[b-1] + bins[b] + bins[b+1]; c > n || c == n && b < best {
			best, n = b, c
		}
	}
	// the column's own position: the middle of its lines near the mode
	var at []float64
	for _, x := range xs {
		if math.Abs(x-float64(best)/20) <= 0.1 {
			at = append(at, x)
		}
	}
	sort.Float64s(at)
	return at[len(at)/2], float64(len(at)) / float64(len(xs))
}

// learnColumns is the script's own indent model, where the usual windows
// read few of its names over their speeches (less than three in ten, or
// most but not all of a column of names on the window's edge; of
// 562 scripts in a collection, none had between 0.16 and 0.43 of them
// read) and its speeches mostly
// stand in one column of their own: the speech's column from the lines
// under the names, the names' and the parentheticals' from theirs.
// Otherwise the zero model.
func learnColumns(ls []line, margin, step float64, scene *regexp.Regexp) columns {
	ps := cuePairs(ls, margin, step, scene)
	if len(ps) < 10 {
		return columns{}
	}
	var speech, names, parens []float64
	for _, p := range ps {
		speech = append(speech, p.speech)
		names = append(names, p.name)
		if p.paren >= 0 {
			parens = append(parens, p.paren)
		}
	}
	// (or where nearly all its names stand in one column on the edge of
	// the names' window, a scan's jitter taking some of them out of it: a
	// typescript's names 1.8" in, a scan's pages put level)
	if fit := usualFit(ps); fit >= 0.3 {
		n, share := modeOf(names)
		if fit >= 0.95 || share < 0.9 || math.Abs(n-nameFrom) > 0.1 {
			return columns{}
		}
	}
	d, share := modeOf(speech)
	if share < 0.6 {
		return columns{}
	}
	var c columns
	// the speech's column (and the names', where they stand in it)
	c.moves = append(c.moves, columnMove{d - 0.12, d + 0.12, speechAt - d})
	n, _ := modeOf(names)
	nameEnd := d + 0.12
	if n-d > 0.25 {
		// the names: all where most of them stand, centred ones too
		sort.Float64s(names)
		lo := math.Max(d+0.12, math.Min(n, names[len(names)/10])-0.1)
		hi := math.Max(n, names[len(names)*9/10]) + 0.1
		c.moves = append(c.moves, columnMove{lo, hi, nameAt - n})
		nameEnd = hi
	}
	// parentheticals in a column of their own, between the speech and the
	// names or deeper than the names (their wrapped lines a little deeper
	// still)
	if p, share := modeOf(parens); len(parens) >= 3 && share >= 0.6 {
		switch {
		case p >= nameEnd:
			c.moves = append(c.moves, columnMove{p - 0.12, p + 0.3, parenAt - p})
		case p > d+0.2 && n-d > 0.25:
			k := len(c.moves) - 1 // the names' move: the parentheticals' goes before it
			m := columnMove{math.Max(p-0.12, d+0.12), math.Min(p+0.3, c.moves[k].from), parenAt - p}
			c.moves = append(c.moves[:k], m, c.moves[k])
		}
	}
	return c
}

// learnStretches applies the script's own indent model (learnColumns)
// to each stretch of its pages set out alike: a script typed in two
// layouts, one part's speech 1.5" in and its names 3.3" (past the
// names' window), the rest at the usual indents
// (born-on-the-fourth-of-july), is read with a model of each part's
// own, where one for the whole script fits neither. Most scripts are
// one stretch, read as a whole.
func learnStretches(ls []line, margin, step float64, scene *regexp.Regexp) []line {
	pages := layoutCuts(cuePairs(ls, margin, step, scene))
	if len(pages) == 0 {
		return learnColumns(ls, margin, step, scene).apply(ls, margin)
	}
	out := make([]line, 0, len(ls))
	from := 0
	for k := 0; k <= len(pages); k++ {
		to := len(ls)
		if k < len(pages) {
			to = from
			for to < len(ls) && ls[to].Page < pages[k] {
				to++
			}
		}
		part := ls[from:to]
		out = append(out, learnColumns(part, margin, step, scene).apply(part, margin)...)
		from = to
	}
	return out
}

// minStretch is how many name-and-speech pairs a stretch of a script's
// pages needs to have a layout of its own.
const minStretch = 10

// layoutCuts are the pages at which a script's layout changes: where
// its pairs (in order) fall in two runs,
// each set out alike (most of a run's names in one column and its
// speeches in another) and apart (a column a fifth of an inch or more
// off the other run's), where far more of them agree with their own
// run's than with the script's as a whole; each run cut again the same
// way. None for a script set out alike throughout.
func layoutCuts(ps []cuePair) []int {
	if len(ps) < 2*minStretch {
		return nil
	}
	whole := agreeing(ps)
	best, cut := whole, -1
	for k := minStretch; k <= len(ps)-minStretch; k++ {
		if ps[k].page == ps[k-1].page {
			continue
		}
		if n := agreeing(ps[:k]) + agreeing(ps[k:]); n > best {
			best, cut = n, k
		}
	}
	if cut < 0 || best-whole < max(minStretch, len(ps)/4) {
		return nil
	}
	a, b := ps[:cut], ps[cut:]
	if agreeing(a)*10 < len(a)*6 || agreeing(b)*10 < len(b)*6 || !apartLayouts(a, b) {
		return nil
	}
	return append(append(layoutCuts(a), b[0].page), layoutCuts(b)...)
}

// agreeing is how many of the pairs have their name and their speech
// where most of the pairs' stand (within a tenth of an inch).
func agreeing(ps []cuePair) int {
	var names, speech []float64
	for _, p := range ps {
		names = append(names, p.name)
		speech = append(speech, p.speech)
	}
	n, _ := modeOf(names)
	d, _ := modeOf(speech)
	k := 0
	for _, p := range ps {
		if math.Abs(p.name-n) <= 0.1 && math.Abs(p.speech-d) <= 0.1 {
			k++
		}
	}
	return k
}

// apartLayouts: two runs of pairs whose names or speeches stand a fifth
// of an inch apart or more.
func apartLayouts(a, b []cuePair) bool {
	col := func(ps []cuePair, f func(cuePair) float64) float64 {
		var xs []float64
		for _, p := range ps {
			xs = append(xs, f(p))
		}
		m, _ := modeOf(xs)
		return m
	}
	name := func(p cuePair) float64 { return p.name }
	speech := func(p cuePair) float64 { return p.speech }
	return math.Abs(col(a, name)-col(b, name)) >= 0.2 || math.Abs(col(a, speech)-col(b, speech)) >= 0.2
}

// apply moves the lines of the model's columns to where the usual
// windows expect them; a parenthetical anywhere between the speech's
// column and the last column (centred, as some scripts set them) goes
// where they stand. A line in two columns (dual dialogue) stays.
func (c columns) apply(ls []line, margin float64) []line {
	if len(c.moves) == 0 {
		return ls
	}
	last := 0.0
	for _, m := range c.moves {
		last = math.Max(last, m.to)
	}
	out := make([]line, len(ls))
	for i, l := range ls {
		out[i] = l
		if apart(l) {
			continue
		}
		d := l.x() - margin
		by, ok := 0.0, false
		for _, m := range c.moves {
			if d >= m.from && d < m.to {
				by, ok = m.by, true
				break
			}
		}
		if parenStart(l.text()) && d >= c.moves[0].from && d < last {
			by, ok = parenAt-d, true
		}
		if !ok {
			continue
		}
		runs := make([]run, len(l.Runs))
		for k, r := range l.Runs {
			r.X += by
			r.End += by
			runs[k] = r
		}
		out[i].Runs = runs
	}
	return out
}

// apart: a line's runs stand in two columns, more than an inch apart.
func apart(l line) bool {
	for k := 1; k < len(l.Runs); k++ {
		if l.Runs[k].X-l.Runs[k-1].End > 1.0 {
			return true
		}
	}
	return false
}

// speechStep is the distance between a speech's lines where a script
// sets them further apart than its action's (a sitcom's double-spaced
// speech, the action single-spaced): the usual gap between two lines one
// under the other at the speech's indent, when it is most of them and
// more than one and a half of the script's step; 0 otherwise.
func speechStep(ls []line, margin, step float64) float64 {
	gaps := map[int]int{} // in hundredths of an inch
	n := 0
	for i := 1; i < len(ls); i++ {
		a, b := ls[i-1], ls[i]
		d := a.x() - margin
		if a.Page != b.Page || math.Abs(a.x()-b.x()) > 0.05 || d < dialogueFrom || d >= parenFrom ||
			b.Y-a.Y <= 0 || b.Y-a.Y > 3*step {
			continue
		}
		gaps[int(math.Round((b.Y-a.Y)*100))]++
		n++
	}
	best, c := 0, 0
	for g := range gaps {
		if k := gaps[g-1] + gaps[g] + gaps[g+1]; k > c || k == c && g < best {
			best, c = g, k
		}
	}
	if n < 20 || c*10 < n*6 || float64(best)/100 < 1.5*step {
		return 0
	}
	return float64(best+1) / 100 // (a hundredth to spare: the gaps vary by that)
}

// parenStart: a line that is a parenthetical, or its first line: it
// starts with "(" and has no speech after its ")" ("(BEAT) Who is" is a
// line of speech), or after the pairs of them it has ("(To Amos)(no
// caption)").
func parenStart(t string) bool {
	if !strings.HasPrefix(t, "(") {
		return false
	}
	for strings.HasPrefix(t, "(") {
		_, after, closed := strings.Cut(t, ")")
		if !closed {
			return true
		}
		t = strings.TrimSpace(after)
	}
	return t == ""
}
