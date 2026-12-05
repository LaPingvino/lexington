package lex

import (
	"reflect"
	"testing"
)

func sp(name string) Line  { return Line{Type: TypeSpeaker, Contents: name} }
func pa(text string) Line  { return Line{Type: TypeParen, Contents: text} }
func dlg(text string) Line { return Line{Type: TypeDialog, Contents: text} }

// With DualNames, the name of two sides with the same name prints once:
// the extensions both have with it, those that differ above their
// columns; the opening parentheticals both have once, and those only one
// side has too, however many (with SideParen above its column); a translation's side
// has no name; two names stay as they are.
func TestPlanDualNames(t *testing.T) {
	tr := DualOptions{Names: true}
	for _, c := range []struct {
		left, right    []Line
		name           string
		common         []string
		labelL, labelR []string
	}{
		{[]Line{sp("BIZIMA"), pa("(IN ESPERANTO)"), dlg("Saluton.")}, []Line{sp("BIZIMA"), dlg("Hello.")},
			"BIZIMA", []string{"(IN ESPERANTO)"}, nil, nil},
		{[]Line{sp("MARIE (English)"), dlg("Hello.")}, []Line{sp("MARIE (Esperanto)"), dlg("Saluton.")},
			"MARIE", nil, []string{"(English)"}, []string{"(Esperanto)"}},
		{[]Line{sp("MARIE (V.O.)"), pa("(quietly)"), dlg("Hello.")},
			[]Line{sp("MARIE (V.O.)"), pa("(quietly)"), dlg("Saluton.")},
			"MARIE (V.O.)", []string{"(quietly)"}, nil, nil},
		{[]Line{sp("PAUL"), dlg("Bonan tagon.")}, []Line{sp("PAUL (SUBTITLE)"), dlg("Good day.")},
			"PAUL", nil, nil, nil},
		{[]Line{sp("PAUL"), dlg("Bonan tagon.")}, []Line{sp("NARRATOR (TRANSLATION)"), dlg("Good day.")},
			"PAUL", nil, nil, nil},
	} {
		p := PlanDual([2][]Line{c.left, c.right}, tr)
		if !p.Shared || p.Name != c.name || !reflect.DeepEqual(p.Common, c.common) ||
			!reflect.DeepEqual(texts(p.Labels[0]), c.labelL) || !reflect.DeepEqual(texts(p.Labels[1]), c.labelR) {
			t.Errorf("%s / %s: name %q, common %q, labels %q %q; want %q, %q, %q %q", c.left[0].Contents, c.right[0].Contents,
				p.Name, p.Common, texts(p.Labels[0]), texts(p.Labels[1]), c.name, c.common, c.labelL, c.labelR)
		}
	}
	side := DualOptions{Names: true, SideParen: true}
	if p := PlanDual([2][]Line{{sp("BIZIMA"), pa("(IN ESPERANTO)"), dlg("Saluton.")},
		{sp("BIZIMA"), dlg("Hello.")}}, side); len(p.Common) != 0 ||
		!reflect.DeepEqual(texts(p.Labels[0]), []string{"(IN ESPERANTO)"}) {
		t.Errorf("SideParen: common %q, labels %q %q; want the parenthetical over the left column",
			p.Common, texts(p.Labels[0]), texts(p.Labels[1]))
	}
	if p := PlanDual([2][]Line{{sp("BIZIMA"), pa("(IN ESPERANTO)"), pa("(softly)"), dlg("Saluton.")},
		{sp("BIZIMA"), dlg("Hello.")}}, tr); !reflect.DeepEqual(p.Common, []string{"(IN ESPERANTO)", "(softly)"}) ||
		len(p.Labels[0]) != 0 {
		t.Errorf("two parentheticals on one side: common %q, labels %q; want both in the middle",
			p.Common, texts(p.Labels[0]))
	}
	if p := PlanDual([2][]Line{{sp("BIZIMA"), pa("(IN ESPERANTO)"), dlg("Saluton.")},
		{sp("BIZIMA"), pa("(IN ENGLISH)"), dlg("Hello.")}}, tr); len(p.Common) != 0 ||
		!reflect.DeepEqual(texts(p.Labels[0]), []string{"(IN ESPERANTO)"}) ||
		!reflect.DeepEqual(texts(p.Labels[1]), []string{"(IN ENGLISH)"}) {
		t.Errorf("each side its own: common %q, labels %q %q; want each over its column",
			p.Common, texts(p.Labels[0]), texts(p.Labels[1]))
	}
	if p := PlanDual([2][]Line{{sp("ANNA"), dlg("Hi.")}, {sp("TOM"), dlg("Hello.")}}, tr); p.Shared ||
		len(p.Merged) > 0 {
		t.Errorf("two names printed with one: %+v", p)
	}
	if p := PlanDual([2][]Line{{sp("ANNA"), dlg("Hi.")}, {sp("ANNA"), dlg("Hallo.")}}, DualOptions{}); p.Shared ||
		len(p.Merged) > 0 {
		t.Errorf("without DualNames, a name printed once: %+v", p)
	}
}

