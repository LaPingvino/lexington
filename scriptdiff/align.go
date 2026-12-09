// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package scriptdiff

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/LaPingvino/lexington/pace"
)

// Aligning two versions as a writer reads the change (Joop 2026-12-06:
// a PDF import against the same script retyped "doesn't line up at
// all"). Elements are compared by their form-free keys (norm): what
// differs only in case, quotes and dashes, spacing and line breaks,
// emphasis marks, notes, scene numbers or (CONT'D) is the same element,
// retyped. Those the versions have the same anchor the comparison
// (what each has once first, patience); between two anchors, the
// elements left are paired by how many words they share (bounded
// dynamic programming over the stretch, not a fixed window), and an
// element one version has where the other has it cut in two or three
// (a heading run into its action; two paragraphs joined) is paired with
// those pieces. Sections, synopses, notes and the boneyard pair only with
// their own kind, and a heading only with a heading.

var (
	nNote    = regexp.MustCompile(`(?s)\[\[.*?\]\]`)
	nBone    = regexp.MustCompile(`(?s)/\*.*?\*/`)
	nNumber  = regexp.MustCompile(`\s#[\p{L}\p{N}.\-]+#\s*$`)
	nContd   = regexp.MustCompile(`(?i)\(\s*cont(?:['’.]?d|inued|\.)\s*\)`)
	nHead    = regexp.MustCompile(`^(int\.?\s*/\s*ext|ext\.?\s*/\s*int|i/e|e/i|int|ext|est)(?:\s*[.\-]+\s*|\s+)`)
	nWrapDsh = regexp.MustCompile(`(\pL)- +(\pL)`)
	nDashes  = regexp.MustCompile(`-{2,}`)
	nForm    = strings.NewReplacer(
		"‘", "'", "’", "'", "‚", "'", "‛", "'", "′", "'", "`", "'",
		"“", `"`, "”", `"`, "„", `"`, "‟", `"`, "″", `"`, "«", `"`, "»", `"`,
		"‐", "-", "‑", "-", "‒", "-", "–", "-", "—", "-", "―", "-", "−", "-",
		"…", "...", "*", "", "_", "", " ", " ")
)

// norm is an element's text as aligned: without what is form only.
func norm(s string) string {
	if strings.Contains(s, "[[") {
		s = nNote.ReplaceAllString(s, " ")
	}
	if strings.Contains(s, "/*") {
		s = nBone.ReplaceAllString(s, " ")
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = normLine(l, i == 0)
	}
	s = strings.ToLower(nForm.Replace(strings.Join(lines, " ")))
	s = normHeading(strings.Join(strings.Fields(s), " "))
	if strings.Contains(s, "- ") {
		s = nWrapDsh.ReplaceAllString(s, "$1-$2")
	}
	if strings.Contains(s, "--") {
		s = nDashes.ReplaceAllString(s, "-")
	}
	return tightPunctuation(s)
}

// normLine is a line of an element as norm reads it: without what marks
// its kind, its scene number or a CONT'D (first: the element's first
// line, where a section or synopsis mark goes).
func normLine(l string, first bool) string {
	l = strings.TrimSpace(l)
	if strings.HasPrefix(l, ".") && !strings.HasPrefix(l, "..") { // a forced heading
		l = l[1:]
	}
	l = strings.TrimLeft(l, "!@~>") // forced action, cue, lyrics; centred or a transition
	l = strings.TrimSuffix(l, "<")
	if strings.HasSuffix(l, "#") {
		l = nNumber.ReplaceAllString(l, "")
	}
	if strings.Contains(l, "(") {
		l = nContd.ReplaceAllString(l, "")
	}
	if first { // a section or synopsis: what it says
		l = strings.TrimLeft(l, "#=")
	}
	return strings.TrimSpace(l)
}

// normHeading writes a heading's INT – , INT. , INT/EXT, EXT./INT. one
// way.
func normHeading(s string) string {
	if !strings.HasPrefix(s, "i") && !strings.HasPrefix(s, "e") {
		return s
	}
	if m := nHead.FindStringSubmatch(s); m != nil {
		h := strings.ReplaceAll(strings.ReplaceAll(m[1], ".", ""), " ", "")
		if h == "ext/int" || h == "e/i" || h == "int/ext" {
			h = "i/e"
		}
		s = h + ". " + s[len(m[0]):]
	}
	return s
}

