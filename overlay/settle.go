// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package overlay

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// locateBreaks finds the base's printed pages in its elements, and
// whether they agree with the pages' text (trust): pages that start or
// end with a base element as it is must start or end where the base's
// page does.
func (ov *overlay) locateBreaks() {
	ov.byLab = map[string]int{}
	for _, b := range ov.o.Breaks {
		if b.Line < 0 || b.Line >= len(ov.lines) {
			continue
		}
		off := ov.wordOffset(ov.lines[b.Line], b.Word)
		if off >= ov.body {
			continue
		}
		j, cut, ok := ov.baseBreak(off)
		if !ok {
			continue
		}
		if l, ok := parseLabel(b.Label); ok {
			ov.byLab[numKey(l.first)] = len(ov.breaks)
		}
		ov.breaks = append(ov.breaks, brk{b.Label, j, cut})
	}
	agree, disagree := ov.breaksAgree()
	ov.trust = len(ov.breaks) > 0 && (agree > 0 || ov.o.Locked) && 4*disagree <= agree
}

// wordOffset is where word w of the line at off starts (its line's end
// when it has fewer words).
func (ov *overlay) wordOffset(off, w int) int {
	for ; w > 0 && off < len(ov.text) && ov.text[off] != '\n'; w-- {
		for off < len(ov.text) && unicode.IsSpace(rune(ov.text[off])) && ov.text[off] != '\n' {
			off++
		}
		for off < len(ov.text) && !unicode.IsSpace(rune(ov.text[off])) {
			off++
		}
		for off < len(ov.text) && unicode.IsSpace(rune(ov.text[off])) && ov.text[off] != '\n' {
			off++
		}
	}
	return off
}

// baseBreak is the base element a page starting at text offset off
// starts in, and where in it (cut 0: at its start); ok false past the
// base's end.
func (ov *overlay) baseBreak(off int) (j, cut int, ok bool) {
	j, _ = slices.BinarySearchFunc(ov.base, off, func(e elem, off int) int {
		switch {
		case e.End <= off:
			return -1
		case e.Start > off:
			return 1
		}
		return 0
	})
	if j >= len(ov.base) {
		return 0, 0, false
	}
	e := ov.base[j]
	cut = max(0, off-e.Start)
	if off >= e.TextEnd {
		j, cut = j+1, 0
	} else if strings.TrimSpace(ov.text[e.Start:off]) == "" {
		cut = 0
	}
	return j, cut, true
}

// breaksAgree counts the placed pages whose first or last element, as it
// is in the base, starts or ends where the base's page does, and those
// where it does not.
func (ov *overlay) breaksAgree() (agree, disagree int) {
	for _, ps := range ov.pages {
		if ps.choice < 0 || !ps.labOK || len(ps.keyed) == 0 {
			continue
		}
		if it := ps.itemOf(ps.keyed[0]); it != nil && it.kind == same {
			if b, ok := ov.startBreak(ps.lab.first); ok {
				if b.j == it.j && b.cut == 0 {
					agree++
				} else {
					disagree++
				}
			}
		}
		if it := ps.itemOf(ps.keyed[len(ps.keyed)-1]); it != nil && it.kind == same {
			if b, ok := ov.nextBreak(ps.lab.last); ok && b.cut == 0 {
				if ov.keyedBetween(it.j+1, b.j) == 0 {
					agree++
				} else {
					disagree++
				}
			}
		}
	}
	return agree, disagree
}

func numKey(n pageNum) string { return strconv.Itoa(n.n) + n.suffix }

// startBreak is the base's page of that number.
func (ov *overlay) startBreak(n pageNum) (brk, bool) {
	if k, ok := ov.byLab[numKey(n)]; ok {
		return ov.breaks[k], true
	}
	return brk{}, false
}

