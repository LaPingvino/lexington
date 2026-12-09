// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package overlay

import (
	"slices"
	"strings"

	"github.com/LaPingvino/lexington/scriptdiff"
)

// The thresholds, measured on the synthetic sets (overlay_test.go) and
// Accolade's own revised pages (the main package's tests): a page with a
// few changed elements has 0.6–1.0 of its elements found; an A-page or a
// page of mostly new text 0.25–0.6, unflagged only where the base's pages
// confirm both its edges. Another script's pages chain under 0.9 (their
// shared lines are repeated cues and short words) and go nowhere. Both
// lean to flagging: a flagged page is a look, a wrong splice is text lost.
const (
	// minChain is the least a span's anchors must weigh for a page to be
	// placed by its text: a unique element of six words or more weighs 1,
	// a shorter or repeated one less (anchorWeight).
	minChain = 0.9
	// minConfidence is the share of a page's elements to be found in the
	// base (as they are or changed) for it to go in unflagged.
	minConfidence = 0.5
	// maxSkip is as many base elements as a page's text may skip between
	// two of its anchors (text cut from the page); more is two places.
	maxSkip = 40
	// maxGap is as many base elements as two neighbouring pages may leave
	// between them (cut by them) before the seam is flagged.
	maxGap = 30
	// maxChoices is as many places as a page is offered.
	maxChoices = 6
)

// elem is an element of a text, as compared.
type elem struct {
	scriptdiff.Placed
	text   string // as it is (a split joined element: its part)
	key    string
	marked []int // its marked lines, from its first
}

// itemKind is what an item of a page's alignment is.
type itemKind int

const (
	same    itemKind = iota // a base element the page has as it is
	changed                 // a base element the page has changed
	removed                 // a base element the page does not have
	added                   // a page's element not in the base
	frag                    // a page's edge element, part of a base element
)

// item is a step of a page's alignment with the base: j a base element,
// i a page element (-1 none).
type item struct {
	kind itemKind
	j, i int
	// a frag's: the base element's text with the page's part in it
	// (keep: the base's as it is), and the marked lines of it
	text   string
	keep   bool
	marked []int
	sure   bool
}

// cand is a place a page could go: its anchors (page, base element) in
// order.
type cand struct {
	pairs  [][2]int
	lo, hi int // the base elements of the first and the last anchor
	score  float64
}

// pageState is a page as it is laid over.
type pageState struct {
	Page
	idx    int
	lab    label
	labOK  bool
	elems  []elem
	keyed  []int // its elements with a key
	cands  []cand
	best   int // the best-scoring candidate
	choice int // the one taken (-1 none)
	items  []item
	// the span: base elements [S, E)
	placed bool
	S, E   int
	rep    PageReport
}

type overlay struct {
	o      Options
	text   string
	body   int
	base   []elem
	occ    map[string]int
	index  map[string][]int
	lines  []int // the base's line starts
	pages  []*pageState
	breaks []brk
	byLab  map[string]int // a break's index by its label
	trust  bool
	// marking: the pages mark their changes (some line of them is marked)
	marking bool
}

// brk is a Break located: the base element the page starts in, and the
// bytes of it before the start (0: at its start).
type brk struct {
	label string
	j     int
	cut   int
}

func newOverlay(base string, pages []Page, o Options) *overlay {
	ov := &overlay{o: o, text: base, body: len(base), occ: map[string]int{}, index: map[string][]int{}}
	if o.Body != nil {
		ov.body = min(max(o.Body(base), 0), len(base))
	}
	ov.base = ov.split(base[:ov.body], nil)
	for j, e := range ov.base {
		if e.key != "" {
			ov.occ[e.key]++
			ov.index[e.key] = append(ov.index[e.key], j)
		}
	}
	ov.lines = []int{0}
	for i := 0; i < len(base); i++ {
		if base[i] == '\n' {
			ov.lines = append(ov.lines, i+1)
		}
	}
	for i, p := range pages {
		ps := &pageState{Page: p, idx: i, choice: -1}
		ps.lab, ps.labOK = parseLabel(p.Label)
		ps.elems = ov.split(p.Text, p.Marked)
		ps.rekey()
		ps.rep = PageReport{Page: i, Label: p.Label, Set: p.Set, Omitted: p.Omitted, Before: SeamNone, After: SeamNone}
		ov.marking = ov.marking || len(p.Marked) > 0
		ov.pages = append(ov.pages, ps)
	}
	return ov
}

