// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package scriptdiff

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// bigScript is a synthetic script of n scenes, five paragraphs each, and
// a version of it with a change every few scenes: a word, a cut, an
// addition, a join.
func bigScript(n int) (version, now string) {
	words := strings.Fields("the harbour light rain boat waits letter Anna Bram door quay night morning" +
		" sea rope bell gull")
	var v, w strings.Builder
	for s := range n {
		head := fmt.Sprintf("INT. ROOM %d - NIGHT", s)
		act := fmt.Sprintf("%s %s and %s by the %s, scene %d.",
			words[s%17], words[(s*3)%17], words[(s*5)%17], words[(s*7)%17], s)
		cue := "ANNA"
		line := fmt.Sprintf("We wait for the %s, %d times.", words[(s*11)%17], s)
		act2 := fmt.Sprintf("She looks at the %s. It is %d past.", words[(s*13)%17], s)
		fmt.Fprintf(&v, "%s\n\n%s\n\n%s\n%s\n\n%s\n\n", head, act, cue, line, act2)
		switch s % 7 {
		case 1:
			act = strings.Replace(act, "scene", "the scene", 1)
		case 3:
			act2 = ""
		case 5:
			act += "\n\nA gull cries."
		}
		if s%11 == 4 {
			head = strings.ToLower(head)
		}
		fmt.Fprintf(&w, "%s\n\n%s\n\n%s\n%s\n\n", head, act, cue, line)
		if act2 != "" {
			fmt.Fprintf(&w, "%s\n\n", act2)
		}
	}
	return v.String(), w.String()
}

// DiffAt places every row: a new element in order, each once (its
// pieces sharing it), and an old one likewise.
func TestDiffAtPlaces(t *testing.T) {
	isHead := func(l string) bool { return strings.HasPrefix(l, "INT.") || strings.HasPrefix(l, "int.") }
	v, n := bigScript(60)
	old, new := Split(v, isHead), Split(n, isHead)
	rows, ats := DiffAt(old, new)
	if len(rows) != len(ats) {
		t.Fatalf("%d rows, %d places", len(rows), len(ats))
	}
	lastNew, lastOld := -1, -1
	for x, r := range rows {
		a := ats[x]
		if r.New != "" {
			if a.New < lastNew || a.New < 0 || !strings.Contains(new[a.New].Text, strings.TrimSpace(r.New)) {
				t.Fatalf("row %d %+v at new %d (after %d)", x, r, a.New, lastNew)
			}
			lastNew = a.New
		} else if a.New != -1 {
			t.Fatalf("row %d has no new text, at %d", x, a.New)
		}
		if r.Old != "" {
			if a.Old < lastOld || a.Old < 0 || !strings.Contains(old[a.Old].Text, strings.TrimSpace(r.Old)) {
				t.Fatalf("row %d %+v at old %d (after %d)", x, r, a.Old, lastOld)
			}
			lastOld = a.Old
		}
	}
	if lastNew != len(new)-1 || lastOld != len(old)-1 {
		t.Errorf("rows end at %d/%d of %d/%d", lastOld, lastNew, len(old), len(new))
	}
}

// A large script (2,000+ paragraphs) is compared well within a pause in
// typing: the step through the differences computes it in the background
// after each one.
func TestDiffLargeIsQuick(t *testing.T) {
	isHead := func(l string) bool { return strings.HasPrefix(l, "INT.") || strings.HasPrefix(l, "int.") }
	v, n := bigScript(520)
	old, new := Split(v, isHead), Split(n, isHead)
	if len(new) < 2000 {
		t.Fatalf("%d paragraphs", len(new))
	}
	start := time.Now()
	rows, _ := DiffAt(old, new)
	took := time.Since(start)
	changed := 0
	for _, r := range rows {
		if r.Kind != Same || r.Form {
			changed++
		}
	}
	t.Logf("%d paragraphs, %d rows, %d differences, %v", len(new), len(rows), changed, took)
	if changed < 200 {
		t.Errorf("only %d differences", changed)
	}
	if took > 2*time.Second {
		t.Errorf("compared in %v", took)
	}
}

func BenchmarkDiffLarge(b *testing.B) {
	isHead := func(l string) bool { return strings.HasPrefix(l, "INT.") }
	v, n := bigScript(520)
	old := Split(v, isHead)
	for b.Loop() {
		DiffAt(old, Split(n, isHead))
	}
}