// nextBreak is the base's page after the one of that number (after the
// last before it, for an A-page the base does not have); ok false at
// the end, or when nothing is known.
func (ov *overlay) nextBreak(n pageNum) (brk, bool) {
	k, ok := ov.byLab[numKey(n)]
	if !ok {
		k = -1
		for i, b := range ov.breaks {
			if l, ok := parseLabel(b.label); ok && l.first.compare(n) < 0 {
				k = i
			}
		}
		if k < 0 {
			return brk{}, false
		}
	}
	if k+1 >= len(ov.breaks) {
		return brk{j: len(ov.base)}, true // the base's last page: up to its end
	}
	return ov.breaks[k+1], true
}

// keyedBetween counts the keyed base elements in [a, b).
func (ov *overlay) keyedBetween(a, b int) int {
	n := 0
	for j := max(a, 0); j < b && j < len(ov.base); j++ {
		if ov.base[j].key != "" {
			n++
		}
	}
	return n
}

// itemOf is the item of page element i (nil none).
func (ps *pageState) itemOf(i int) *item {
	for k := range ps.items {
		if ps.items[k].i == i {
			return &ps.items[k]
		}
	}
	return nil
}

// adjacent tells whether q is the page right after p, nothing between
// them in the base: by their labels (12 then 13 or 12A; 12-13 then 14).
func adjacent(p, q *pageState) bool {
	return p.labOK && q.labOK && p.lab.last.next(q.lab.first)
}

// adjacentIn is adjacent, with the base's pages where it knows both: no
// page of it between them.
func (ov *overlay) adjacentIn(p, q *pageState) bool {
	if !adjacent(p, q) {
		return false
	}
	if !ov.trust {
		return true
	}
	a, aok := ov.byLab[numKey(p.lab.last)]
	b, bok := ov.byLab[numKey(q.lab.first)]
	if aok && bok {
		return b == a+1
	}
	if aok && !bok { // a new A-page after a page of the base
		return true
	}
	return true
}

// settle decides each page's span and seams, in the pages' order.
func (ov *overlay) settle() {
	prevE := 0
	var prev *pageState
	for k, ps := range ov.pages {
		if k > 0 && ps.labOK && ov.pages[k-1].labOK && ov.pages[k-1].lab.first.compare(ps.lab.first) > 0 {
			ps.rep.Problems |= OutOfOrder
		}
		if want, ok := ov.o.Place[ps.idx]; ok && want == Skip {
			ps.rep.Skipped = true
			continue
		}
		next, after := ov.neighbours(k)
		before := prev // the page right before, placed
		if k == 0 || prev != ov.pages[k-1] {
			before = nil
		}
		switch {
		case ps.choice >= 0:
			ov.settleAligned(ps, before, next, after, prevE)
		case len(ps.cands) > 0 && !ps.Omitted:
			ps.rep.Problems |= Unplaced // its text is where other pages are
		default:
			ov.settleUnaligned(ps, before, next, after, prevE)
		}
		ov.reportChoice(ps)
		if !ps.placed {
			ps.rep.Skipped = true
			continue
		}
		prevE, prev = ps.E, ps
	}
}

// neighbours are the next page after page k placed by its text, and
// the page right after it.
func (ov *overlay) neighbours(k int) (next, after *pageState) {
	for _, q := range ov.pages[k+1:] {
		if q.choice >= 0 {
			next = q
			break
		}
	}
	if k+1 < len(ov.pages) {
		after = ov.pages[k+1]
	}
	return next, after
}

// reportChoice notes a settled page's choices, and the problems of its
// choice and seams.
func (ov *overlay) reportChoice(ps *pageState) {
	ps.rep.Choices, ps.rep.Choice = len(ps.cands), ps.choice
	if ps.choice >= 0 && ps.choice != ps.best {
		if _, chosen := ov.o.Place[ps.idx]; !chosen {
			ps.rep.Problems |= Elsewhere
		}
	}
	if ps.rep.Before == SeamGuessed || ps.rep.After == SeamGuessed {
		ps.rep.Problems |= Unsure
	}
}

