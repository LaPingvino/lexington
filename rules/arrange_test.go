package rules

import (
	"testing"

	"github.com/LaPingvino/lexington/lex"
)

func TestArrange(t *testing.T) {
	set := Set{
		"action":  {Caps: true},
		"scene":   {Number: "%s/", Style: "u"},
		"speaker": {Align: "C"},
		"paren":   {Beside: true, Style: "i"},
		"dialog":  {Align: "C"},
	}
	in := lex.Screenplay{
		{Type: lex.TypeScene, Contents: "INT-CHAMBRE DE JEAN-JOUR"},
		{Type: lex.TypeAction, Contents: "Jean entre. [[a note]]"},
		{Type: lex.TypeScene, Contents: "INT-CHAMBRE JEAN-SOIR #25#"},
		{Type: lex.TypeScene, Contents: "EXT-RUE-NUIT"},
		{Type: lex.TypeScene, Contents: "30/EXT-RUE-AUBE"},
		{Type: lex.TypeScene, Contents: "EXT-RUE-SOIR"},
		{Type: lex.TypeSpeaker, Contents: "PIERRE"},
		{Type: lex.TypeParen, Contents: "(baissant les yeux)", Revision: "Blue"},
		{Type: lex.TypeDialog, Contents: "Oui."},
		{Type: lex.TypeParen, Contents: "(plus bas)"},
		{Type: lex.TypeDialog, Contents: "Un accident."},
	}
	out := set.Arrange(in)
	want := []string{"1/INT-CHAMBRE DE JEAN-JOUR", "JEAN ENTRE. [[a note]]", "25/INT-CHAMBRE JEAN-SOIR", "26/EXT-RUE-NUIT", "30/EXT-RUE-AUBE", "31/EXT-RUE-SOIR",
		"PIERRE *(baissant les yeux)*", "Oui.", "(plus bas)", "Un accident."}
	if len(out) != len(want) {
		t.Fatalf("%d rows: %+v", len(out), out)
	}
	for i, w := range want {
		if out[i].Contents != w {
			t.Errorf("row %d: %q, want %q", i, out[i].Contents, w)
		}
	}
	if out[6].Cue != "PIERRE" || out[6].Revision != "Blue" {
		t.Errorf("joined cue %+v", out[6])
	}
	if in[0].Contents != "INT-CHAMBRE DE JEAN-JOUR" {
		t.Error("the script changed")
	}
	if got := Default.Arrange(in); len(got) != len(in) || got[1].Contents != in[1].Contents {
		t.Error("the screenplay arranges")
	}
	if Styled("x", "bu") != "_**x**_" || Styled("x", "") != "x" || Styled("x", "bi") != "***x***" {
		t.Error("Styled")
	}
}
