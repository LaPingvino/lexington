// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package overlay

import (
	"strings"
	"unicode"
)

// word is a word of a text as compared (lower case, without the
// punctuation around it), with where it is.
type word struct {
	w       string
	at, end int
}

// wordsOf are a text's words (a word of punctuation only left out).
func wordsOf(s string) []word {
	var out []word
	start := -1
	add := func(end int) {
		w := strings.ToLower(strings.TrimFunc(s[start:end], func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }))
		if w != "" {
			out = append(out, word{w, start, end})
		}
	}
	for i, r := range s {
		if unicode.IsSpace(r) {
			if start >= 0 {
				add(i)
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		add(len(s))
	}
	return out
}

func sameWords(a, b []word) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].w != b[i].w {
			return false
		}
	}
	return true
}

// find is where needle's words are in hay, from from on (-1 none).
func find(hay, needle []word, from int) int {
	for s := max(from, 0); s+len(needle) <= len(hay); s++ {
		if sameWords(hay[s:s+len(needle)], needle) {
			return s
		}
	}
	return -1
}

// anchorLen is how many words a part's edge is found by.
const anchorLen = 4

// tailFragment tells whether part is base's end, from inside it (its
// other part on the page before): cut is where it starts in base. sure:
// its first words are the base's as they are; else the start is guessed
// from its length (its first words changed).
func tailFragment(part, base string) (cut int, ok, sure bool) {
	body, _ := withoutCue(part, base)
	pw, bw := wordsOf(body), wordsOf(base)
	if first, _, ok := strings.Cut(base, "\n"); ok && cueOf(first) != "" {
		bw = bw[len(wordsOf(first)):] // the speech's words, its cue aside
	}
	if len(pw) == 0 || len(pw) >= len(bw) || pw[0].w == bw[0].w {
		return 0, false, false // (as long, or from its start: the whole element)
	}
	m := min(anchorLen, len(pw))
	// its first words, where in base (but its start) the rest is most
	// like its own
	best, at := 0, -1
	for s := 1; s+m <= len(bw); s++ {
		if !sameWords(bw[s:s+m], pw[:m]) {
			continue
		}
		if c := commonWords(pw, bw[s:]); 2*c >= len(pw) && c > best {
			best, at = c, s
		}
	}
	if at >= 0 {
		return bw[at].at, true, true
	}
	// its last words are the base's last: its start changed
	if len(pw) >= 2 && sameWords(bw[len(bw)-m:], pw[len(pw)-m:]) {
		s := max(1, len(bw)-len(pw))
		return bw[s].at, true, false
	}
	return 0, false, false
}

// headFragment tells whether part is base's start, up to inside it (its
// other part on the page after): cut is where base goes on after it.
// sure: its last words are the base's as they are.
func headFragment(part, base string) (cut int, ok, sure bool) {
	pw, bw := wordsOf(part), wordsOf(base)
	if len(pw) == 0 || len(pw) >= len(bw) || pw[len(pw)-1].w == bw[len(bw)-1].w {
		return 0, false, false // (as long, or to its end: the whole element)
	}
	m := min(anchorLen, len(pw))
	best, at := 0, -1
	for s := 0; s+m < len(bw); s++ {
		if !sameWords(bw[s:s+m], pw[len(pw)-m:]) {
			continue
		}
		if c := commonWords(pw, bw[:s+m]); 2*c >= len(pw) && c > best {
			best, at = c, s
		}
	}
	if at >= 0 {
		return bw[at+m-1].end, true, true
	}
	if len(pw) >= 2 && sameWords(bw[:m], pw[:m]) {
		e := min(len(pw), len(bw)-1)
		return bw[e-1].end, true, false
	}
	return 0, false, false
}

// commonWords is how many words a and b have in common, in order.
func commonWords(a, b []word) int {
	return prefixLCS(a, b)[len(a)]
}