// split cuts a text into its elements, with its marked lines.
func (ov *overlay) split(text string, marked []int) []elem {
	ps := scriptdiff.SplitAt(text, ov.o.IsHeading)
	out := make([]elem, len(ps))
	line, at := 0, 0
	for k, p := range ps {
		line += strings.Count(text[at:p.Start], "\n")
		at = p.Start
		n := strings.Count(text[p.Start:p.TextEnd], "\n") + 1
		e := elem{Placed: p, text: text[p.Start:p.TextEnd]}
		for _, m := range marked {
			if m >= line && m < line+n {
				e.marked = append(e.marked, m-line)
			}
		}
		if !pageBreak(e.text) { // (a forced page break: where the pages are, not text they carry)
			e.key = ov.o.Key(e.text)
		}
		out[k] = e
	}
	return out
}

// rekey sets the page's keyed elements.
func (ps *pageState) rekey() {
	ps.keyed = ps.keyed[:0]
	for i, e := range ps.elems {
		if e.key != "" {
			ps.keyed = append(ps.keyed, i)
		}
	}
}

// splitJoined cuts an element pdfin joined over two pages that were not
// neighbours in the script (12, then 30): the first page's part is what
// begins a base element, the second's what ends another.
func (ov *overlay) splitJoined() {
	for k := 0; k+1 < len(ov.pages); k++ {
		p, q := ov.pages[k], ov.pages[k+1]
		if len(p.keyed) > 0 && len(q.keyed) > 0 && !p.JoinedAfter && adjacent(p, q) {
			ov.joinSplit(p, q)
			continue
		}
		if !p.JoinedAfter || !q.JoinedBefore || len(p.keyed) == 0 || len(q.keyed) == 0 {
			continue
		}
		pe, qe := &p.elems[p.keyed[len(p.keyed)-1]], &q.elems[q.keyed[0]]
		if pe.key != qe.key {
			continue
		}
		if adjacent(p, q) || !p.labOK || !q.labOK {
			// neighbours (or no numbers to tell): one element, the first
			// page's, with both pages' marks
			addMarks(pe, qe.marked)
			qe.key = ""
			q.rekey()
			continue
		}
		ov.cutJoined(pe, qe)
	}
}

// addMarks adds marked lines to e's, in order, each once.
func addMarks(e *elem, marked []int) {
	for _, m := range marked {
		if !slices.Contains(e.marked, m) {
			e.marked = append(e.marked, m)
		}
	}
	slices.Sort(e.marked)
}

// joinedEnds are the base elements a joined element's words jw begin
// (x, the first) and end (y, the last other than x); -1 none.
func (ov *overlay) joinedEnds(jw []word) (x, y int) {
	x, y = -1, -1
	for j, b := range ov.base {
		bw := wordsOf(b.text)
		if x < 0 && len(bw) >= 2 && sameWords(bw[:min(4, len(bw))], jw[:min(4, len(bw))]) {
			x = j
		}
		if len(bw) >= 2 && sameWords(bw[len(bw)-min(4, len(bw)):], jw[len(jw)-min(4, len(bw)):]) && j != x {
			y = j
		}
	}
	return x, y
}

// cutJoined cuts the joined element pe (its copy on the second page qe)
// where a base element ends and another begins, when the base has both.
func (ov *overlay) cutJoined(pe, qe *elem) {
	jw := wordsOf(pe.text)
	if len(jw) < 4 {
		return
	}
	x, y := ov.joinedEnds(jw)
	if x < 0 || y < 0 || ov.base[x].key == pe.key {
		return
	}
	cut := splitPoint(jw, wordsOf(ov.base[x].text), wordsOf(ov.base[y].text))
	if cut <= 0 || cut >= len(jw) {
		return
	}
	at := jw[cut].at
	head, tail := strings.TrimRight(pe.text[:at], " \t\n"), strings.TrimLeft(pe.text[at:], " \t\n")
	headLines := strings.Count(head, "\n") + 1
	var hm, tm []int
	for _, m := range pe.marked {
		if m < headLines {
			hm = append(hm, m)
		}
		if m >= headLines-1 {
			tm = append(tm, m-(headLines-1))
		}
	}
	pe.text, pe.key, pe.marked = head, ov.o.Key(head), hm
	qe.text, qe.key, qe.marked = tail, ov.o.Key(tail), tm
}

