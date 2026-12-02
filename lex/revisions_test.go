package lex

import (
	"strings"
	"testing"
	"time"
)

func TestRevisionNames(t *testing.T) {
	for n, want := range map[int]string{0: "White", 1: "Blue", 8: "Cherry", 9: "Second Blue", 16: "Second Cherry", 17: "Third Blue"} {
		if got := RevisionName(n); got != want {
			t.Errorf("%d: %q, want %q", n, got, want)
		}
		if RevisionIndex(want) != n {
			t.Errorf("index of %q", want)
		}
	}
	if RevisionColor("2nd Pink Rev.") != "Pink" || RevisionColor("Tan") != "Tan" || RevisionColor("2nd White") != "White" || RevisionColor("Puce") != "" {
		t.Error("colours")
	}
	s := RevisionSet{Name: "Blue", Date: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)}
	r := &Revisions{}
	if h := r.HeaderFor(s); h != "Blue Revision – 20/11/26" {
		t.Errorf("header %q", h)
	}
	r = &Revisions{Header: "{set} Rev. {date}", DateLayout: "01/02/06"}
	if h := r.HeaderFor(s); h != "Blue Rev. 11/20/26" {
		t.Errorf("header %q", h)
	}
	if h := r.HeaderFor(RevisionSet{Name: "Pink"}); h != "Pink Rev." {
		t.Errorf("undated %q", h)
	}
	if h := (&Revisions{Header: "-"}).HeaderFor(s); h != "" {
		t.Errorf("none: %q", h)
	}
}

// The orders in use, their next sets, and the names of one set alike.
func TestRevisionSequences(t *testing.T) {
	for key, want := range map[string]string{
		"wga":        "White Blue Pink Yellow Green Goldenrod Buff Salmon Cherry|Second Blue|Second Pink",
		"tan":        "White Blue Pink Yellow Green Goldenrod Buff Salmon Cherry Tan|Second Blue|Second Pink",
		"finaldraft": "White Blue Pink Yellow Green Goldenrod Buff Salmon Cherry Tan|2nd White|2nd Blue",
		"double":     "White Blue Pink Yellow Green Goldenrod Buff Salmon Cherry Tan|Double White|Double Blue",
		"ivory":      "White Blue Pink Yellow Green Goldenrod Buff Salmon Cherry Tan Ivory|Double White|Double Blue",
		"bbc":        "White Pink Blue Yellow Green Goldenrod Buff Salmon Cherry|Second Pink|Second Blue",
	} {
		q, ok := RevisionSequenceOf(key)
		if !ok {
			t.Fatalf("no %s", key)
		}
		n := len(q.Colors)
		var first []string
		for i := range n {
			first = append(first, q.Name(i))
		}
		if got := strings.Join(first, " ") + "|" + q.Name(n) + "|" + q.Name(n+1); got != want {
			t.Errorf("%s: %s, want %s", key, got, want)
		}
		for i := range 3 * n {
			if q.Index(q.Name(i)) != i {
				t.Errorf("%s: index of %q", key, q.Name(i))
			}
		}
	}
	if q, ok := RevisionSequenceOf(""); !ok || q.Key != "wga" {
		t.Error("the default is not the WGA's")
	}
	if _, ok := RevisionSequenceOf("puce"); ok {
		t.Error("an unknown order")
	}
	wga, _ := RevisionSequenceOf("wga")
	fd, _ := RevisionSequenceOf("finaldraft")
	bbcQ, _ := RevisionSequenceOf("bbc")
	for _, c := range []struct {
		q          RevisionSequence
		name, next string
	}{
		{wga, "", "Blue"}, {wga, "Blue Rev.", "Pink"}, {wga, "Cherry", "Second Blue"}, {wga, "Tan", "Second Blue"},
		{wga, "2nd Blue", "Second Pink"}, {wga, "Golden Rod", "Buff"}, {wga, "Red", "Second Blue"}, {wga, "2nd Tan", "Third Blue"},
		{bbcQ, "Tan", "Second Pink"},
		{fd, "Cherry", "Tan"}, {fd, "Tan", "2nd White"}, {fd, "Double White", "2nd Blue"}, {fd, "Ivory", "2nd White"},
	} {
		if got := c.q.After(c.name); got != c.next {
			t.Errorf("%s after %q: %q, want %q", c.q.Key, c.name, got, c.next)
		}
	}
	for a, b := range map[string]string{"2nd Blue": "Second Blue", "Double White": "2nd White", "Grey": "Gray",
		"Golden Rod": "Goldenrod", "GOLDEN-ROD": "goldenrod", "Red": "Cherry", "Third Pink": "Triple Pink"} {
		if RevisionKey(a) != RevisionKey(b) {
			t.Errorf("%q and %q: %q, %q", a, b, RevisionKey(a), RevisionKey(b))
		}
	}
	for name, c := range map[string]string{"Grey Revisions": "Gray", "Golden Rod Pages": "Goldenrod", "Red": "Cherry",
		"2nd Tan": "Tan", "Ivory": "Ivory"} {
		if got := RevisionColor(name); got != c {
			t.Errorf("colour of %q: %q, want %q", name, got, c)
		}
	}
	if RevisionName(9) != "Second Blue" || RevisionIndex("2nd Blue") != 9 || RevisionName(81) != "Blue 11" {
		t.Errorf("WGA: %q %d %q", RevisionName(9), RevisionIndex("2nd Blue"), RevisionName(81))
	}
}
