// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package textfrag

import (
	"slices"
	"unicode/utf8"
)

// Text is a text's words, indexed: to find a directive's words in it
// (Find), to find words that were edited a little (Nearest), and to
// write the shortest directive that names a stretch of it (Directive).
// A stretch is a Range of its words.
type Text struct {
	Text  string
	Words []string // as Words reads them
	// Spans are each word's place in Text, in bytes: from its first
	// rune to after its last.
	Spans [][2]int
	at    map[string][]int // each word's places, in order
}

// Range is a stretch of a Text: words From to To, To not included.
type Range struct{ From, To int }

// NewText indexes a text's words.
func NewText(text string) *Text {
	t := &Text{Text: text, at: map[string][]int{}}
	// ScanWords counts runes: their places in bytes, counted once
	runeAt, byteAt := 0, 0
	toByte := func(r int) int {
		for runeAt < r && byteAt < len(text) {
			_, n := utf8.DecodeRuneInString(text[byteAt:])
			byteAt += n
			runeAt++
		}
		return byteAt
	}
	ScanWords(text, func(w string, start, end int) {
		t.at[w] = append(t.at[w], len(t.Words))
		t.Words = append(t.Words, w)
		s := toByte(start)
		t.Spans = append(t.Spans, [2]int{s, toByte(end)})
	})
	return t
}

// Shown is the text of words [from, to) as written, from the first
// word's first letter to the last word's last.
func (t *Text) Shown(from, to int) string {
	if from >= to || from < 0 || to > len(t.Words) {
		return ""
	}
	return t.Text[t.Spans[from][0]:t.Spans[to-1][1]]
}

// runAt reports whether the text has run at word w.
func (t *Text) runAt(w int, run []string) bool {
	return w >= 0 && w+len(run) <= len(t.Words) && slices.Equal(t.Words[w:w+len(run)], run)
}

// Occurrences are the places run (words, as Words reads them) starts at,
// in order.
func (t *Text) Occurrences(run []string) []int {
	if len(run) == 0 {
		return nil
	}
	var out []int
	for _, w := range t.at[run[0]] {
		if t.runAt(w, run) {
			out = append(out, w)
		}
	}
	return out
}

// Find is where a directive names, in order: each place its start's
// words are at with its prefix's words just before, to the first end
// after it with its suffix's just after (to its start's last word
// without an end). As a browser finds it, word by word.
func (t *Text) Find(d Directive) []Range {
	pre, start, end, suf := Words(d.Prefix), Words(d.Start), Words(d.End), Words(d.Suffix)
	if len(start) == 0 {
		return nil
	}
	var out []Range
	for _, w := range t.Occurrences(start) {
		if len(pre) > 0 && !t.runAt(w-len(pre), pre) {
			continue
		}
		e := w + len(start)
		if len(end) == 0 {
			if len(suf) == 0 || t.runAt(e, suf) {
				out = append(out, Range{w, e})
			}
			continue
		}
		for _, q := range t.at[end[0]] {
			if q < e || !t.runAt(q, end) {
				continue
			}
			if len(suf) == 0 || t.runAt(q+len(end), suf) {
				out = append(out, Range{w, q + len(end)})
			}
			break // the first end after the start
		}
	}
	return out
}

// maxTerm is the most words Directive puts in a start or an end, and
// maxContext in a prefix or a suffix, before it gives up on making the
// directive unique.
const (
	maxTerm    = 6
	maxContext = 3
)

// Directive is the shortest directive that finds the range alone
// (Find: only it), written as the text has the words: the range's first
// words, its last ones as the end when it is longer, a few words before
// or after it as context when that is what tells it apart. unique is
// false when nothing does (the same words, and around them, elsewhere):
// the directive is then the first few and last few words and all the
// context there is, and finds the range among others.
func (t *Text) Directive(r Range) (d Directive, unique bool) {
	if r.From < 0 || r.To > len(t.Words) || r.From >= r.To {
		return Directive{}, false
	}
	before := func(k int) string { return t.Shown(max(0, r.From-k), r.From) }
	after := func(k int) string { return t.Shown(r.To, min(len(t.Words), r.To+k)) }
	contexts := [][2]string{{"", ""}}
	for k := 1; k <= maxContext && r.From-k >= 0; k++ {
		contexts = append(contexts, [2]string{before(k), ""})
	}
	for k := 1; k <= maxContext && r.To+k <= len(t.Words); k++ {
		contexts = append(contexts, [2]string{"", after(k)})
	}
	pre, suf := before(maxContext), after(maxContext)
	contexts = append(contexts, [2]string{pre, suf})
	for _, c := range contexts {
		if found, ok := t.shortest(r, c[0], c[1]); ok {
			return found, true
		}
	}
	n := r.To - r.From
	d = t.terms(r, min(n, 4), min(max(n-4, 0), 3))
	d.Prefix, d.Suffix = pre, suf
	return d, false
}