// tightPunctuation drops a space before , . ; : ! ? ) or after (.
func tightPunctuation(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' && (i+1 < len(s) && strings.IndexByte(",.;:!?)", s[i+1]) >= 0 || i > 0 && s[i-1] == '(') {
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// outlineKinds are what kind of the outline each element is, 0 none:
// a section, a synopsis, the boneyard (each element of it: it may hold
// blank lines) or a note on its own. Not a heading (a Markdown
// document's sections are its headings).
func outlineKinds(es []Element) []byte {
	ks := make([]byte, len(es))
	bone := false
	for i, e := range es {
		t := strings.TrimSpace(e.Text)
		switch {
		case bone || strings.HasPrefix(t, "/*"):
			ks[i] = '/'
		case e.Heading || t == "":
		case strings.HasPrefix(t, "#"):
			ks[i] = '#'
		case strings.HasPrefix(t, "=") && !strings.HasPrefix(t, "==="):
			ks[i] = '='
		case strings.HasPrefix(t, "[[") && strings.TrimSpace(nNote.ReplaceAllString(t, "")) == "":
			ks[i] = '['
		}
		if o, c := strings.LastIndex(t, "/*"), strings.LastIndex(t, "*/"); o >= 0 || c >= 0 {
			bone = o > c
		}
	}
	return ks
}

// alEl is an element as aligned.
type alEl struct {
	key     string
	bag     []int32 // its words' ids, sorted
	heading bool
	outline byte
}

// aligned are the elements as aligned, their words' ids shared by both
// versions.
func aligned(old, new []Element) (ao, an []alEl) {
	ids := map[string]int32{}
	one := func(e Element, kind byte) alEl {
		k := norm(e.Text)
		a := alEl{key: k, heading: e.Heading, outline: kind}
		for _, w := range words(k) {
			id, ok := ids[w]
			if !ok {
				id = int32(len(ids))
				ids[w] = id
			}
			a.bag = append(a.bag, id)
		}
		sort.Slice(a.bag, func(i, j int) bool { return a.bag[i] < a.bag[j] })
		return a
	}
	ao, an = make([]alEl, len(old)), make([]alEl, len(new))
	ko, kn := outlineKinds(old), outlineKinds(new)
	for i, e := range old {
		ao[i] = one(e, ko[i])
		pace.Yield()
	}
	for i, e := range new {
		an[i] = one(e, kn[i])
		pace.Yield()
	}
	return
}

// common is how many words two sorted bags share.
func common(a, b []int32) int {
	n, i, j := 0, 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			n, i, j = n+1, i+1, j+1
		case a[i] < b[j]:
			i++
		default:
			j++
		}
	}
	return n
}

func union(bs ...[]int32) []int32 {
	var u []int32
	for _, b := range bs {
		u = append(u, b...)
	}
	sort.Slice(u, func(i, j int) bool { return u[i] < u[j] })
	return u
}

// dice is how alike two bags are, 0 to 1: the words they share of all.
func dice(a, b []int32) float64 {
	if len(a)+len(b) == 0 {
		return 0
	}
	return 2 * float64(common(a, b)) / float64(len(a)+len(b))
}

const (
	pairAt    = 0.5  // as alike as two elements must be to be one changed
	joinAt    = 0.75 // as alike as one element and the pieces of it
	pieceIn   = 0.7  // as much of a piece as must be in the one it is of
	headingAt = 0.8  // as alike as a heading and what is none in the other (reading)
	maxJoin   = 4    // the most elements one is cut into (outline among them)
	maxCells  = 200_000
)

// idxRow is a row by its elements' indexes: i the old's, j the new's;
// a Changed row of ni old elements and nj new (one of them 1: one
// element cut in pieces); form: the same but for form (Changed, the
// keys equal or one cut otherwise).
type idxRow struct {
	kind   Kind
	i, j   int
	ni, nj int
	form   bool
}

