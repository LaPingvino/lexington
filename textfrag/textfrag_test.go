// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package textfrag

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// The grammar: what is written reads back the same, encoded or plain.
func TestDirectiveRoundTrip(t *testing.T) {
	for _, d := range []Directive{
		{Start: "She opened the door"},
		{Start: "She opened the door", End: "stepped out"},
		{Prefix: "said Anna.", Start: "Yes.", Suffix: "She left"},
		{Prefix: "a", Start: "b", End: "c", Suffix: "d"},
		{Start: "well-known, 100% & more", End: "the end -- or not"},
		{Start: "[[nested]] notes", End: "مِصر"},
	} {
		for _, href := range []bool{false, true} {
			s := FragmentString("", []Directive{d}, href)
			_, dirs, err := ParseFragment(s)
			if err != nil || len(dirs) != 1 || dirs[0] != d {
				t.Errorf("%+v (href %v) as %q read back %+v %v", d, href, s, dirs, err)
			}
			if !href && (strings.Contains(s, "%20") || strings.Contains(s, "]]")) {
				t.Errorf("not readable: %q", s)
			}
		}
	}
	// readable: only , & % [ ] encoded, and a dash at a term's edges (where
	// it would read as the prefix's or suffix's mark), not inside a word
	if got := EncodeTerm("a-b, c & 5% [x]"); got != "a-b%2C c %26 5%25 %5Bx%5D" {
		t.Errorf("encoded %q", got)
	}
	for in, want := range map[string]string{
		"the timber-yard": "the timber-yard", "-yard": "%2Dyard", "timber-": "timber%2D",
		" - a dash - ": " %2D a dash %2D ", "-": "%2D", "a--": "a-%2D",
	} {
		if got := EncodeTerm(in); got != want {
			t.Errorf("encoded %q as %q, want %q", in, got, want)
		}
	}
	// the edges' dashes read back as text; an old link's %2D inside a word too
	for _, d := range []Directive{{Prefix: "timber-", Start: "-yard", End: "a - b-", Suffix: "-x"}} {
		s := FragmentString("", []Directive{d}, false)
		if _, dirs, err := ParseFragment(s); err != nil || len(dirs) != 1 || dirs[0] != d {
			t.Errorf("%+v as %q read back %+v %v", d, s, dirs, err)
		}
	}
	_, dirs, err := ParseFragment("#:~:text=the timber%2Dyard")
	if err != nil || len(dirs) != 1 || dirs[0].Start != "the timber-yard" {
		t.Errorf("old %%2D: %+v", dirs)
	}
	if got := EncodeTermHref("a b,é"); got != "a%20b%2C%C3%A9" {
		t.Errorf("href %q", got)
	}
	// the spec's own: an Arabic word, percent-encoded as UTF-8
	if got := DecodeTerm("%D9%85%D8%B5%D8%B1"); got != "مصر" {
		t.Errorf("decoded %q", got)
	}
	// a stray % stays; bytes that are no UTF-8 too
	if DecodeTerm("100% sure") != "100% sure" || DecodeTerm("%FF%FE") != "%FF%FE" || DecodeTerm("%4") != "%4" {
		t.Error("a stray % changed")
	}
	// several text= joined by &, a file in front
	file, dirs, err := ParseFragment("story.md#:~:text=one,two&text=three-,four&text=five,-six")
	if file != "story.md" || err != nil || !slices.Equal(dirs, []Directive{{Start: "one", End: "two"},
		{Prefix: "three", Start: "four"}, {Start: "five", Suffix: "six"}}) {
		t.Errorf("several: %q %+v %v", file, dirs, err)
	}
	if s := FragmentString("story.md", dirs, false); s != "story.md#:~:text=one,two&text=three-,four&text=five,-six" {
		t.Errorf("written %q", s)
	}
	// plain: spaces kept or encoded, a & in the text, a dash inside a word
	_, dirs, err = ParseFragment("#:~:text=Tom & Jerry ran,away")
	if err != nil || len(dirs) != 1 || dirs[0] != (Directive{Start: "Tom & Jerry ran", End: "away"}) {
		t.Errorf("a plain &: %+v", dirs)
	}
	_, dirs, err = ParseFragment("#:~:text=a%20well-known%20tale")
	if err != nil || len(dirs) != 1 || dirs[0].Start != "a well-known tale" {
		t.Errorf("a plain dash: %+v", dirs)
	}
}