// settleAligned settles a page placed by its text.
// prev is the page right before it (nil: none placed), next the next
// page placed by its text, after the page right after it.
func (ov *overlay) settleAligned(ps *pageState, prev, next, after *pageState, prevE int) {
	fa, la := firstAnchor(ps.items), lastAnchor(ps.items)
	if fa >= len(ps.items) || la < 0 {
		return
	}
	ja := ps.items[fa].j
	found := 0
	for _, i := range ps.keyed {
		if it := ps.itemOf(i); it != nil && it.kind != added {
			found++
		}
	}
	ps.rep.Confidence = float64(found) / float64(max(1, len(ps.keyed)))
	defer func() { // a page of new text between two edges the base's pages confirm is where it is
		trusted := ov.trust && ps.rep.Before == SeamFits && ps.rep.After == SeamFits
		if ps.rep.Confidence < minConfidence && !trusted {
			ps.rep.Problems |= Weak
		}
	}()
	first, last := ps.keyed[0], ps.keyed[len(ps.keyed)-1]
	ov.settleTop(ps, prev, first, ja, prevE)
	ov.settleBottom(ps, next, after, first, last)
	ps.placed = true
}

// settleTop finds where an aligned page starts: its S and its Before seam.
// first is the page's first keyed element, ja the base element its first
// anchor is.
func (ov *overlay) settleTop(ps *pageState, prev *pageState, first, ja, prevE int) {
	it0 := ps.itemOf(first)
	sb, sbOK := ov.topBreak(ps, prevE, ja)
	switch {
	case it0.kind == frag:
		ps.S, ps.rep.Before = it0.j, SeamGuessed
		switch {
		case it0.keep:
			ps.rep.Before = SeamFits
		case sbOK && sb.j == it0.j && sb.cut > 0:
			ov.refragTail(ps, it0, sb.j, sb.cut)
			ps.rep.Before = SeamFits
		}
	case sbOK:
		ps.S, ps.rep.Before = sb.j, SeamFits
		if sb.cut > 0 && it0.kind == added {
			ov.refragTail(ps, it0, sb.j, sb.cut)
		}
	case prev != nil && ov.adjacentIn(prev, ps):
		ps.S, ps.rep.Before = prevE, SeamFits
		if ov.keyedBetween(prevE, ja) > maxGap {
			ps.rep.Before = SeamGuessed
		}
	case it0.kind == same || it0.kind == changed:
		ps.S, ps.rep.Before = it0.j, SeamFits
	default:
		ps.S, ps.rep.Before = ja, SeamGuessed
	}
	ps.S = min(max(ps.S, prevE), ja)
}

// settleBottom finds where an aligned page ends: its E and its After
// seam. The items may have changed since the top was settled, so its
// anchors are found again.
func (ov *overlay) settleBottom(ps *pageState, next, after *pageState, first, last int) {
	topFrag := ps.itemOf(first).kind == frag
	itL := ps.itemOf(last)
	jb := ps.items[lastAnchor(ps.items)].j
	limit := ov.endLimit(next)
	nb, nbOK := ov.bottomBreak(ps, jb, limit)
	switch {
	case itL.kind == frag && (first != last || !topFrag):
		ps.E, ps.rep.After = itL.j+1, SeamGuessed
		ov.fragEnd(ps, itL, nb, nbOK)
	case nbOK:
		ps.E, ps.rep.After = nb.j, SeamFits
		if nb.cut > 0 && itL.kind == added {
			ov.refragHead(ps, itL, nb.j, nb.cut)
			ps.E = nb.j + 1
		}
	case next != nil && next == after && ov.adjacentIn(ps, next):
		ps.E, ps.rep.After = max(jb+1, limit-1), SeamFits
		if ov.keyedBetween(jb+1, ps.E) > maxGap {
			ps.rep.After = SeamGuessed
		}
	case itL.kind == same || itL.kind == changed || itL.kind == frag:
		ps.E, ps.rep.After = jb+1, SeamFits
		if ps.lab.first != ps.lab.last {
			ps.rep.Problems |= CutUnknown // a range label: what it took out is not known
		}
	default:
		ps.E, ps.rep.After = jb+1, SeamGuessed
	}
	ps.E = max(ps.E, jb+1, ps.S)
}