// diffIdx is Diff by the elements' indexes. reading (Compare's, not a
// merge's): a heading may pair with what is none in the other, as alike
// as a heading retyped (a heading one version's heading test does not
// know), and one element with its pieces. A merge's scenes are cut at
// the headings, and its pieces are each their own change (the source
// pane puts them together; resplit.go cuts theirs at ours' breaks).
func diffIdx(old, new []Element, reading bool) []idxRow {
	ao, an := aligned(old, new)
	key := func(a alEl) string {
		if a.heading && !reading {
			return "\x01" + a.key
		}
		return a.key
	}
	ko, kn := make([]string, len(ao)), make([]string, len(an))
	for i, a := range ao {
		ko[i] = key(a)
	}
	for i, a := range an {
		kn[i] = key(a)
	}
	var rows []idxRow
	span := func(from, to int) []int {
		s := make([]int, 0, to-from)
		for x := from; x < to; x++ {
			s = append(s, x)
		}
		return s
	}
	// a stretch: paired whole if small enough, else first anchored on
	// what each has once in it
	var stretch func(i0, i1, j0, j1 int)
	stretch = func(i0, i1, j0, j1 int) {
		if (i1-i0)*(j1-j0) <= maxCells {
			rows = append(rows, pairUp(ao, an, span(i0, i1), span(j0, j1), reading)...)
			return
		}
		pairs := uniquePairs(ko[i0:i1], kn[j0:j1])
		if len(pairs) == 0 {
			rows = append(rows, pairUp(ao, an, span(i0, i1), span(j0, j1), reading)...) // cut along its diagonal
			return
		}
		i, j := i0, j0
		for _, p := range pairs {
			stretch(i, i0+p[0], j, j0+p[1])
			rows = append(rows, idxRow{kind: Changed, i: i0 + p[0], j: j0 + p[1], ni: 1, nj: 1, form: true})
			i, j = i0+p[0]+1, j0+p[1]+1
		}
		stretch(i, i1, j, j1)
	}
	stretch(0, len(old), 0, len(new))
	for x, r := range rows {
		if r.kind == Changed && r.ni == 1 && r.nj == 1 && old[r.i].Text == new[r.j].Text {
			rows[x].kind, rows[x].form = Same, false
		}
	}
	return rows
}

// uniquePairs are the places of what a and b each have once, in the
// order both keep (the longest such run).
func uniquePairs(a, b []string) [][2]int {
	type at struct{ n, i, nb, j int }
	seen := map[string]*at{}
	for i, s := range a {
		if x := seen[s]; x != nil {
			x.n++
		} else {
			seen[s] = &at{n: 1, i: i}
		}
	}
	for j, s := range b {
		if x := seen[s]; x != nil {
			x.nb++
			x.j = j
		}
	}
	var pairs [][2]int
	for i, s := range a {
		if x := seen[s]; x.n == 1 && x.nb == 1 && x.i == i {
			pairs = append(pairs, [2]int{i, x.j})
		}
	}
	js := make([]int, len(pairs))
	for k, p := range pairs {
		js[k] = p[1]
	}
	keep := lisSet(js)
	out := pairs[:0]
	for _, p := range pairs {
		if keep[p[1]] {
			out = append(out, p)
		}
	}
	return out
}

