// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package timing

import (
	"encoding/json"
	"io"

	"github.com/LaPingvino/lexington/textfrag"
)

// Layer is a match kept beside the script, as Accolade keeps its timing:
// each entry with the script line it belongs to as a text fragment (as
// an adaptation link names its passage) and how it was found. The script
// is never touched; edited, its lines are found again by their
// fragments (Resolve).
type Layer struct {
	// Timing is the file the entries were read from, "" for none.
	Timing string `json:"timing,omitempty"`
	// Rate is the frame rate the timecodes are shown at, "" for none.
	Rate string `json:"rate,omitempty"`
	// SDH: the script's action lines were matched too; the fragments
	// are of the script's words with them (NewScript's action).
	SDH   bool   `json:"sdh,omitempty"`
	Links []Link `json:"links"`
}

// Link is an entry and where it is in the script.
type Link struct {
	Entry Entry `json:"entry"`
	// Fragment is its script words as a text directive (textfrag:
	// "text=Yes.,-Then we"); "" when it was not found.
	Fragment string  `json:"fragment,omitempty"`
	Quality  Quality `json:"quality"`
}

// Layer is the result as a layer to keep.
func (r *Result) Layer(timingFile, rate string) Layer {
	l := Layer{Timing: timingFile, Rate: rate, SDH: r.Script.Action, Links: make([]Link, len(r.Entries))}
	for i, e := range r.Entries {
		mt := r.Matches[i]
		lk := Link{Entry: e, Quality: mt.Quality}
		if mt.Found() {
			d, _ := r.Script.Directive(mt.Range)
			lk.Fragment = d.String(false)
		}
		l.Links[i] = lk
	}
	return l
}

// Write writes the layer as JSON.
func (l Layer) Write(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(l)
}

// ReadLayer reads a layer Write wrote.
func ReadLayer(r io.Reader) (Layer, error) {
	var l Layer
	err := json.NewDecoder(r).Decode(&l)
	return l, err
}

// Entries are the layer's entries.
func (l Layer) Entries() []Entry {
	out := make([]Entry, len(l.Links))
	for i, lk := range l.Links {
		out[i] = lk.Entry
	}
	return out
}

// Resolve finds the layer's links in a script, as it is now (made with
// the layer's SDH as its action: NewScript(s, l.SDH)): each
// fragment where it finds its words (the first after the link before
// when it finds them more than once); a link whose fragment no longer
// finds them, and one that had none, matched again as Align matches.
// An entry still found is exact if the script's words are its words,
// near if they changed.
func Resolve(l Layer, sc *Script) *Result {
	es := l.Entries()
	m := &matcher{sc: sc, es: es, ws: make([][]string, len(es)), used: make([]bool, len(sc.Words))}
	for i, e := range es {
		m.ws[i] = textfrag.Words(e.Text)
	}
	res := &Result{Script: sc, Entries: es, Matches: make([]Match, len(es))}
	found := make([]bool, len(es))
	cursor := 0
	for i, lk := range l.Links { // first the fragments
		if mt, ok := m.fragment(lk.Fragment, i, cursor); ok {
			res.Matches[i], found[i] = mt, true
			m.take(mt)
			cursor = mt.To
		}
	}
	// then the others, between the found ones
	cursor, back := 0, 0
	for i := range es {
		if found[i] {
			cursor, back = res.Matches[i].To, res.Matches[i].From
			continue
		}
		end := len(sc.Words)
		for j := i + 1; j < len(es); j++ {
			if found[j] {
				end = res.Matches[j].From
				break
			}
		}
		if end < cursor {
			end = min(len(sc.Words), cursor+window)
		}
		mt := m.search(i, cursor, back, end)
		m.take(mt)
		if mt.Found() {
			cursor = mt.To
		}
		res.Matches[i] = mt
	}
	m.whole(res.Matches)
	res.Cut = m.cut()
	return res
}

// fragment is where a link's fragment finds entry i's words: the first
// place after cursor no entry took, else the first.
func (m *matcher) fragment(frag string, i, cursor int) (Match, bool) {
	if frag == "" {
		return Match{}, false
	}
	d, err := textfrag.ParseDirective(trimText(frag))
	if err != nil {
		return Match{}, false
	}
	rs := m.sc.Find(d)
	if len(rs) == 0 {
		return Match{}, false
	}
	r := rs[0]
	for _, c := range rs {
		if c.From >= cursor && m.free(c) {
			r = c
			break
		}
	}
	mt := Match{Quality: Exact, Range: r}
	if dist := textfrag.Distance(m.ws[i], m.sc.Words[r.From:r.To]); dist > 0 {
		mt.Quality, mt.Distance = Near, dist
	}
	return mt, true
}

// trimText is a directive without its text= (as Link.Fragment has it).
func trimText(s string) string {
	if len(s) >= 5 && s[:5] == "text=" {
		return s[5:]
	}
	return s
}
