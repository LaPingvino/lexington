// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

// Package scriptdiff compares two versions of a script (or of a story in
// Markdown) element by element, as a writer reads the change: which
// scenes changed, and in them which elements were cut, added or changed,
// a changed one word by word. It is what Collaboration > Drafts… > Compare shows,
// what production's revision colours (PRODUCTION step 4) build on, and
// File > Merge Changes…'s three-way merge (merge.go).
//
// An element is a paragraph: the lines between blank lines (a scene
// heading, an action paragraph, a character's cue with their lines).
// Long work calls pace.Yield, for the web version's page.
package scriptdiff

import (
	"strings"
	"unicode"

	"github.com/LaPingvino/lexington/pace"
)

// Kind is what happened to an element (or a word).
type Kind int

const (
	Same    Kind = iota // in both, the same
	Removed             // only in the old
	Added               // only in the new
	Changed             // in both, changed: Words say how
)

// Element is a paragraph of the script.
type Element struct {
	Text    string
	Heading bool // a scene heading (or a Markdown heading)
}

// Word is a run of a changed element's text: words, spaces, punctuation.
type Word struct {
	Text string
	Kind Kind // Same, Removed or Added
}

// Row is an element as compared. One version's element the other has
// cut in pieces (a heading run into its action; two paragraphs joined)
// is a row for each piece: Old (or New) is that piece of it.
type Row struct {
	Kind     Kind
	Old, New string // the old and the new text ("" where it has none)
	Words    []Word // a Changed row's words, the removed before the added (a Form row's too)
	Heading  bool
	// Form: a Same row whose texts differ, but only in form (case,
	// quotes and dashes, spacing and line breaks, emphasis, notes, scene
	// numbers, (CONT'D), or cut where the other is not): Words say how
	// (none for a piece the same word for word)
	Form bool
	// Outline: a section, synopsis, boneyard or note on its own: of the
	// outline, not the script's text
	Outline bool
	// Piece: one of the pieces of an element the other version has
	// whole (see Row)
	Piece Piece
	// Moved: a Removed or Added row whose element the other version has
	// elsewhere, as it is or but for form
	Moved bool
}

// Piece is where a row's piece is, of an element one version has whole.
type Piece int

const (
	NoPiece   Piece = iota
	JoinsNext       // the new joins it with the old element after it
	JoinsPrev       // the new joins it with the old element before it
	SplitNext       // the old had it in one with the new element after it
	SplitPrev       // the old had it in one with the new element before it
)

// Scene is a scene's rows: Heading is its heading (the new one if it
// changed; "" before the first scene).
type Scene struct {
	Heading string
	Rows    []Row
	Changed bool // any row not Same
}

// Split cuts a script into its elements; isHeading tells a scene
// heading's line (nil: none).
func Split(text string, isHeading func(string) bool) []Element {
	ps := SplitAt(text, isHeading)
	es := make([]Element, len(ps))
	for i, p := range ps {
		es[i] = p.Element
	}
	return es
}

// Placed is an element with where it is in the text, in bytes: Start its
// first line's, TextEnd its last line's end, End the next element's
// start (the text's end for the last).
type Placed struct {
	Element
	Start, TextEnd, End int
}

// SplitAt is Split with each element's place in the text.
func SplitAt(text string, isHeading func(string) bool) []Placed {
	var es []Placed
	var cur []string
	start, textEnd := 0, 0
	flush := func() {
		if len(cur) == 0 {
			return
		}
		t := strings.ReplaceAll(strings.Join(cur, "\n"), "\r", "")
		if n := len(es); n > 0 {
			es[n-1].End = start
		}
		es = append(es, Placed{Element: Element{Text: t, Heading: isHeading != nil && len(cur) == 1 && isHeading(cur[0])},
			Start: start, TextEnd: textEnd, End: len(text)})
		cur = cur[:0]
	}
	for at := 0; at <= len(text); {
		end := strings.IndexByte(text[at:], '\n')
		next := 0
		if end < 0 {
			end, next = len(text), len(text)+1
		} else {
			end += at
			next = end + 1
		}
		line := strings.TrimRightFunc(text[at:end], unicode.IsSpace)
		if line == "" {
			flush()
		} else {
			if len(cur) == 0 {
				start = at
			}
			cur = append(cur, line)
			textEnd = end
		}
		at = next
	}
	flush()
	return es
}