// endLimit is as far as a page may end: up to the first anchor of the
// next page placed by its text (the base's end: none).
func (ov *overlay) endLimit(next *pageState) int {
	if next != nil && next.choice >= 0 {
		if nf := firstAnchor(next.items); nf < len(next.items) {
			return next.items[nf].j + 1
		}
	}
	return len(ov.base)
}

// fragEnd settles the bottom seam of a page that ends in a part of a
// base element: it fits when the part is kept as it is, or when the
// base's page break cuts that element (the part then cut there).
func (ov *overlay) fragEnd(ps *pageState, itL *item, nb brk, nbOK bool) {
	switch {
	case itL.keep:
		ps.rep.After = SeamFits
	case nbOK && nb.j == itL.j && nb.cut > 0:
		ov.refragHead(ps, itL, nb.j, nb.cut)
		ps.rep.After = SeamFits
	}
}

// topBreak is the base's page break an aligned page starts at, when the
// base's pages are trusted and it lies between prevE and ja.
func (ov *overlay) topBreak(ps *pageState, prevE, ja int) (brk, bool) {
	if !ov.trust || !ps.labOK {
		return brk{}, false
	}
	sb, ok := ov.startBreak(ps.lab.first)
	return sb, ok && sb.j >= prevE && sb.j <= ja
}

// bottomBreak is the base's page break an aligned page ends at, when the
// base's pages are trusted and it lies after jb, up to limit (a cut
// inside an element there must be inside the base).
func (ov *overlay) bottomBreak(ps *pageState, jb, limit int) (brk, bool) {
	if !ov.trust || !ps.labOK {
		return brk{}, false
	}
	nb, ok := ov.nextBreak(ps.lab.last)
	ok = ok && nb.j > jb && nb.j <= limit
	if ok && nb.cut > 0 && nb.j >= len(ov.base) {
		ok = false
	}
	return nb, ok
}

// refragTail makes the page's first element the end of base element j
// from cut (where the base's page starts in it).
func (ov *overlay) refragTail(ps *pageState, it *item, j, cut int) {
	*it = ov.tailMerge(ps.elems[ps.keyed[0]], j, cut, true)
	it.kind, it.j, it.i = frag, j, ps.keyed[0]
	ps.items = slices.DeleteFunc(ps.items, func(x item) bool { return x.kind == removed && x.j == j })
}

// refragHead makes the page's last element the start of base element j
// up to cut (where the base's next page starts in it).
func (ov *overlay) refragHead(ps *pageState, it *item, j, cut int) {
	*it = ov.headMerge(ps.elems[ps.keyed[len(ps.keyed)-1]], j, cut, true)
	it.kind, it.j, it.i = frag, j, ps.keyed[len(ps.keyed)-1]
	ps.items = slices.DeleteFunc(ps.items, func(x item) bool { return x.kind == removed && x.j == j })
}

// settleUnaligned settles a page with no place by its text (all new, or
// OMITTED): by the base's pages, else between its neighbours.
func (ov *overlay) settleUnaligned(ps *pageState, prev, next, after *pageState, prevE int) {
	for _, i := range ps.keyed {
		ps.items = append(ps.items, item{kind: added, j: -1, i: i})
	}
	if ps.Omitted {
		ps.rep.Confidence = 1
	}
	limit := len(ov.base)
	if next != nil {
		if nf := firstAnchor(next.items); nf < len(next.items) {
			limit = next.items[nf].j
		}
	}
	prevAdj := prev != nil && ov.adjacentIn(prev, ps)
	nextAdj := next != nil && next == after && ov.adjacentIn(ps, next)
	if ov.trust && ps.labOK && ov.settleByBreaks(ps, prev, prevE, limit, prevAdj) {
		return
	}
	ov.settleBetween(ps, prev, prevE, limit, prevAdj, nextAdj)
}