// joinSplit joins an element over two neighbouring pages that pdfin
// read as two (another layout's page break, no CONT'D to tell): the
// first page's last element begins a base element and the second's
// first ends it (its last words), neither of them being that element.
func (ov *overlay) joinSplit(p, q *pageState) {
	pe, qe := &p.elems[p.keyed[len(p.keyed)-1]], &q.elems[q.keyed[0]]
	if len(ov.index[pe.key]) > 0 || len(ov.index[qe.key]) > 0 {
		return
	}
	pw, qw := wordsOf(pe.text), wordsOf(qe.text)
	if len(pw) < anchorLen || len(qw) < anchorLen {
		return
	}
	for _, b := range ov.base {
		bw := wordsOf(b.text)
		// (its first word: what the first page changed may follow it)
		if b.key == "" || len(bw) < 2*anchorLen || bw[0].w != pw[0].w ||
			!sameWords(bw[len(bw)-anchorLen:], qw[len(qw)-anchorLen:]) {
			continue
		}
		body, dropped := withoutCue(qe.text, pe.text)
		off := strings.Count(pe.text, "\n") - dropped
		for _, m := range qe.marked {
			if m-dropped >= 0 && !slices.Contains(pe.marked, off+m) {
				pe.marked = append(pe.marked, off+m)
			}
		}
		slices.Sort(pe.marked)
		pe.text += " " + body
		pe.key = ov.o.Key(pe.text)
		qe.key = ""
		q.rekey()
		return
	}
}

// splitPoint is where a joined element's words are best cut: its first
// part like x's start, the rest like y's end.
func splitPoint(jw, xw, yw []word) int {
	n := len(jw)
	f := prefixLCS(jw, xw)
	rj, ry := slices.Clone(jw), slices.Clone(yw)
	slices.Reverse(rj)
	slices.Reverse(ry)
	g := prefixLCS(rj, ry) // g[k]: of jw's last k words
	best, at := -1, 0
	for k := 1; k < n; k++ {
		if s := f[k] + g[n-k]; s > best {
			best, at = s, k
		}
	}
	return at
}

// prefixLCS[k] is the longest common subsequence of a's first k words
// and b.
func prefixLCS(a, b []word) []int {
	out := make([]int, len(a)+1)
	prev, cur := make([]int, len(b)+1), make([]int, len(b)+1)
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			switch {
			case a[i-1].w == b[j-1].w:
				cur[j] = prev[j-1] + 1
			case prev[j] >= cur[j-1]:
				cur[j] = prev[j]
			default:
				cur[j] = cur[j-1]
			}
		}
		out[i] = cur[len(b)]
		prev, cur = cur, prev
	}
	return out
}

// anchorWeight is what a base element found on a page says of where the
// page is: a unique one of six words or more 1, a shorter or a repeated
// one less.
func (ov *overlay) anchorWeight(key string) float64 {
	n := len(strings.Fields(key))
	w := min(1, max(0.3, float64(n)/6))
	return w / float64(max(1, ov.occ[key]))
}

// chainPair is a page element (i, of the keyed) found at base element
// j, with its weight, and the best chain ending in it: its score and the
// pair before it (-1 none).
type chainPair struct {
	i, j  int
	w     float64
	score float64
	prev  int
}

// chainUp scores the best chain of pairs, in order on both sides, that
// ends in each pair.
func chainUp(prs []chainPair) {
	for k := range prs {
		prs[k].score = prs[k].w
		for l := range k {
			a, b := prs[l], prs[k]
			if a.i >= b.i || a.j >= b.j {
				continue
			}
			skip := (b.j - a.j) - (b.i - a.i)
			if skip > maxSkip {
				continue
			}
			if s := a.score + b.w - 0.01*float64(max(skip, -skip)); s > prs[k].score {
				prs[k].score, prs[k].prev = s, l
			}
		}
	}
}

