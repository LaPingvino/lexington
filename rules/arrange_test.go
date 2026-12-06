package rules

import (
	"bytes"
	"slices"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/lexington/lex"
)

func TestArrange(t *testing.T) {
	set := Set{
		"action":  {Caps: true},
		"scene":   {Number: "%s/", Style: "u"},
		"speaker": {Align: "C"},
		"paren":   {Join: JoinAfter, Style: "i"},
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
	want := []string{"1/INT-CHAMBRE DE JEAN-JOUR", "JEAN ENTRE. [[a note]]", "25/INT-CHAMBRE JEAN-SOIR", "26/EXT-RUE-NUIT",
		"30/EXT-RUE-AUBE", "31/EXT-RUE-SOIR", "PIERRE", "Oui.", "(plus bas)", "Un accident."}
	if len(out) != len(want) {
		t.Fatalf("%d rows: %+v", len(out), out)
	}
	for i, w := range want {
		if out[i].Contents != w {
			t.Errorf("row %d: %q, want %q", i, out[i].Contents, w)
		}
	}
	// the first parenthetical on the name's line, not the one in the speech
	if j := out[6].Joined(); len(j) != 1 || j[0].Type != lex.TypeParen || j[0].Contents != "(baissant les yeux)" || out[6].Revision != "Blue" {
		t.Errorf("joined cue %+v", out[6])
	}
	if out[8].Continued != "" {
		t.Errorf("a parenthetical in the speech joined %+v", out[8])
	}
	if f := set.Flat(out); f[6].Contents != "PIERRE *(baissant les yeux)*" || f[6].Continued != "" {
		t.Errorf("flat %q", f[6].Contents)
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

// Same-line placement: the speech after the name, a transition at the
// right of the action (across the blank line), a heading's time; not in
// dual dialogue.
func TestArrangeJoins(t *testing.T) {
	set := Set{
		"speaker": {Left: 1.5, Postfix: ":"},
		"dialog":  {Left: 3, Join: JoinIndent},
		"trans":   {Join: JoinRight},
		"time":    {Join: JoinRight, Style: "b"},
	}
	in := lex.Screenplay{
		{Type: lex.TypeScene, Contents: "INT. HOUSE - NIGHT"},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeAction, Contents: "She waits."},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeTrans, Contents: "CUT TO:"},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeSpeaker, Contents: "ANNA"},
		{Type: lex.TypeDialog, Contents: "Hello."},
		{Type: lex.TypeDialog, Contents: "Again."},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeDualOpen},
		{Type: lex.TypeSpeaker, Contents: "BOB"},
		{Type: lex.TypeDialog, Contents: "Hi."},
		{Type: lex.TypeDualClose},
	}
	out := set.Arrange(in)
	types := ""
	for _, l := range out {
		types += string(l.Type) + "|"
	}
	if want := "scene|empty|action|empty|speaker|dialog|empty|dualspeaker_open|speaker|dialog|dualspeaker_close|"; types != want {
		t.Fatalf("rows %s\nwant %s", types, want)
	}
	if out[0].Contents != "INT. HOUSE" || out[0].Continued == "" || out[0].Joined()[0].Contents != "NIGHT" {
		t.Errorf("heading %+v", out[0])
	}
	if j := out[2].Joined(); len(j) != 1 || j[0].Type != lex.TypeTrans {
		t.Errorf("action %+v", out[2])
	}
	if j := out[4].Joined(); len(j) != 1 || j[0].Contents != "Hello." {
		t.Errorf("cue %+v", out[4])
	}
	if out[8].Continued != "" {
		t.Errorf("dual dialogue joined %+v", out[8])
	}
	if set.JoinsTo("dialog") != "speaker" || set.JoinsTo("speaker") != "" {
		t.Error("JoinsTo")
	}
}