// Diff compares the old elements with the new, as aligned (align.go).
func Diff(old, new []Element) []Row {
	rows, _ := DiffAt(old, new)
	return rows
}

// At is where a row's texts are: the old and the new element it is (or
// is a piece of), -1 where it has none.
type At struct{ Old, New int }

// DiffAt is Diff with where each row is: a step through the differences
// in the text goes to the new element's place, and takes a piece's
// whole element.
func DiffAt(old, new []Element) ([]Row, []At) {
	var rows []Row
	var ats []At
	put := func(r Row, i, j int) {
		rows = append(rows, r)
		ats = append(ats, At{i, j})
	}
	ok, nk := outlineKinds(old), outlineKinds(new)
	for _, r := range diffIdx(old, new, true) {
		switch {
		case r.kind == Same:
			put(Row{Kind: Same, Old: old[r.i].Text, New: new[r.j].Text, Heading: new[r.j].Heading,
				Outline: nk[r.j] != 0}, r.i, r.j)
		case r.kind == Removed:
			put(Row{Kind: Removed, Old: old[r.i].Text, Heading: old[r.i].Heading, Outline: ok[r.i] != 0}, r.i, -1)
		case r.kind == Added:
			put(Row{Kind: Added, New: new[r.j].Text, Heading: new[r.j].Heading, Outline: nk[r.j] != 0}, -1, r.j)
		case r.ni == 1 && r.nj == 1:
			put(pairRow(old[r.i].Text, new[r.j].Text, new[r.j].Heading, nk[r.j] != 0, false), r.i, r.j)
		case r.ni == 1: // the old one, cut in the new's pieces
			splitRows(put, old[r.i].Text, new[r.j:r.j+r.nj], nk[r.j:], r.i, r.j)
		default: // the new one, cut in the old's pieces
			joinRows(put, new[r.j].Text, old[r.i:r.i+r.ni], ok[r.i:], r.i, r.j)
		}
	}
	markMoved(rows)
	return rows, ats
}

// pairRow is the row of old text o as new text n: the same, changed, or
// the same but for form.
func pairRow(o, n string, heading, ol bool, form bool) Row {
	if o == n {
		return Row{Kind: Same, Old: o, New: n, Heading: heading, Outline: ol, Form: form}
	}
	r := Row{Kind: Changed, Old: o, New: n, Words: Words(o, n), Heading: heading, Outline: ol}
	if norm(o) == norm(n) {
		r.Kind, r.Form = Same, true
	}
	return r
}

// splitRows puts the rows of old element i's text o, cut in the pieces
// of the new elements es from j (kinds: their outline kinds).
func splitRows(put func(Row, int, int), o string, es []Element, kinds []byte, i, j int) {
	var parts []string
	for x, e := range es {
		if kinds[x] == 0 {
			parts = append(parts, e.Text)
		}
	}
	ps := cut(o, parts)
	for x, e := range es {
		if kinds[x] != 0 {
			put(Row{Kind: Added, New: e.Text, Outline: true}, -1, j+x)
			continue
		}
		if ps[0] == "" {
			put(Row{Kind: Added, New: e.Text, Heading: e.Heading}, -1, j+x)
		} else {
			p := pairRow(ps[0], e.Text, e.Heading, false, true)
			if p.Piece = SplitNext; len(ps) == 1 {
				p.Piece = SplitPrev
			}
			put(p, i, j+x)
		}
		ps = ps[1:]
	}
}

// joinRows puts the rows of the old elements es from i, joined in new
// element j's text n (kinds: their outline kinds).
func joinRows(put func(Row, int, int), n string, es []Element, kinds []byte, i, j int) {
	var parts []string
	for x, e := range es {
		if kinds[x] == 0 {
			parts = append(parts, e.Text)
		}
	}
	ps := cut(n, parts)
	for x, e := range es {
		if kinds[x] != 0 {
			put(Row{Kind: Removed, Old: e.Text, Outline: true}, i+x, -1)
			continue
		}
		if ps[0] == "" {
			put(Row{Kind: Removed, Old: e.Text, Heading: e.Heading}, i+x, -1)
		} else {
			p := pairRow(e.Text, ps[0], e.Heading, false, true)
			if p.Piece = JoinsNext; len(ps) == 1 {
				p.Piece = JoinsPrev
			}
			put(p, i+x, j)
		}
		ps = ps[1:]
	}
}