// candidates are the places a page's text could go: chains of its
// elements found in the base in order, the strongest first.
func (ov *overlay) candidates(ps *pageState) []cand {
	var prs []chainPair
	for pi, i := range ps.keyed {
		for _, j := range ov.index[ps.elems[i].key] {
			prs = append(prs, chainPair{i: pi, j: j, w: ov.anchorWeight(ps.elems[i].key), prev: -1})
		}
	}
	if len(prs) > 4000 { // a page of nothing but repeated lines: no place by its text
		return nil
	}
	chainUp(prs)
	ends := make([]int, len(prs))
	for k := range ends {
		ends[k] = k
	}
	slices.SortStableFunc(ends, func(a, b int) int {
		switch {
		case prs[a].score > prs[b].score:
			return -1
		case prs[a].score < prs[b].score:
			return 1
		}
		return 0
	})
	var out []cand
	for _, k := range ends {
		if prs[k].score < minChain || len(out) >= maxChoices {
			break
		}
		var c cand
		for l := k; l >= 0; l = prs[l].prev {
			c.pairs = append(c.pairs, [2]int{ps.keyed[prs[l].i], prs[l].j})
		}
		slices.Reverse(c.pairs)
		c.lo, c.hi, c.score = c.pairs[0][1], c.pairs[len(c.pairs)-1][1], prs[k].score
		if slices.ContainsFunc(out, func(o cand) bool { return c.lo <= o.hi && o.lo <= c.hi }) {
			continue
		}
		out = append(out, c)
	}
	return out
}

// align finds each page's places, takes one for each in the pages'
// order (the strongest together, each after the one before), and aligns
// the page with the base there.
func (ov *overlay) align() {
	ov.rankCandidates()
	ov.choosePlaces()
	ov.alignChosen()
}

// rankCandidates finds each page's places, in the base's order, and
// which of them is the strongest (best).
func (ov *overlay) rankCandidates() {
	for _, ps := range ov.pages {
		ps.cands = ov.candidates(ps)
		ps.best = 0
		// in the base's order, for Move Up and Move Down
		top := -1
		if len(ps.cands) > 0 {
			top = ps.cands[0].lo
		}
		sortedBy(ps.cands, func(c cand) int { return c.lo })
		for k, c := range ps.cands {
			if c.lo == top {
				ps.best = k
			}
		}
	}
}

// placeNode is a page's candidate on the longest path: the best score
// of a path ending in it and the candidate before it there.
type placeNode struct {
	score float64
	prev  [2]int // page, candidate (-1: none)
}

// bestEnd is the page and candidate the strongest path ends in (-1, -1
// none above 0).
func bestEnd(nodes [][]placeNode) (bp, bc int) {
	bp, bc, best := -1, -1, 0.0
	for k := range nodes {
		for c, nd := range nodes[k] {
			if nd.score > best {
				bp, bc, best = k, c, nd.score
			}
		}
	}
	return bp, bc
}

// choosePlaces takes a place for each page it can (its choice).
func (ov *overlay) choosePlaces() {
	// the strongest set of places in the pages' order (pages left out
	// allowed): a longest path over the pages' candidates
	n := len(ov.pages)
	nodes := make([][]placeNode, n)
	choiceOK := func(ps *pageState, c int) bool {
		if want, ok := ov.o.Place[ps.idx]; ok {
			return want == c
		}
		return true
	}
	for k, ps := range ov.pages {
		nodes[k] = make([]placeNode, len(ps.cands))
		for c, cd := range ps.cands {
			bonus := cd.score
			if want, ok := ov.o.Place[ps.idx]; ok && want == c {
				bonus += 1000 // chosen: taken whatever else
			}
			nd := placeNode{score: bonus, prev: [2]int{-1, -1}}
			if !choiceOK(ps, c) {
				nd.score = -1e9
			}
			for q := range k {
				for d, pd := range ov.pages[q].cands {
					if nodes[q][d].score < 0 || pd.hi > cd.lo {
						continue
					}
					if s := nodes[q][d].score + bonus; s > nd.score && choiceOK(ps, c) {
						nd.score, nd.prev = s, [2]int{q, d}
					}
				}
			}
			nodes[k][c] = nd
		}
	}
	bp, bc := bestEnd(nodes)
	for bp >= 0 {
		ov.pages[bp].choice = bc
		bp, bc = nodes[bp][bc].prev[0], nodes[bp][bc].prev[1]
	}
}

// alignChosen aligns each placed page with the base at its place,
// between its neighbours' places.
func (ov *overlay) alignChosen() {
	for k, ps := range ov.pages {
		if ps.choice < 0 {
			continue
		}
		lo, hi := 0, len(ov.base)
		for q := k - 1; q >= 0; q-- {
			if p := ov.pages[q]; p.choice >= 0 {
				lo = p.cands[p.choice].hi
				break
			}
		}
		for q := k + 1; q < len(ov.pages); q++ {
			if p := ov.pages[q]; p.choice >= 0 {
				hi = p.cands[p.choice].lo + 1
				break
			}
		}
		ov.alignPage(ps, lo, hi)
	}
}