// A parenthetical both sides have at the same place in the middle is
// merged as the setting says: never; only for the same name; always.
func TestPlanDualParenMerge(t *testing.T) {
	side := func(name, a, b string) []Line {
		return []Line{sp(name), dlg(a), pa("(beat)"), dlg(b)}
	}
	same := [2][]Line{side("MARIE", "Saluton.", "Ĝis."), side("MARIE", "Hello.", "Bye.")}
	two := [2][]Line{side("ANNA", "Hi.", "Bye."), side("TOM", "Hello.", "Ciao.")}
	uneven := [2][]Line{side("MARIE", "Saluton.", "Ĝis."), append(side("MARIE", "Hello.", "Bye."), dlg("Really."))}
	// the left column ends on its blank row, the script's last (right) not
	last := [2][]Line{append(side("MARIE", "Saluton.", "Ĝis."), Line{Type: TypeEmpty}), side("MARIE", "Hello.", "Bye.")}
	for _, c := range []struct {
		merge  ParenMerge
		cols   [2][]Line
		merged int
	}{
		{ParenMergeNever, same, 0}, {ParenMergeSpeaker, same, 1}, {ParenMergeAlways, same, 1},
		{ParenMergeSpeaker, two, 0}, {ParenMergeAlways, two, 1}, {ParenMergeAlways, uneven, 0},
		{ParenMergeSpeaker, last, 1},
	} {
		for _, names := range []bool{false, true} {
			p := PlanDual(c.cols, DualOptions{Names: names, ParenMerge: c.merge})
			if len(p.Merged) != c.merged {
				t.Errorf("%s, %s/%s, names %v: %d merged, want %d", c.merge, c.cols[0][0].Contents, c.cols[1][0].Contents, names,
					len(p.Merged), c.merged)
			}
			if len(p.Merged) == 1 && (len(p.Segs) != 2 || p.Merged[0] != "(beat)") {
				t.Errorf("%s: parts %+v", c.merge, p.Segs)
			}
		}
	}
}

// DualPrinted gives the rows the writers that print one row after
// another print: the name once before the columns, the parenthetical
// both have under it, the labels in their columns; a translation's side
// without its name; two names, or no DualNames, as they are.
func TestDualPrinted(t *testing.T) {
	open, next, end := Line{Type: TypeDualOpen}, Line{Type: TypeDualNext}, Line{Type: TypeDualClose}
	block := func(l, r []Line) Screenplay {
		s := Screenplay{{Type: TypeAction, Contents: "Before."}, open}
		s = append(append(s, l...), next)
		s = append(append(s, r...), end, Line{Type: TypeAction, Contents: "After."})
		return s
	}
	names := DualOptions{Names: true}
	row := func(l Line) string { return string(l.Type) + ":" + l.Contents }
	rows := func(s Screenplay) []string {
		var out []string
		for _, l := range s {
			out = append(out, row(l))
		}
		return out
	}
	for _, c := range []struct {
		name string
		in   Screenplay
		o    DualOptions
		want []string
	}{
		{"same name", block([]Line{sp("BIZIMA"), pa("(IN ESPERANTO)"), dlg("Saluton.")},
			[]Line{sp("BIZIMA ^"), pa("(in esperanto)"), dlg("Hello.")}), names,
			[]string{"action:Before.", "speaker:BIZIMA", "paren:(IN ESPERANTO)", "dualspeaker_open:", "dialog:Saluton.",
				"dualspeaker_next:",
				"dialog:Hello.", "dualspeaker_close:", "action:After."}},
		{"labels", block([]Line{sp("MARIE (English)"), dlg("Hello.")},
			[]Line{sp("MARIE (Esperanto) ^"), dlg("Saluton.")}), names,
			[]string{"action:Before.", "speaker:MARIE", "dualspeaker_open:", "paren:(English)", "dialog:Hello.",
				"dualspeaker_next:", "paren:(Esperanto)", "dialog:Saluton.", "dualspeaker_close:", "action:After."}},
		{"translation", block([]Line{sp("NARRATOR (TRANSLATION)"), dlg("Good day.")},
			[]Line{sp("PAUL ^"), dlg("Bonan tagon.")}), names,
			[]string{"action:Before.", "speaker:PAUL", "dualspeaker_open:", "dialog:Good day.", "dualspeaker_next:",
				"dialog:Bonan tagon.", "dualspeaker_close:", "action:After."}},
		{"merged", block([]Line{sp("ANNA"), dlg("Hi."), pa("(beat)"), dlg("Bye.")},
			[]Line{sp("TOM ^"), dlg("Hello."), pa("(beat)"), dlg("Ciao.")}),
			DualOptions{ParenMerge: ParenMergeAlways},
			[]string{"action:Before.", "dualspeaker_open:", "speaker:ANNA", "dialog:Hi.", "dualspeaker_next:",
				"speaker:TOM ^", "dialog:Hello.", "dualspeaker_close:", "paren:(beat)", "dualspeaker_open:", "dialog:Bye.",
				"dualspeaker_next:", "dialog:Ciao.",
				"dualspeaker_close:", "action:After."}},
	} {
		if got := rows(DualPrinted(c.in, c.o)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
	for _, c := range []struct {
		name string
		in   Screenplay
		o    DualOptions
	}{
		{"two names", block([]Line{sp("ANNA"), dlg("Hi.")}, []Line{sp("TOM ^"), dlg("Hello.")}), names},
		{"no DualNames", block([]Line{sp("ANNA"), dlg("Hi.")}, []Line{sp("ANNA ^"), dlg("Hallo.")}), DualOptions{}},
	} {
		if got := DualPrinted(c.in, c.o); !reflect.DeepEqual(rows(got), rows(c.in)) {
			t.Errorf("%s: changed to %q", c.name, rows(got))
		}
	}
	// the name keeps its cue's row (its revision), a parenthetical its own
	in := block([]Line{{Type: TypeSpeaker, Contents: "BIZIMA", Revision: "Blue"},
		{Type: TypeParen, Contents: "(softly)", Revision: "Pink"}, dlg("Saluton.")}, []Line{sp("BIZIMA ^"), dlg("Hello.")})
	if got := DualPrinted(in, names); got[1].Revision != "Blue" || got[2].Revision != "Pink" {
		t.Errorf("rows made lose their revisions: %+v", got[1:3])
	}
}
