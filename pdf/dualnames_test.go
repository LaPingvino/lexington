package pdf

import (
	"reflect"
	"testing"

	"github.com/LaPingvino/lexington/lex"
)

func sp(name string) lex.Line  { return lex.Line{Type: lex.TypeSpeaker, Contents: name} }
func pa(text string) lex.Line  { return lex.Line{Type: lex.TypeParen, Contents: text} }
func dlg(text string) lex.Line { return lex.Line{Type: lex.TypeDialog, Contents: text} }
func texts(ls []lex.Line) []string {
	var out []string
	for _, l := range ls {
		out = append(out, l.Contents)
	}
	return out
}

// With DualNames, the name of two sides with the same name prints once:
// the extensions both have with it, those that differ above their
// columns; the opening parentheticals both have once, and those only one
// side has too, however many (with SideParen above its column); a translation's side
// has no name; two names stay as they are.
func TestPlanDualNames(t *testing.T) {
	tr := &Tree{dualNames: true}
	for _, c := range []struct {
		left, right    []lex.Line
		name           string
		common         []string
		labelL, labelR []string
	}{
		{[]lex.Line{sp("BIZIMA"), pa("(IN ESPERANTO)"), dlg("Saluton.")}, []lex.Line{sp("BIZIMA"), dlg("Hello.")},
			"BIZIMA", []string{"(IN ESPERANTO)"}, nil, nil},
		{[]lex.Line{sp("MARIE (English)"), dlg("Hello.")}, []lex.Line{sp("MARIE (Esperanto)"), dlg("Saluton.")},
			"MARIE", nil, []string{"(English)"}, []string{"(Esperanto)"}},
		{[]lex.Line{sp("MARIE (V.O.)"), pa("(quietly)"), dlg("Hello.")}, []lex.Line{sp("MARIE (V.O.)"), pa("(quietly)"), dlg("Saluton.")},
			"MARIE (V.O.)", []string{"(quietly)"}, nil, nil},
		{[]lex.Line{sp("PAUL"), dlg("Bonan tagon.")}, []lex.Line{sp("PAUL (SUBTITLE)"), dlg("Good day.")},
			"PAUL", nil, nil, nil},
		{[]lex.Line{sp("PAUL"), dlg("Bonan tagon.")}, []lex.Line{sp("NARRATOR (TRANSLATION)"), dlg("Good day.")},
			"PAUL", nil, nil, nil},
	} {
		p := tr.planDual([2][]lex.Line{c.left, c.right})
		if !p.shared || p.name != c.name || !reflect.DeepEqual(p.common, c.common) ||
			!reflect.DeepEqual(texts(p.labels[0]), c.labelL) || !reflect.DeepEqual(texts(p.labels[1]), c.labelR) {
			t.Errorf("%s / %s: name %q, common %q, labels %q %q; want %q, %q, %q %q", c.left[0].Contents, c.right[0].Contents,
				p.name, p.common, texts(p.labels[0]), texts(p.labels[1]), c.name, c.common, c.labelL, c.labelR)
		}
	}
	side := &Tree{dualNames: true, sideParen: true}
	if p := side.planDual([2][]lex.Line{{sp("BIZIMA"), pa("(IN ESPERANTO)"), dlg("Saluton.")},
		{sp("BIZIMA"), dlg("Hello.")}}); len(p.common) != 0 ||
		!reflect.DeepEqual(texts(p.labels[0]), []string{"(IN ESPERANTO)"}) {
		t.Errorf("SideParen: common %q, labels %q %q; want the parenthetical over the left column",
			p.common, texts(p.labels[0]), texts(p.labels[1]))
	}
	if p := tr.planDual([2][]lex.Line{{sp("BIZIMA"), pa("(IN ESPERANTO)"), pa("(softly)"), dlg("Saluton.")},
		{sp("BIZIMA"), dlg("Hello.")}}); !reflect.DeepEqual(p.common, []string{"(IN ESPERANTO)", "(softly)"}) ||
		len(p.labels[0]) != 0 {
		t.Errorf("two parentheticals on one side: common %q, labels %q; want both in the middle",
			p.common, texts(p.labels[0]))
	}
	if p := tr.planDual([2][]lex.Line{{sp("BIZIMA"), pa("(IN ESPERANTO)"), dlg("Saluton.")},
		{sp("BIZIMA"), pa("(IN ENGLISH)"), dlg("Hello.")}}); len(p.common) != 0 ||
		!reflect.DeepEqual(texts(p.labels[0]), []string{"(IN ESPERANTO)"}) ||
		!reflect.DeepEqual(texts(p.labels[1]), []string{"(IN ENGLISH)"}) {
		t.Errorf("each side its own: common %q, labels %q %q; want each over its column",
			p.common, texts(p.labels[0]), texts(p.labels[1]))
	}
	if p := tr.planDual([2][]lex.Line{{sp("ANNA"), dlg("Hi.")}, {sp("TOM"), dlg("Hello.")}}); p.shared ||
		len(p.merged) > 0 {
		t.Errorf("two names printed with one: %+v", p)
	}
	if p := (&Tree{}).planDual([2][]lex.Line{{sp("ANNA"), dlg("Hi.")}, {sp("ANNA"), dlg("Hallo.")}}); p.shared ||
		len(p.merged) > 0 {
		t.Errorf("without DualNames, a name printed once: %+v", p)
	}
}

// A parenthetical both sides have at the same place in the middle is
// merged as the setting says: never; only for the same name; always.
func TestPlanDualParenMerge(t *testing.T) {
	side := func(name, a, b string) []lex.Line {
		return []lex.Line{sp(name), dlg(a), pa("(beat)"), dlg(b)}
	}
	same := [2][]lex.Line{side("MARIE", "Saluton.", "Ĝis."), side("MARIE", "Hello.", "Bye.")}
	two := [2][]lex.Line{side("ANNA", "Hi.", "Bye."), side("TOM", "Hello.", "Ciao.")}
	uneven := [2][]lex.Line{side("MARIE", "Saluton.", "Ĝis."), append(side("MARIE", "Hello.", "Bye."), dlg("Really."))}
	for _, c := range []struct {
		merge  lex.ParenMerge
		cols   [2][]lex.Line
		merged int
	}{
		{lex.ParenMergeNever, same, 0}, {lex.ParenMergeSpeaker, same, 1}, {lex.ParenMergeAlways, same, 1},
		{lex.ParenMergeSpeaker, two, 0}, {lex.ParenMergeAlways, two, 1}, {lex.ParenMergeAlways, uneven, 0},
	} {
		for _, names := range []bool{false, true} {
			p := (&Tree{dualNames: names, parenMerge: c.merge}).planDual(c.cols)
			if len(p.merged) != c.merged {
				t.Errorf("%s, %s/%s, names %v: %d merged, want %d", c.merge, c.cols[0][0].Contents, c.cols[1][0].Contents, names,
					len(p.merged), c.merged)
			}
			if len(p.merged) == 1 && (len(p.segs) != 2 || p.merged[0] != "(beat)") {
				t.Errorf("%s: parts %+v", c.merge, p.segs)
			}
		}
	}
}