// pairUp makes a run of removed (del) and added (ins) elements rows:
// the pairing (one with one, or one with its pieces) in the run's order
// that has the most words in common, each pair at least so alike; the
// removed before the added between the pairs. A long run is cut in
// stretches along its diagonal, each paired so.
//
//nolint:gocyclo,funlen // one table filled over the run and read back, its closures sharing it
func pairUp(ao, an []alEl, del, ins []int, reading bool) []idxRow {
	n, m := len(del), len(ins)
	if n == 0 || m == 0 {
		return runRows(del, ins, nil)
	}
	if n*m > maxCells {
		c := 1
		for (n/c)*(m/c) > maxCells {
			c++
		}
		var rows []idxRow
		for x := range c {
			rows = append(rows, pairUp(ao, an, del[x*n/c:(x+1)*n/c], ins[x*m/c:(x+1)*m/c], reading)...)
		}
		return rows
	}
	pace.Yield()
	// best[a][b]: the most, del[:a] with ins[:b]; how: how it got there
	// (0 none; 1 removed; 2 added; 3 one with one; 4 one with one the
	// same but for form; 10+k one old with k
	// new; 20+k k old with one new)
	w := m + 1
	best := make([]float64, (n+1)*w)
	how := make([]int8, (n+1)*w)
	// pieces: one whole (o) and the pieces of it (side's elements at
	// idx): how alike, with how many pieces of the text; 0 if they are
	// not its pieces
	pieces := func(o alEl, side []alEl, idx []int) (float64, int) {
		if side[idx[0]].outline != 0 || side[idx[len(idx)-1]].outline != 0 || o.outline != 0 || o.heading {
			return 0, 0
		}
		total, c := 0, 0
		for _, x := range idx {
			if p := side[x]; p.outline == 0 {
				total, c = total+len(p.bag), c+1
			}
		}
		if c < 2 || 2*float64(min(total, len(o.bag))) < joinAt*float64(total+len(o.bag)) {
			return 0, 0
		}
		bags := make([][]int32, 0, c)
		for _, x := range idx {
			p := side[x]
			if p.outline != 0 {
				continue
			}
			if len(p.bag) == 0 || float64(common(p.bag, o.bag)) < pieceIn*float64(len(p.bag)) {
				return 0, 0
			}
			bags = append(bags, p.bag)
		}
		if d := dice(o.bag, union(bags...)); d >= joinAt {
			return d, c
		}
		return 0, 0
	}
	for a := 0; a <= n; a++ {
		pace.Yield()
		for b := 0; b <= m; b++ {
			at := a*w + b
			if a == 0 && b == 0 {
				continue
			}
			if a > 0 && (b == 0 || best[at-w] >= best[at-1]) {
				best[at], how[at] = best[at-w], 1
			} else {
				best[at], how[at] = best[at-1], 2
			}
			if a == 0 || b == 0 {
				continue
			}
			o, x := ao[del[a-1]], an[ins[b-1]]
			if (o.heading == x.heading || reading) && o.key == x.key { // the same but for form
				if best[at-w-1]+1 > best[at] {
					best[at], how[at] = best[at-w-1]+1, 4
				}
			} else if o.outline == x.outline && 2*float64(min(len(o.bag), len(x.bag))) >= pairAt*float64(len(o.bag)+len(x.bag)) {
				d := dice(o.bag, x.bag)
				if d >= pairAt && (o.heading == x.heading || reading && d >= headingAt) && best[at-w-1]+d > best[at] {
					best[at], how[at] = best[at-w-1]+d, 3
				}
			}
			for k := 2; reading && k <= maxJoin; k++ {
				if b >= k {
					if d, c := pieces(o, an, ins[b-k:b]); c > 0 && best[at-w-k]+d*float64(c) > best[at] {
						best[at], how[at] = best[at-w-k]+d*float64(c), int8(10+k)
					}
				}
				if a >= k {
					if d, c := pieces(x, ao, del[a-k:a]); c > 0 && best[at-k*w-1]+d*float64(c) > best[at] {
						best[at], how[at] = best[at-k*w-1]+d*float64(c), int8(20+k)
					}
				}
			}
		}
	}
	// back through it: the pairs, in reverse
	var pairs []idxRow
	for a, b := n, m; a > 0 || b > 0; {
		switch h := how[a*w+b]; {
		case h == 1:
			a--
		case h == 2:
			b--
		case h == 3 || h == 4:
			a, b = a-1, b-1
			pairs = append(pairs, idxRow{kind: Changed, i: a, j: b, ni: 1, nj: 1, form: h == 4})
		case h > 20:
			a, b = a-int(h-20), b-1
			pairs = append(pairs, idxRow{kind: Changed, i: a, j: b, ni: int(h - 20), nj: 1, form: true})
		default:
			a, b = a-1, b-int(h-10)
			pairs = append(pairs, idxRow{kind: Changed, i: a, j: b, ni: 1, nj: int(h - 10), form: true})
		}
	}
	for l, r := 0, len(pairs)-1; l < r; l, r = l+1, r-1 {
		pairs[l], pairs[r] = pairs[r], pairs[l]
	}
	return runRows(del, ins, pairs)
}