// alignPage aligns a page with the base around its place, between the
// base elements lo and hi (its neighbours' places).
func (ov *overlay) alignPage(ps *pageState, lo, hi int) {
	c := ps.cands[ps.choice]
	first := slices.Index(ps.keyed, c.pairs[0][0])
	last := slices.Index(ps.keyed, c.pairs[len(c.pairs)-1][0])
	from := max(lo, ov.keyedBefore(c.lo, first+3))
	to := min(hi, ov.keyedAfter(c.hi, len(ps.keyed)-1-last+3))
	var bj []int
	for j := from; j < to; j++ {
		if ov.base[j].key != "" {
			bj = append(bj, j)
		}
	}
	bk := make([]string, len(bj))
	for k, j := range bj {
		bk[k] = ov.base[j].key
	}
	pk := make([]string, len(ps.keyed))
	for k, i := range ps.keyed {
		pk[k] = ps.elems[i].key
	}
	var items []item
	a, b := 0, 0
	var rem, add []int
	flush := func() {
		items = ov.pairAlike(items, ps, rem, add)
		rem, add = rem[:0], add[:0]
	}
	for _, k := range scriptdiff.Lines(bk, pk) {
		switch k {
		case scriptdiff.Same:
			flush()
			items = append(items, item{kind: same, j: bj[a], i: ps.keyed[b]})
			a, b = a+1, b+1
		case scriptdiff.Removed:
			rem = append(rem, bj[a])
			a++
		case scriptdiff.Added:
			add = append(add, ps.keyed[b])
			b++
		}
	}
	flush()
	ps.items = items
	ov.edgeFragments(ps)
}

// pairAlike adds to items the removed base elements rem and the added
// page elements add, the ones alike paired, in order: the pairing with
// the most words in common (scriptdiff.PairAlike).
func (ov *overlay) pairAlike(items []item, ps *pageState, rem, add []int) []item {
	rt, at := make([]string, len(rem)), make([]string, len(add))
	for k, j := range rem {
		rt[k] = ov.base[j].text
	}
	for k, i := range add {
		at[k] = ps.elems[i].text
	}
	used, next := 0, 0
	for _, p := range scriptdiff.PairAlike(rt, at) {
		for _, j := range rem[used:p[0]] {
			items = append(items, item{kind: removed, j: j, i: -1})
		}
		for _, i := range add[next:p[1]] {
			items = append(items, item{kind: added, j: -1, i: i})
		}
		items = append(items, item{kind: changed, j: rem[p[0]], i: add[p[1]]})
		used, next = p[0]+1, p[1]+1
	}
	for _, j := range rem[used:] {
		items = append(items, item{kind: removed, j: j, i: -1})
	}
	for _, i := range add[next:] {
		items = append(items, item{kind: added, j: -1, i: i})
	}
	return items
}

// keyedBefore is the base element n keyed elements before j (0 at the
// start).
func (ov *overlay) keyedBefore(j, n int) int {
	for j > 0 && n > 0 {
		j--
		if ov.base[j].key != "" {
			n--
		}
	}
	return j
}

// keyedAfter is the base element after j's n-th keyed one after it.
func (ov *overlay) keyedAfter(j, n int) int {
	j++
	for j < len(ov.base) && n > 0 {
		if ov.base[j].key != "" {
			n--
		}
		j++
	}
	return j
}

// edgeFragments finds a page's first and last elements that are parts
// of a base element (a speech or a paragraph over its edge), its other
// part on a page that did not change.
func (ov *overlay) edgeFragments(ps *pageState) {
	if len(ps.keyed) == 0 {
		return
	}
	at := func(i int) int { return slices.IndexFunc(ps.items, func(it item) bool { return it.i == i }) }
	// the top: the page's first element, unless the base has it as it is
	if k := at(ps.keyed[0]); k >= 0 && ps.items[k].kind != same {
		ov.topFragment(ps, k)
	}
	if k := at(ps.keyed[len(ps.keyed)-1]); k >= 0 && ps.items[k].kind != same && ps.items[k].kind != frag {
		ov.bottomFragment(ps, k)
	}
}