// markMoved marks the rows cut here and added there, the same but for
// form, as moved.
func markMoved(rows []Row) {
	gone := map[string][]int{}
	for x, r := range rows {
		if r.Kind == Removed && !r.Outline {
			if k := norm(r.Old); k != "" {
				gone[k] = append(gone[k], x)
			}
		}
	}
	for x, r := range rows {
		if r.Kind != Added || r.Outline {
			continue
		}
		if k := norm(r.New); len(gone[k]) > 0 {
			rows[gone[k][0]].Moved, rows[x].Moved = true, true
			gone[k] = gone[k][1:]
		}
	}
}

// Alike tells whether two elements share half their words or more, in
// order: one is the other changed, not another element.
func Alike(a, b string) bool {
	wa, wb := words(a), words(b)
	if len(wa) == 0 || len(wb) == 0 {
		return false
	}
	same := 0
	for _, op := range diff(wa, wb) {
		if op == Same {
			same++
		}
	}
	return 2*same*2 >= len(wa)+len(wb) // 2·same / (|a|+|b|) ≥ ½
}

// Words compares two texts word by word: runs of them in order, each
// Same, Removed or Added.
func Words(old, new string) []Word {
	a, b := tokens(old), tokens(new)
	var ws []Word
	add := func(t string, k Kind) {
		if n := len(ws); n > 0 && ws[n-1].Kind == k {
			ws[n-1].Text += t
			return
		}
		ws = append(ws, Word{t, k})
	}
	i, j := 0, 0
	ops := diff(a, b)
	// removed before added within a change
	for k := 0; k < len(ops); {
		if ops[k] == Same {
			add(a[i], Same)
			i, j, k = i+1, j+1, k+1
			continue
		}
		var ins []string
		for ; k < len(ops) && ops[k] != Same; k++ {
			if ops[k] == Removed {
				add(a[i], Removed)
				i++
			} else {
				ins = append(ins, b[j])
				j++
			}
		}
		for _, t := range ins {
			add(t, Added)
		}
	}
	return ws
}

// LineWords compares two texts line by line, as a line diff does (git
// diff's, not its --word-diff): a line changed at all is the old line
// removed and the new one added, each Word a line with its line break
// (none after the last).
func LineWords(old, new string) []Word {
	a, b := strings.Split(old, "\n"), strings.Split(new, "\n")
	var ws []Word
	add := func(t string, k Kind) {
		if n := len(ws); n > 0 && ws[n-1].Kind == k {
			ws[n-1].Text += "\n" + t
			return
		}
		if n := len(ws); n > 0 {
			ws[n-1].Text += "\n"
		}
		ws = append(ws, Word{t, k})
	}
	i, j := 0, 0
	ops := diff(a, b)
	for k := 0; k < len(ops); {
		if ops[k] == Same {
			add(a[i], Same)
			i, j, k = i+1, j+1, k+1
			continue
		}
		var ins []string
		for ; k < len(ops) && ops[k] != Same; k++ {
			if ops[k] == Removed {
				add(a[i], Removed)
				i++
			} else {
				ins = append(ins, b[j])
				j++
			}
		}
		for _, t := range ins {
			add(t, Added)
		}
	}
	return ws
}

// Group puts rows in their scenes.
func Group(rows []Row) []Scene {
	scenes := []Scene{{}}
	for _, r := range rows {
		if r.Heading {
			h := r.New
			if r.Kind == Removed {
				h = r.Old
			}
			scenes = append(scenes, Scene{Heading: h})
		}
		s := &scenes[len(scenes)-1]
		s.Rows = append(s.Rows, r)
		s.Changed = s.Changed || r.Kind != Same
	}
	if len(scenes[0].Rows) == 0 {
		scenes = scenes[1:]
	}
	return scenes
}

// Count is how many elements were removed, added and changed.
func Count(rows []Row) (removed, added, changed int) {
	for _, r := range rows {
		switch r.Kind {
		case Removed:
			removed++
		case Added:
			added++
		case Changed:
			changed++
		}
	}
	return
}

// words are a text's words without their punctuation, as aligned.
func words(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' && r != '’'
	})
}