// runRows are a run's rows: its pairs (by their places in del and ins)
// in order, the removed and added between them, the removed first.
func runRows(del, ins []int, pairs []idxRow) []idxRow {
	var rows []idxRow
	dp, ip := 0, 0
	flush := func(dTo, iTo int) {
		for _, x := range del[dp:dTo] {
			rows = append(rows, idxRow{kind: Removed, i: x, j: -1, ni: 1})
		}
		for _, x := range ins[ip:iTo] {
			rows = append(rows, idxRow{kind: Added, i: -1, j: x, nj: 1})
		}
	}
	for _, p := range pairs {
		flush(p.i, p.j)
		rows = append(rows, idxRow{kind: Changed, i: del[p.i], j: ins[p.j], ni: p.ni, nj: p.nj, form: p.form})
		dp, ip = p.i+p.ni, p.j+p.nj
	}
	flush(len(del), len(ins))
	return rows
}

// cut is whole cut where its words go to each of parts in turn: the
// words both have in order go with their part, the others with the part
// of the word before them (the first part's, before any). Each piece
// keeps whole's own text, its spaces trimmed at the cuts.
func cut(whole string, parts []string) []string {
	ww := cutWords(whole)
	var pw []string
	var of []int // the part of each of pw
	for p, s := range parts {
		for _, x := range cutWords(norm(s)) {
			pw, of = append(pw, x.w), append(of, p)
		}
	}
	wk := make([]string, len(ww))
	for i, x := range ww {
		wk[i] = x.w
	}
	owner := make([]int, len(ww))
	i, j := 0, 0
	for _, op := range diff(wk, pw) {
		switch op {
		case Same:
			owner[i] = of[j]
			i, j = i+1, j+1
		case Removed:
			owner[i] = -1
			i++
		case Added:
			j++
		}
	}
	last := 0
	for i := range owner { // in order, never back
		if owner[i] < last {
			owner[i] = last
		}
		last = owner[i]
	}
	return piecesOf(whole, len(parts), ww, owner)
}

// cutWord is a word as cut finds it: lower case, with where it is.
type cutWord struct {
	w        string
	from, to int
}

// cutWords are a text's words, for cut.
func cutWords(s string) []cutWord {
	var ws []cutWord
	start := -1
	for i, r := range s + " " {
		in := unicode.IsLetter(r) || unicode.IsDigit(r)
		if in && start < 0 {
			start = i
		} else if !in && start >= 0 {
			ws = append(ws, cutWord{strings.ToLower(s[start:i]), start, i})
			start = -1
		}
	}
	return ws
}

// piecesOf cuts whole in n pieces by its words ww, each word's piece
// being owner's.
func piecesOf(whole string, n int, ww []cutWord, owner []int) []string {
	// a piece starts at its first word (the first piece at the start)
	starts := make([]int, n+1)
	for p := 1; p <= n; p++ {
		starts[p] = -1
	}
	starts[n] = len(whole)
	for i, p := range owner {
		if p > 0 && starts[p] < 0 {
			starts[p] = ww[i].from
		}
	}
	for p := n - 1; p > 0; p-- {
		if starts[p] < 0 { // no word of its own: empty, where the next starts
			starts[p] = starts[p+1]
		}
	}
	out := make([]string, n)
	for p := range n {
		out[p] = strings.TrimSpace(whole[starts[p]:starts[p+1]])
	}
	return out
}

// PairAlike pairs a run of removed texts (old) with the added (new) as
// Diff pairs them: in order, each pair alike (half their words or more),
// the pairing with the most words in common, wherever in the run they
// are. Each pair is old's index and new's.
func PairAlike(old, new []string) [][2]int {
	oe, ne := make([]Element, len(old)), make([]Element, len(new))
	for i, s := range old {
		oe[i] = Element{Text: s}
	}
	for i, s := range new {
		ne[i] = Element{Text: s}
	}
	ao, an := aligned(oe, ne)
	for i := range ao { // outline or not, as Alike reads them
		ao[i].outline = 0
	}
	for i := range an {
		an[i].outline = 0
	}
	del, ins := make([]int, len(old)), make([]int, len(new))
	for i := range del {
		del[i] = i
	}
	for i := range ins {
		ins[i] = i
	}
	var out [][2]int
	for _, r := range pairUp(ao, an, del, ins, false) {
		if r.kind == Changed {
			out = append(out, [2]int{r.i, r.j})
		}
	}
	return out
}