// A format's same-line fields go through lexington.toml and back.
func TestJoinThroughTOML(t *testing.T) {
	conf := TOMLConf{Elements: map[string]Set{"mine": {
		"speaker": {Left: 1.5, Postfix: ":", Caps: true},
		"dialog":  {Left: 3, Join: JoinAfter, Separator: " ", To: "speaker", Spacing: 2},
		"time":    {Left: 1.5, Right: 1, Join: JoinRight},
		"scene":   {Left: 1.5, Number: "%s/", Pattern: "{n}. {io} {place} - {time}"},
	}}}
	var b bytes.Buffer
	if err := toml.NewEncoder(&b).Encode(conf); err != nil {
		t.Fatal(err)
	}
	back, err := Decode(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for k, f := range conf.Elements["mine"] {
		if got := back.Elements["mine"][k]; got != f {
			t.Errorf("%s: %+v, want %+v\n%s", k, got, f, b.String())
		}
	}
	if err := (Set{"action": {Join: "beside"}}).validateFormat("action", Format{Join: "beside"}); err == nil {
		t.Error("a join of no kind")
	}
}

// In a column of dual dialogue a row joins as its dual format says, else
// as its element's: the counts say how many rows each holds.
func TestJoinColumn(t *testing.T) {
	set := Set{
		"speaker":    {Left: 1.5},
		"paren":      {Join: JoinAfter, Style: "i"},
		"dialog":     {Left: 2.5},
		"dualparen":  {Left: 1.3},
		"dualdialog": {Left: 1.0},
	}
	rows := lex.Screenplay{{Type: lex.TypeSpeaker, Contents: "IVO"}, {Type: lex.TypeParen, Contents: "(low)"},
		{Type: lex.TypeDialog, Contents: "Hi."},
		{Type: lex.TypeParen, Contents: "(beat)"}, {Type: lex.TypeDialog, Contents: "Bye."}}
	out, counts := set.JoinColumn(rows)
	if len(out) != 4 || out[0].Continued == "" || out[0].Joined()[0].Contents != "(low)" ||
		counts[0] != 2 || counts[1] != 1 {
		t.Errorf("joined %+v %v", out, counts)
	}
	set["dualparen"] = Format{Left: 1.3, Join: JoinRight}
	if f := set.ColumnJoinFormat("paren"); f.Join != JoinRight || f.Left != 1.3 {
		t.Errorf("the dual format's own Join: %+v", f)
	}
	set["dialog"] = Format{Left: 2.5, Join: JoinAfter, Separator: ": "}
	if f := set.ColumnJoinFormat("dialog"); f.Join != JoinAfter || f.Separator != ": " || f.Left != 1.0 {
		t.Errorf("the element's Join in the column: %+v", f)
	}
	// (the speech joins the name, not its parenthetical)
	if got := set.JoinRows(rows); len(got) != 4 || got[0].Continued == "" {
		t.Errorf("JoinRows %+v", got)
	}
}

// A heading's time of day is the words after its last dash; its scene
// number and its notes stay the heading's.
func TestSplitTime(t *testing.T) {
	for _, c := range []struct{ in, head, time string }{
		{"INT. HOUSE - NIGHT", "INT. HOUSE", "NIGHT"},
		{"INT. HOUSE - NIGHT #12#", "INT. HOUSE #12#", "NIGHT"},
		{"EXT. YARD - DAY #3A# [[Blue]]", "EXT. YARD #3A# [[Blue]]", "DAY"},
		{"INT. HALL - LATER - CONTINUOUS", "INT. HALL - LATER", "CONTINUOUS"},
	} {
		head, time, ok := SplitTime(c.in)
		if !ok || head != c.head || time != c.time {
			t.Errorf("SplitTime(%q) = %q, %q, %v; want %q, %q", c.in, head, time, ok, c.head, c.time)
		}
	}
	if _, _, ok := SplitTime("INT. HOUSE #12#"); ok {
		t.Error("a heading without a time split")
	}
}

// A scene format's Pattern prints each heading by it, its slots filled
// from the heading as the script's language reads it; the old Number
// is read as one (continuité); a slot the heading lacks drops out.
func TestArrangePattern(t *testing.T) {
	in := lex.Screenplay{
		{Type: lex.TypeScene, Contents: "INT. KITCHEN - DAY #12#"},
		{Type: lex.TypeScene, Contents: "EXT. ROOF [[blue]]"},
		{Type: lex.TypeScene, Contents: "INT. HALL - NIGHT #14A#"},
		{Type: lex.TypeScene, Contents: "15. INT. HALL - LATER"},
	}
	heads := func(s Set, lang Language) []string {
		var out []string
		for _, l := range s.ArrangeIn(in, lang) {
			out = append(out, l.Contents)
		}
		return out
	}
	for _, c := range []struct {
		pattern string
		want    []string
	}{
		{"{n}. {io} {place} - {time}", []string{
			"12. INT. KITCHEN - DAY", "13. EXT. ROOF [[blue]]", "14A. INT. HALL - NIGHT", "15. INT. HALL - LATER"}},
		{"{n}. {io} {place}. {time}.", []string{
			"12. INT. KITCHEN. DAY.", "13. EXT. ROOF [[blue]]", "14A. INT. HALL. NIGHT.", "15. INT. HALL. LATER."}},
		{"{io} {place} - {time}", []string{
			"INT. KITCHEN - DAY #12#", "EXT. ROOF [[blue]]", "INT. HALL - NIGHT #14A#", "15. INT. HALL - LATER"}},
		{"{n}/{any}", []string{
			"12/INT. KITCHEN - DAY", "13/EXT. ROOF [[blue]]", "14A/INT. HALL - NIGHT", "15/15. INT. HALL - LATER"}},
	} {
		if got := heads(Set{"scene": {Pattern: c.pattern}}, Language{}); !slices.Equal(got, c.want) {
			t.Errorf("%s:\n%q\nwant %q", c.pattern, got, c.want)
		}
	}
	// Number is Pattern {n}…{any}: the same headings
	old, now := Set{"scene": {Number: "%s/", Caps: true}}, Set{"scene": {Pattern: "{n}/{any}", Caps: true}}
	if a, b := heads(old, Language{}), heads(now, Language{}); !slices.Equal(a, b) {
		t.Errorf("Number %q, Pattern %q", a, b)
	}
	if p := (Format{Number: "SC. %s: "}).ScenePattern(); p != "SC. {n}: {any}" {
		t.Errorf("Number as Pattern: %q", p)
	}
	if err := Default.validateFormat("scene", Format{Pattern: "no slots"}); err == nil {
		t.Error("a pattern without slots")
	}
}

// Heading parts are read by the script's language: a Korean heading's
// time in brackets and its number put aside; a Chinese one printed by a
// pattern; English's reading would take neither apart.
func TestArrangeInLanguage(t *testing.T) {
	c := DefaultConf()
	ko := lex.Screenplay{{Type: lex.TypeScene, Contents: "S#14. 거실 (밤)"}}
	set := Set{"time": {Join: JoinRight}, "n": {Join: JoinAfter}}
	got := set.ArrangeIn(ko, c.Language("ko"))[0]
	if j := got.Joined(); got.Contents != "S#. 거실" && got.Contents != "거실" || len(j) != 2 {
		t.Errorf("ko: %q %+v", got.Contents, j)
	} else if j[0].Type != "n" || j[0].Contents != "14" || j[1].Type != "time" || j[1].Contents != "밤" {
		t.Errorf("ko parts %+v", j)
	}
	if got := set.Arrange(ko)[0]; len(got.Joined()) != 0 {
		t.Errorf("read as English: %+v", got)
	}
	zh := lex.Screenplay{{Type: lex.TypeScene, Contents: "场景2 厨房 日 内"}}
	p := Set{"scene": {Pattern: "{n}. {io} {place} - {time}"}}
	if got := p.ArrangeIn(zh, c.Language("zh"))[0].Contents; got != "2. 内 厨房 - 日" {
		t.Errorf("zh: %q", got)
	}
	// the scene word put aside, at the right
	kitchen := lex.Screenplay{{Type: lex.TypeScene, Contents: "INT. KITCHEN - DAY #3#"}}
	en := Set{"io": {Join: JoinRight}}.Arrange(kitchen)[0]
	if j := en.Joined(); en.Contents != "KITCHEN - DAY #3#" || len(j) != 1 || j[0].Type != "io" ||
		j[0].Contents != "INT." {
		t.Errorf("io aside: %q %+v", en.Contents, j)
	}
}

// A heading printed by a pattern reads back as the script has it.
func TestUnprinted(t *testing.T) {
	en := Language{}
	for _, c := range []struct{ pattern, line, want string }{
		{"{n}. {io} {place}. {time}.", "12. INT. KITCHEN. DAY.", "INT. KITCHEN - DAY #12#"},
		{"{n}. {io} {place}. {time}.", "INT. CAR. MOVING. #4#", "INT. CAR - MOVING #4#"},
		{"{n}. {io} {place}. {time}.", "INT. ST. LOUIS HOTEL. NIGHT.", "INT. ST. LOUIS HOTEL - NIGHT"},
		{"{n}/{any}", "12/INT. KITCHEN - DAY", "INT. KITCHEN - DAY #12#"},
	} {
		if got, ok := en.Unprinted(c.line, c.pattern); !ok || got != c.want {
			t.Errorf("%s %q: %q %v, want %q", c.pattern, c.line, got, ok, c.want)
		}
	}
	if got, ok := en.Unprinted("She waits.", "{n}. {io} {place}. {time}."); ok {
		t.Errorf("no heading read: %q", got)
	}
}