// settleByBreaks settles an unaligned page by the base's pages, when
// they say where it goes; false when they do not.
//
//nolint:gocyclo // three cases of where the base's pages put the page, each one condition
func (ov *overlay) settleByBreaks(ps, prev *pageState, prevE, limit int, prevAdj bool) bool {
	sb, sok := ov.startBreak(ps.lab.first)
	nb, nok := ov.nextBreak(ps.lab.last)
	if sok && nok && sb.cut == 0 && nb.cut == 0 && sb.j >= prevE && nb.j <= limit && sb.j <= nb.j {
		ps.S, ps.E, ps.placed = sb.j, nb.j, true
		ps.rep.Before, ps.rep.After = SeamFits, SeamFits
		return true
	}
	if !sok && !ps.Omitted && nok && nb.cut == 0 && nb.j >= prevE && nb.j <= limit {
		// a new A-page: between its base page and the next
		ps.S, ps.E, ps.placed = nb.j, nb.j, true
		ps.rep.Before, ps.rep.After = SeamFits, SeamFits
		return true
	}
	if !sok && prevAdj && (ps.Omitted || ps.lab.first.n == prev.lab.last.n) { // a new A-page
		ps.S, ps.E, ps.placed = prevE, prevE, true
		ps.rep.Before, ps.rep.After = SeamFits, SeamFits
		if ps.Omitted {
			ps.placed = false
			ps.rep.Problems |= CutUnknown
		}
		return true
	}
	return false
}

// settleBetween settles an unaligned page between its neighbours.
func (ov *overlay) settleBetween(ps, prev *pageState, prevE, limit int, prevAdj, nextAdj bool) {
	switch {
	case prevAdj && nextAdj:
		ps.S, ps.E, ps.placed = prevE, max(prevE, limit), true
		ps.rep.Before, ps.rep.After = SeamFits, SeamFits
	case ps.Omitted:
		ps.rep.Problems |= CutUnknown
		return
	case prevAdj:
		ps.S, ps.E, ps.placed = prevE, prevE, true
		ps.rep.Before, ps.rep.After = SeamFits, SeamGuessed
		if ps.lab.first.n == prev.lab.last.n { // an A-page: what overflowed, and new text
			ps.rep.After = SeamFits
		}
	case nextAdj:
		ps.S, ps.E, ps.placed = limit, limit, true
		ps.rep.Before, ps.rep.After = SeamGuessed, SeamFits
	default:
		ps.rep.Problems |= Unplaced
		return
	}
	if ps.rep.Before != SeamFits || ps.rep.After != SeamFits {
		ps.rep.Problems |= Weak
	}
}

// emit splices the pages' spans into the base.
func (ov *overlay) emit() (string, Report) {
	var b strings.Builder
	var rep Report
	rep.BreaksUsed = ov.trust
	lineCount := 0
	write := func(s string) {
		b.WriteString(s)
		lineCount += strings.Count(s, "\n")
	}
	cursor := 0
	for _, ps := range ov.pages {
		if !ps.placed {
			rep.Pages = append(rep.Pages, ps.rep)
			continue
		}
		start, end, lead, text, marks := ov.pageText(ps)
		start, end = max(start, cursor), max(end, cursor)
		write(ov.text[cursor:start])
		ps.rep.From, ps.rep.To = start, end
		ps.rep.At = b.Len()
		for _, m := range marks {
			rep.Marks = append(rep.Marks, Mark{Line: lineCount + lead + m, Set: ps.Set})
		}
		write(text)
		ps.rep.End = b.Len()
		cursor = end
		rep.Pages = append(rep.Pages, ps.rep)
	}
	write(ov.text[cursor:])
	slices.SortFunc(rep.Marks, func(a, b Mark) int { return a.Line - b.Line })
	rep.Marks = slices.CompactFunc(rep.Marks, func(a, b Mark) bool { return a.Line == b.Line })
	return b.String(), rep
}

