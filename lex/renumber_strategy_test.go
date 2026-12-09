package lex

import (
	"errors"
	"strings"
	"testing"
)

func TestPlanRenumber(t *testing.T) {
	scenes := scenesOf("1 1A 3 O4 O5 6 6A 9")
	plan := func(s RenumberStrategy, at RenumberAt) string {
		p := PlanRenumber(scenes, s, at, NumberAfter)
		var out []string
		for i, n := range p.Numbers {
			switch {
			case p.Drop[i]:
				out = append(out, "x")
			case p.Free[i]:
				out = append(out, n+"*")
			default:
				out = append(out, n)
			}
		}
		return strings.Join(out, " ")
	}
	for _, c := range []struct {
		s    RenumberStrategy
		at   RenumberAt
		want string
	}{
		{RenumberStrategy{}, RenumberAt{}, "1* 2* 3* x x 4* 5* 6*"},
		// the OMITTED ones in scope, though kept
		{RenumberStrategy{List: ListKeep, Numbers: "9, 12", Omitted: OmittedKeep}, RenumberAt{},
			"1* 2* 3* 4* 5* 6* 7* 9"},
		{RenumberStrategy{List: ListOnly, Numbers: "6A"}, RenumberAt{}, "1 1A 3 4 5 6 7* 9"},
		{RenumberStrategy{Scope: RenumberSelected, Omitted: OmittedKeep}, RenumberAt{SelFrom: 5, SelTo: 6},
			"1 1A 3 4 5 6* 7* 9"},
		{RenumberStrategy{Scope: RenumberOnward, KeepLetters: true, Omitted: OmittedPrintRuns}, RenumberAt{Cursor: 5},
			"1 1A 3 4 5 6* 6A* 7*"},
	} {
		if got := plan(c.s, c.at); got != c.want {
			t.Errorf("%+v: %q, want %q", c.s, got, c.want)
		}
	}
	if !(RenumberStrategy{Scope: RenumberRange, From: 4, To: 2}).Backwards(len(scenes)) {
		t.Error("4 to 2 is not backwards")
	}
	if errs := (RenumberStrategy{List: ListKeep, Numbers: "1-99"}).ListErrors([]string{"1", "2"}); len(errs) != 1 {
		t.Errorf("1-99: %v", errs)
	}
}

func TestUnlockAndHandNumbers(t *testing.T) {
	scenes := scenesOf("1 1A 3 O4 PROLOGUE")
	p := UnlockPlan(scenes, map[string]bool{"3": true})
	if got := strings.Join(p.Numbers, ","); got != ",,3,,PROLOGUE" || !p.Drop[3] || p.Drop[0] {
		t.Errorf("unlock: %q %v", got, p.Drop)
	}
	if got := HandNumbers(scenes); got != "1, 1A, 3, PROLOGUE" {
		t.Errorf("hand numbers: %q", got)
	}
	if got := HandNumbers(nil); got != "none" {
		t.Errorf("no hand numbers: %q", got)
	}
	q := PlanRenumber(scenes, RenumberStrategy{List: ListKeep, Numbers: "3"}, RenumberAt{}, NumberAfter)
	if got := HandNumbersAfter(scenes, q, ParseHandNumbers("1A, 3")); got != "3" {
		t.Errorf("hand numbers after: %q", got)
	}
}

func TestSentKeepList(t *testing.T) {
	for _, c := range []struct{ sent, now, want string }{
		{"1 2 3 4 5", "1 2 3 4 5", "1-5"},
		{"1 2 3 4 5 6 7 8 9", "1 2 3 4 4A 5 6 7 8 9", "1-4, 5-9"},
		{"1 2 3", "1 3", "1-3, 2"},
		{"I-1-A I-2-A", "I-1-A I-2-A", "I-1-A – I-2-A"},
	} {
		if got := SentKeepList(strings.Fields(c.sent), strings.Fields(c.now)); got != c.want {
			t.Errorf("sent %q now %q: %q, want %q", c.sent, c.now, got, c.want)
		}
	}
}

func TestParseRenumberWords(t *testing.T) {
	c, err := ParseRenumberWords("only 2 12A letters omitted runs from 3 to 9")
	if err != nil || c.Strategy.List != ListOnly || c.Strategy.Numbers != "2 12A" || !c.Strategy.KeepLetters ||
		c.Strategy.Omitted != OmittedPrintRuns || c.FromScene != "3" || c.ToScene != "9" {
		t.Errorf("%+v %v", c, err)
	}
	for in, want := range map[string]RenumberWordProblem{
		"keep 1 only 2":  WordTwice,
		"keep":           WordWantsNumbers,
		"from":           WordWantsValue,
		"omitted gone":   WordOmittedValue,
		"shuffle please": WordUnknown,
	} {
		_, err := ParseRenumberWords(in)
		var we *RenumberWordError
		if !errors.As(err, &we) || we.Problem != want {
			t.Errorf("%q: %v", in, err)
		}
	}
}

func TestPageLockRenamed(t *testing.T) {
	l := PageLock{Pages: []LockedPage{
		{Label: "1", Scene: "1"}, {Label: "2", Scene: "4", Nth: 2}, {Label: "3", Scene: "9"}}}
	got, changed := l.Renamed(map[string]string{"1": "1", "4": "", "9": "6"})
	if !changed || got.Pages[1].Scene != "" || got.Pages[1].Nth != 0 || got.Pages[2].Scene != "6" ||
		l.Pages[2].Scene != "9" {
		t.Errorf("%v %+v", changed, got.Pages)
	}
}