// The spec's "parse a text directive", its cases.
func TestParseDirective(t *testing.T) {
	for v, want := range map[string]Directive{
		"prefix-,foo,bar": {Prefix: "prefix", Start: "foo", End: "bar"},
		"foo,-bar":        {Start: "foo", Suffix: "bar"},
		"an%20example":    {Start: "an example"},
		"a-,b,c,-d":       {Prefix: "a", Start: "b", End: "c", Suffix: "d"},
		"this%20is-,an%20example,-text%20fragment": {Prefix: "this is", Start: "an example", Suffix: "text fragment"},
	} {
		if d, err := ParseDirective(v); err != nil || d != want {
			t.Errorf("%q: %+v %v", v, d, err)
		}
	}
	for _, v := range []string{"", "-foo,bar", "foo,", "a-,-b", "a,b,c", "a-,b,c,d,-e", "a-", "-a", "a,-"} {
		d, err := ParseDirective(v)
		var se *SyntaxError
		if !errors.As(err, &se) {
			t.Errorf("%q read as %+v", v, d)
		}
	}
	// other directives: ignored; none at all: a problem
	for _, f := range []string{"#:~:other=x&text=foo", "#:~:text=foo&other=x"} {
		if _, dirs, err := ParseFragment(f); err != nil || len(dirs) != 1 || dirs[0].Start != "foo" {
			t.Errorf("unknown directive in %q: %+v %v", f, dirs, err)
		}
	}
	var se *SyntaxError
	if _, _, err := ParseFragment("#:~:nothing"); !errors.As(err, &se) || se.Problem != NoText {
		t.Errorf("no text=: %v", err)
	}
	if _, _, err := ParseFragment("text=foo"); !errors.As(err, &se) || se.Problem != NoFragment {
		t.Errorf("no #:~:: %v", err)
	}
}

// Words: case, quotes, emphasis and punctuation aside.
func TestWords(t *testing.T) {
	if got := Words("Don’t *stop*, Anna... the timber-yard"); !slices.Equal(got,
		[]string{"dont", "stop", "anna", "the", "timber", "yard"}) {
		t.Errorf("words %q", got)
	}
	var places [][2]int
	ScanWords("ab  cd", func(_ string, s, e int) { places = append(places, [2]int{s, e}) })
	if !slices.Equal(places, [][2]int{{0, 2}, {4, 6}}) {
		t.Errorf("places %v", places)
	}
}

func TestTextDirective(t *testing.T) {
	tx := NewText("Is it on? Yes. Then go. Are you sure? Yes. I never trusted him. Yes.")
	yes := tx.Occurrences([]string{"yes"})
	if len(yes) != 3 {
		t.Fatalf("yes at %v", yes)
	}
	for _, w := range yes {
		r := Range{w, w + 1}
		d, unique := tx.Directive(r)
		if !unique {
			t.Errorf("Yes at %d: not unique: %+v", w, d)
		}
		if got := tx.Find(d); len(got) != 1 || got[0] != r {
			t.Errorf("Yes at %d: %s finds %v", w, d.String(false), got)
		}
	}
	r := Range{yes[0] + 1, yes[1]} // Then go. Are you sure?
	d, unique := tx.Directive(r)
	if !unique || d.Start != "Then" || d.End != "" && tx.Find(d)[0] != r {
		t.Errorf("range: %s %v", d.String(false), unique)
	}
	if tx.Shown(r.From, r.To) != "Then go. Are you sure" {
		t.Errorf("shown: %q", tx.Shown(r.From, r.To))
	}
}

func TestNearest(t *testing.T) {
	tx := NewText("The boat is not coming tonight. The harbour master closed the port at six. Yes.")
	got := tx.Nearest(Words("The harbour master closed the harbour at six"), 0, len(tx.Words), 2)
	if len(got) != 1 || got[0].Distance != 1 ||
		tx.Shown(got[0].From, got[0].To) != "The harbour master closed the port at six" {
		t.Errorf("near: %+v", got)
	}
	if got := tx.Nearest(Words("something else entirely here"), 0, len(tx.Words), 1); got != nil {
		t.Errorf("nothing near: %+v", got)
	}
	if d := Distance(Words("a b c d"), Words("a x c d e")); d != 2 {
		t.Errorf("distance %d", d)
	}
	if d := PrefixDistance(Words("a b c"), Words("a b x d e f"), 1, nil); d != 1 {
		t.Errorf("prefix distance %d", d)
	}
}