// terms is the directive of range r's first k words and last m (all of
// it as the start when they meet).
func (t *Text) terms(r Range, k, m int) Directive {
	if k+m >= r.To-r.From {
		return Directive{Start: t.Shown(r.From, r.To)}
	}
	return Directive{Start: t.Shown(r.From, r.From+k), End: t.Shown(r.To-m, r.To)}
}

// shortest is the directive with the fewest words that finds range r
// alone, with the context pre and suf: k of the start and m of the end,
// the fewest in all first.
func (t *Text) shortest(r Range, pre, suf string) (Directive, bool) {
	n := r.To - r.From
	for total := 1; total <= min(n, 2*maxTerm); total++ {
		for k := min(total, maxTerm); k >= 1; k-- {
			m := total - k
			if m > maxTerm || k+m < n && m == 0 || k+m > n {
				continue
			}
			d := t.terms(r, k, m)
			d.Prefix, d.Suffix = pre, suf
			if got := t.Find(d); len(got) == 1 && got[0] == r {
				return d, true
			}
		}
	}
	return Directive{}, false
}

// Near is a stretch of a text found for words that may differ from it:
// its range, and how many words were added, dropped or changed.
type Near struct {
	Range
	Distance int
}

// Nearest finds words in the text's words [from, to), edited: the
// stretches fewest words away (a word added, dropped or changed counts
// one), at most limit, in order. Stretches that overlap count once (the
// first). Nothing when none is within limit.
func (t *Text) Nearest(words []string, from, to, limit int) []Near {
	from, to = max(from, 0), min(to, len(t.Words))
	n := len(words)
	if n == 0 || from >= to {
		return nil
	}
	// cost[i]: the fewest edits from words[:i] to a stretch ending here;
	// begin[i]: where that stretch starts (semi-global: any start free)
	cost, begin := make([]int, n+1), make([]int, n+1)
	prevCost, prevBegin := make([]int, n+1), make([]int, n+1)
	for i := range prevCost {
		prevCost[i], prevBegin[i] = i, from
	}
	var found []Near
	best := limit + 1
	for j := from; j < to; j++ {
		cost[0], begin[0] = 0, j+1
		for i := 1; i <= n; i++ {
			c, b := prevCost[i-1], prevBegin[i-1] // words[i-1] as this word
			if words[i-1] != t.Words[j] {
				c++
			}
			if prevCost[i]+1 < c { // this word added
				c, b = prevCost[i]+1, prevBegin[i]
			}
			if cost[i-1]+1 < c { // words[i-1] dropped
				c, b = cost[i-1]+1, begin[i-1]
			}
			cost[i], begin[i] = c, b
		}
		if d := cost[n]; d <= limit && d <= best {
			nr := Near{Range{begin[n], j + 1}, d}
			if d < best {
				found, best = found[:0], d
			}
			if k := len(found); k > 0 && found[k-1].To > nr.From {
				// the same stretch, longer or shorter: the first kept
			} else {
				found = append(found, nr)
			}
		}
		cost, prevCost = prevCost, cost
		begin, prevBegin = prevBegin, begin
	}
	return found
}

// PrefixDistance is how many words a, edited, is from the nearest
// opening of b (b's first len(a) words, give or take): Levenshtein over
// words. Past limit it gives up and says limit+1. room, when not nil,
// is kept for its row from one call to the next. (Accolade's link
// matcher's, moved here.)
func PrefixDistance(a, b []string, limit int, room *[]int) int {
	if len(b) > len(a)+limit {
		b = b[:len(a)+limit]
	}
	// row[j]: the distance from a[:i] to b[:j]
	var row []int
	if room != nil && cap(*room) >= len(b)+1 {
		row = (*room)[:len(b)+1]
	} else {
		row = make([]int, len(b)+1)
		if room != nil {
			*room = row
		}
	}
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		prev := row[0]
		row[0] = i
		low := row[0]
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur := min(row[j]+1, row[j-1]+1, prev+cost)
			prev, row[j] = row[j], cur
			low = min(low, cur)
		}
		if low > limit {
			return limit + 1
		}
	}
	// an opening of b: any length, the rest of b does not count
	return min(slices.Min(row), limit+1)
}

// Distance is how many words a, edited, is from b, all of it: a word
// added, dropped or changed counts one.
func Distance(a, b []string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		prev := row[0]
		row[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur := min(row[j]+1, row[j-1]+1, prev+cost)
			prev, row[j] = row[j], cur
		}
	}
	return row[len(b)]
}