// tokens are a text's words, the spaces between them and its other
// characters (punctuation) one by one.
func tokens(s string) []string {
	var ts []string
	class := func(r rune) int {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'' || r == '’':
			return 1
		case unicode.IsSpace(r):
			return 2
		}
		return 3
	}
	start, prev := 0, 0
	for i, r := range s {
		c := class(r)
		if i > start && (c != prev || c == 3) {
			ts = append(ts, s[start:i])
			start = i
		}
		prev = c
	}
	if start < len(s) {
		ts = append(ts, s[start:])
	}
	return ts
}

// diff is the edit script from a to b, Myers' O(ND) algorithm, the common
// start and end taken off first: Same, Removed (a's next) or Added (b's
// next) in order. Two texts too unlike for Myers within maxEdits are
// anchored first on what each has once (patience), and compared so
// between those.
func diff(a, b []string) []Kind {
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	ops := make([]Kind, 0, len(a)+len(b))
	for range pre {
		ops = append(ops, Same)
	}
	ma, mb := a[pre:len(a)-suf], b[pre:len(b)-suf]
	mid, ok := myers(ma, mb)
	if !ok {
		mid = patience(ma, mb)
	}
	ops = append(ops, mid...)
	for range suf {
		ops = append(ops, Same)
	}
	return ops
}

// patience is the edit script anchored on what a and b each have once,
// in the order both keep; between the anchors, diff. With none, all of
// a out and all of b in.
func patience(a, b []string) []Kind {
	pairs := uniquePairs(a, b)
	if len(pairs) == 0 {
		return allOut(a, b)
	}
	var ops []Kind
	i, j := 0, 0
	for _, p := range pairs {
		ops = append(ops, diff(a[i:p[0]], b[j:p[1]])...)
		ops = append(ops, Same)
		i, j = p[0]+1, p[1]+1
		pace.Yield()
	}
	return append(ops, diff(a[i:], b[j:])...)
}

func allOut(a, b []string) []Kind {
	ops := make([]Kind, 0, len(a)+len(b))
	for range a {
		ops = append(ops, Removed)
	}
	for range b {
		ops = append(ops, Added)
	}
	return ops
}

// maxEdits is as many edits as myers looks for: past it (two drafts with
// little in common) the trace would grow too big.
const maxEdits = 2000

// myers is the shortest edit script; false past maxEdits.
func myers(a, b []string) ([]Kind, bool) {
	n, m := len(a), len(b)
	if n == 0 || m == 0 {
		return allOut(a, b), true
	}
	trace, ok := myersTrace(a, b)
	if !ok {
		return nil, false
	}
	return myersPath(trace, n, m), true
}

// myersTrace is v as each round of Myers' walk found it, from -d-1 to
// d+1, up to the round that reached both ends; false when too unlike.
func myersTrace(a, b []string) ([][]int, bool) {
	n, m := len(a), len(b)
	max := n + m
	off := max + 1
	v := make([]int, 2*max+3)
	var trace [][]int // v as each round found it, from -d-1 to d+1
	found := false
	for d := 0; d <= max && !found; d++ {
		pace.Yield()
		if d > maxEdits { // too unlike to follow so
			return nil, false
		}
		trace = append(trace, append([]int(nil), v[off-d-1:off+d+2]...))
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = v[off+k+1]
			} else {
				x = v[off+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[off+k] = x
			if x >= n && y >= m {
				found = true
				break
			}
		}
	}
	return trace, true
}

// myersPath is the edit script back through the trace, from the ends
// n, m.
func myersPath(trace [][]int, n, m int) []Kind {
	var rev []Kind
	x, y := n, m
	for d := len(trace) - 1; d >= 0; d-- {
		vd := trace[d]
		at := func(k int) int { return vd[k+d+1] }
		k := x - y
		var pk int
		if k == -d || (k != d && at(k-1) < at(k+1)) {
			pk = k + 1
		} else {
			pk = k - 1
		}
		px := at(pk)
		py := px - pk
		for x > px && y > py {
			rev = append(rev, Same)
			x--
			y--
		}
		if d > 0 {
			if x == px {
				rev = append(rev, Added)
			} else {
				rev = append(rev, Removed)
			}
		}
		x, y = px, py
	}
	ops := make([]Kind, len(rev))
	for i, op := range rev {
		ops[len(rev)-1-i] = op
	}
	return ops
}

// Lines is the edit script from the old lines to the new: Same, Removed
// (the old's next) or Added (the new's next) in order, as the elements
// are compared (bounded the same way). Production's revision marks
// follow a script's lines through its issues with it.
func Lines(old, new []string) []Kind { return diff(old, new) }