// topFragment makes the page's first element (item k) the end of a base
// element when it is one: the element it changed, or one removed before
// the first anchor, nearest first.
func (ov *overlay) topFragment(ps *pageState, k int) {
	var tries []int
	if ps.items[k].kind == changed {
		tries = append(tries, ps.items[k].j)
	}
	for r := firstAnchor(ps.items) - 1; r >= 0 && len(tries) < 4; r-- { // before the first anchor, nearest first
		if ps.items[r].kind == removed {
			tries = append(tries, ps.items[r].j)
		}
	}
	e := ps.elems[ps.keyed[0]]
	for _, j := range tries {
		if cut, ok, sure := tailFragment(e.text, ov.base[j].text); ok {
			ps.items = setFrag(ps.items, k, j, ov.tailMerge(e, j, cut, sure))
			break
		}
	}
}

// bottomFragment makes the page's last element (item k) the start of a
// base element when it is one: the element it changed, or one removed
// after the last anchor, nearest first.
func (ov *overlay) bottomFragment(ps *pageState, k int) {
	var tries []int
	if ps.items[k].kind == changed {
		tries = append(tries, ps.items[k].j)
	}
	la := lastAnchor(ps.items)
	for r := la + 1; r < len(ps.items) && len(tries) < 4; r++ {
		if ps.items[r].kind == removed {
			tries = append(tries, ps.items[r].j)
		}
	}
	e := ps.elems[ps.keyed[len(ps.keyed)-1]]
	for _, j := range tries {
		if cut, ok, sure := headFragment(e.text, ov.base[j].text); ok {
			ps.items = setFrag(ps.items, k, j, ov.headMerge(e, j, cut, sure))
			break
		}
	}
}

// setFrag makes items[k] a fragment of base element j, the removed item
// of j (if any) taken out.
func setFrag(items []item, k, j int, it item) []item {
	it.kind, it.j, it.i = frag, j, items[k].i
	items[k] = it
	return slices.DeleteFunc(items, func(x item) bool { return x.kind == removed && x.j == j })
}

func firstAnchor(items []item) int {
	for k, it := range items {
		if it.kind == same || it.kind == changed || it.kind == frag {
			return k
		}
	}
	return len(items)
}

func lastAnchor(items []item) int {
	for k := len(items) - 1; k >= 0; k-- {
		if it := items[k]; it.kind == same || it.kind == changed || it.kind == frag {
			return k
		}
	}
	return -1
}

// tailMerge is a page's first element that ends base element j (from
// cut): unmarked, the base's as it is; marked, the base's start with the
// page's part.
func (ov *overlay) tailMerge(e elem, j, cut int, sure bool) item {
	b := ov.raw(j)
	if len(e.marked) == 0 {
		return item{text: b, keep: true, sure: sure}
	}
	body, dropped := withoutCue(e.text, b)
	head := b[:cut]
	off := strings.Count(head, "\n")
	var marks []int
	for _, m := range e.marked {
		if m -= dropped; m >= 0 {
			marks = append(marks, off+m)
		}
	}
	return item{text: head + body, marked: marks, sure: sure}
}

// headMerge is a page's last element that begins base element j (up to
// cut): unmarked, the base's as it is; marked, the page's part with the
// base's end.
func (ov *overlay) headMerge(e elem, j, cut int, sure bool) item {
	b := ov.raw(j)
	if len(e.marked) == 0 {
		return item{text: b, keep: true, sure: sure}
	}
	return item{text: e.text + b[cut:], marked: slices.Clone(e.marked), sure: sure}
}

// raw is base element j as written.
func (ov *overlay) raw(j int) string {
	return ov.text[ov.base[j].Start:ov.base[j].TextEnd]
}

// withoutCue is a speech's part without its cue's line where the base
// element starts with the same cue (CONT'D aside); how many lines were
// taken off.
func withoutCue(part, base string) (string, int) {
	first, rest, ok := strings.Cut(part, "\n")
	bfirst, _, _ := strings.Cut(base, "\n")
	if ok && cueOf(first) != "" && cueOf(first) == cueOf(bfirst) {
		return rest, 1
	}
	return part, 0
}

// cueOf is a line as a character's cue, without its extensions; "" for
// a line that is not one.
func cueOf(l string) string {
	l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "@"))
	if i := strings.Index(l, "("); i >= 0 {
		l = strings.TrimSpace(l[:i])
	}
	if l == "" || strings.ToUpper(l) != l || strings.ContainsAny(l, ".!?") {
		return ""
	}
	return l
}

// pageBreak tells a forced page break's element (===).
func pageBreak(s string) bool {
	s = strings.TrimSpace(s)
	return len(s) >= 3 && strings.Trim(s, "=") == ""
}