// pageText is what a placed page writes over the base's text from start
// to end, with its marked lines (marks, lines of out) and how many lines
// come before its own text (lead).
func (ov *overlay) pageText(ps *pageState) (start, end, lead int, out string, marks []int) {
	pieces := ov.pieces(ps)
	var text strings.Builder
	addPiece := func(p piece) {
		if text.Len() > 0 {
			text.WriteString("\n\n")
		}
		at := strings.Count(text.String(), "\n")
		for _, m := range p.marked {
			marks = append(marks, at+m)
		}
		text.WriteString(p.text)
	}
	switch {
	case ps.E > ps.S:
		start, end = ov.base[ps.S].Start, ov.base[ps.E-1].End
		for _, p := range pieces {
			addPiece(p)
		}
		if text.Len() > 0 {
			text.WriteString(ov.text[ov.base[ps.E-1].TextEnd:ov.base[ps.E-1].End])
		}
	case ps.S < len(ov.base):
		start = ov.base[ps.S].Start
		end = start
		for _, p := range pieces {
			addPiece(p)
		}
		if text.Len() > 0 {
			text.WriteString("\n\n")
		}
	default:
		start = ov.body
		if n := len(ov.base); n > 0 {
			start = ov.base[n-1].TextEnd
		}
		end = start
		for _, p := range pieces {
			addPiece(p)
		}
		if text.Len() > 0 {
			lead = 2
			s := text.String()
			text.Reset()
			text.WriteString("\n\n" + s)
		}
	}
	return start, end, lead, text.String(), marks
}

// piece is a run of a page's span as written, with its marked lines.
type piece struct {
	text   string
	marked []int
}

// pieces are what a page puts in its span, in order: its elements, the
// base's where it has them as they are, the base's elements the pages
// do not carry (notes, sections) where they were.
func (ov *overlay) pieces(ps *pageState) []piece {
	var out []piece
	cur := ps.S
	unkeyed := func(to int) {
		for ; cur < to && cur < ps.E; cur++ {
			if ov.base[cur].key == "" {
				out = append(out, piece{text: ov.raw(cur)})
			}
		}
	}
	for _, it := range ps.items {
		if it.kind != added && (it.j < ps.S || it.j >= ps.E) {
			continue
		}
		if it.j >= 0 {
			unkeyed(it.j)
			cur = max(cur, it.j+1)
		}
		var e elem
		if it.i >= 0 {
			e = ps.elems[it.i]
		}
		switch it.kind {
		case same:
			raw := ov.raw(it.j)
			out = append(out, piece{raw, clampLines(e.marked, raw)})
		case changed:
			out = append(out, ov.changedPiece(ps, it, e))
		case added:
			out = append(out, piece{e.text, slices.Clone(e.marked)})
		case frag:
			out = append(out, piece{it.text, it.marked})
		}
	}
	unkeyed(ps.E)
	return out
}

// changedPiece is what a changed element puts in its page's span.
func (ov *overlay) changedPiece(ps *pageState, it item, e elem) piece {
	if len(e.marked) == 0 && ov.marking {
		// unmarked where the set marks its changes: the same text
		// read otherwise keeps the base's; a real change is theirs,
		// taken, and said (the base's kept when chosen)
		raw := ov.raw(it.j)
		if ov.sameReading(raw, e.text) {
			return piece{text: raw}
		}
		u := Unmarked{Page: ps.idx, Elem: it.i, Base: raw, Text: e.text, Kept: ov.o.KeepBase[[2]int{ps.idx, it.i}]}
		ps.rep.Unmarked = append(ps.rep.Unmarked, u)
		if u.Kept {
			return piece{text: raw}
		}
		ps.rep.Problems |= UnmarkedChange
	}
	t := e.text
	if ov.o.Carry != nil {
		t = ov.o.Carry(ov.raw(it.j), e.text)
	}
	return piece{t, clampLines(e.marked, t)}
}

// clampLines are marked lines in a text of its own lines.
func clampLines(marked []int, text string) []int {
	n := strings.Count(text, "\n") + 1
	var out []int
	for _, m := range marked {
		out = append(out, min(m, n-1))
	}
	return slices.Compact(out)
}

// sameReading tells whether base and page elements are one text read two
// ways (Options.SameReading).
func (ov *overlay) sameReading(base, page string) bool {
	if ov.o.SameReading != nil {
		return ov.o.SameReading(base, page)
	}
	return FormatSame(base, page, ov.o.IsHeading)
}
