package fdr

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// formatScript is a short script with a transition and an act.
var formatScript = lex.Screenplay{
	{Type: lex.TypeScene, Contents: "INT. HOUSE - NIGHT"}, {Type: lex.TypeEmpty},
	{Type: lex.TypeAction, Contents: "She waits by the door."}, {Type: lex.TypeEmpty},
	{Type: lex.TypeSpeaker, Contents: "ANNA"}, {Type: lex.TypeParen, Contents: "(softly)"},
	{Type: lex.TypeDialog, Contents: "He is late. *Again.*"}, {Type: lex.TypeEmpty},
	{Type: lex.TypeTrans, Contents: "CUT TO:"}, {Type: lex.TypeEmpty},
}

func writeFDR(t *testing.T, set rules.Set, s lex.Screenplay) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := (&FDRWriter{Elements: set}).Write(&b, s); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// A format that underlines transitions goes into the file's element
// definitions (and the runs, as Final Draft keeps them); read back, the
// transition has no underscores and the format underlines it.
func TestUnderlinedTransitions(t *testing.T) {
	set := rules.Set{}
	for k, f := range rules.Default {
		set[k] = f
	}
	tr := set["trans"]
	tr.Style = "u"
	set["trans"] = tr
	data := writeFDR(t, set, formatScript)
	f, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if st := f.Styles[7]; !st.Underline || !st.Caps {
		t.Errorf("the transition's definition %+v", st)
	}
	var trans *Paragraph
	for i, p := range f.Script.Paragraphs {
		if p.Element == 7 {
			trans = &f.Script.Paragraphs[i]
		}
	}
	if trans == nil || len(trans.Runs) == 0 || !trans.Runs[0].Underline {
		t.Fatalf("the transition's runs %+v", trans)
	}
	s, err := Parse(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range s {
		if l.Type == lex.TypeTrans {
			found = true
			if l.Contents != "CUT TO:" {
				t.Errorf("transition read as %q", l.Contents)
			}
		}
		if l.Type == lex.TypeDialog && l.Contents != "He is late. *Again.*" {
			t.Errorf("dialogue read as %q", l.Contents) // what differs from its element stays
		}
	}
	if !found {
		t.Error("no transition")
	}
	p, err := ParseFormat(bytes.NewReader(data), "Underlined.fdr")
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Elements.Get("trans"); !strings.Contains(got.Style, "u") {
		t.Errorf("the format's transition %+v", got)
	}
	if p.Name != "From Underlined.fdr" || p.Key != "from-underlined" || p.Nearest == "" {
		t.Errorf("format %q %q nearest %q", p.Name, p.Key, p.Nearest)
	}
	// written again with that format: underlined again
	again, err := Decode(writeFDR(t, p.Elements, s))
	if err != nil {
		t.Fatal(err)
	}
	if !again.Styles[7].Underline {
		t.Error("written again: the transition not underlined")
	}
}

// The presets made from Final Draft 7's templates go through an .fdr's
// element definitions and come back as themselves (but for the font,
// which the writer leaves Final Draft's Courier).
func TestTemplateFormatsRoundTrip(t *testing.T) {
	for _, key := range []string{"sitcom", "animation", "daytime", "tv-drama", "screenplay-uk", "uk-drama", "uk-serial"} {
		want, ok := rules.GetPreset(key)
		if !ok {
			t.Fatalf("no %s", key)
		}
		data := writeFDR(t, want.Elements, formatScript)
		got, err := ParseFormat(bytes.NewReader(data), key+".fdr")
		if err != nil {
			t.Fatal(err)
		}
		courier := func(s rules.Set) rules.Set {
			out := rules.Set{}
			for k, f := range s {
				f.Font = ""
				out[k] = f
			}
			return out
		}
		if d := rules.Distance(courier(got.Elements), courier(want.Elements)); d > 0.1 {
			t.Errorf("%s: read back %.2f away", key, d)
			for _, k := range []string{"scene", "action", "speaker", "paren", "dialog", "trans", "center"} {
				if g, w := got.Elements.Get(k), want.Elements.Get(k); g != w {
					t.Logf("  %s: %+v\n     want %+v", k, g, w)
				}
			}
		}
	}
}

// Final Draft 7's own templates (FDR_TEMPLATES, a folder of them; they
// are not in the repository) come in as formats near the preset their
// layout model has (docs/formats.md).
func TestTemplatesNearestPreset(t *testing.T) {
	dir := os.Getenv("FDR_TEMPLATES")
	if dir == "" {
		t.Skip("FDR_TEMPLATES not set")
	}
	for name, want := range map[string]string{
		"Screenplay.fdt": "default", "Half-Hour Sitcom.fdt": "sitcom", "Holby City (UK).fdt": "uk-drama",
		"Days of our Lives.fdt": "daytime", "BBC Screenplay.fdt": "screenplay-uk", "One-Hour TV Drama.fdt": "tv-drama",
		"Emmerdale (UK).fdt": "uk-serial", "Family Guy.fdt": "animation",
	} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		p, err := ParseFormat(bytes.NewReader(data), name)
		if err != nil {
			t.Fatal(err)
		}
		if p.Nearest != want {
			_, d := rules.NearestPreset(p.Elements, rules.Presets())
			wp, _ := rules.GetPreset(want)
			t.Errorf("%s: nearest %s (%.2f), want %s (%.2f)", name, p.Nearest, d, want, rules.Distance(p.Elements, wp.Elements))
		}
	}
}

// Final Draft 7's template with underlined headings and transitions
// (FDR_TEMPLATES): none of the underlining in the script's text, all of
// it in its format.
func TestTemplateUnderlinedElements(t *testing.T) {
	dir := os.Getenv("FDR_TEMPLATES")
	if dir == "" {
		t.Skip("FDR_TEMPLATES not set")
	}
	data, err := os.ReadFile(filepath.Join(dir, "Arrested Development.fdt"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := Parse(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range s {
		if (l.Type == lex.TypeTrans || l.Type == lex.TypeScene) && strings.Contains(l.Contents, "_") {
			t.Errorf("%s %q: underscores", l.Type, l.Contents)
		}
	}
	p, err := ParseFormat(bytes.NewReader(data), "Arrested Development.fdt")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"scene", "trans", "center"} {
		if f := p.Elements[k]; !strings.Contains(f.Style, "u") || !f.Caps {
			t.Errorf("%s: %+v", k, f)
		}
	}
}

// A format's alignment goes into the paragraphs too: a transition at the
// left (the British screenplay's) is a left-aligned paragraph, not Final
// Draft's right-aligned one.
func TestFormatAlignmentInParagraphs(t *testing.T) {
	p, _ := rules.GetPreset("screenplay-uk")
	f, err := Decode(writeFDR(t, p.Elements, formatScript))
	if err != nil {
		t.Fatal(err)
	}
	for _, para := range f.Script.Paragraphs {
		if para.Element == 7 && para.Align != 0 {
			t.Errorf("the transition aligned %d", para.Align)
		}
	}
	if f.Styles[7].Align != 0 {
		t.Errorf("the transition's definition %+v", f.Styles[7])
	}
	d, err := Decode(writeFDR(t, rules.Default, formatScript))
	if err != nil {
		t.Fatal(err)
	}
	for _, para := range d.Script.Paragraphs {
		if para.Element == 7 && para.Align != 2 {
			t.Errorf("the screenplay's transition aligned %d", para.Align)
		}
	}
}
