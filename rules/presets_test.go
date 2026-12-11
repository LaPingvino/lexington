package rules

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LaPingvino/lexington/lex"
)

func TestPresetsAreValid(t *testing.T) {
	ps := Presets()
	if len(ps) < 5 || ps[0].Key != ScreenplayPreset {
		t.Fatalf("presets: %d, first %q", len(ps), ps[0].Key)
	}
	for _, p := range ps {
		if p.Name == "" || p.Description == "" {
			t.Errorf("%s: no name or description", p.Key)
		}
		if err := p.Elements.Validate(); err != nil {
			t.Errorf("%s: %v", p.Key, err)
		}
		// what a preset does not set is the screenplay's, not hidden
		for k := range Default {
			if _, ok := p.Elements[k]; !ok {
				t.Errorf("%s: no %s", p.Key, k)
			}
		}
	}
}

// The inverse preset is the configuration published in 2022
// (gist 3412b228c1f5aac8eb405445b9393c87).
func TestInversePreset(t *testing.T) {
	p, ok := GetPreset("inverse")
	if !ok {
		t.Fatal("no inverse preset")
	}
	sp := p.Elements.Get("speaker")
	if sp.Left != 1.5 || sp.Style != "bi" || sp.Postfix != ":" {
		t.Errorf("speaker %+v", sp)
	}
	if d := p.Elements.Get("dialog"); d.Left != 1.75 {
		t.Errorf("dialog %+v", d)
	}
	if s := p.Elements.Get("section"); s.Hide || s.Prefix != "[ " || s.Align != "C" {
		t.Errorf("section %+v", s)
	}
	// the screenplay's dual dialogue, which the gist did not set
	if d := p.Elements.Get("dualdialog"); d.Hide || d != Default.Get("dualdialog") {
		t.Errorf("dualdialog %+v", d)
	}
}

// The presets can be used with -e whatever the configuration file, which
// may still override one by its name.
func TestConfigurationHasThePresets(t *testing.T) {
	if _, ok := GetConf(filepath.Join(t.TempDir(), "none.toml")).Elements["stageplay"]; !ok {
		t.Error("no stageplay without a configuration file")
	}
	file := filepath.Join(t.TempDir(), "lexington.toml")
	conf := "[Elements.radio.speaker]\nLeft = 2.0\n[Elements.mine.action]\nLeft = 1.5\n"
	if err := os.WriteFile(file, []byte(conf), 0o644); err != nil {
		t.Fatal(err)
	}
	c := GetConf(file)
	if _, ok := c.Elements["stageplay"]; !ok {
		t.Error("no stageplay with a configuration file")
	}
	if c.Elements["radio"].Get("speaker").Left != 2.0 || c.Elements["radio"].Get("speaker").Postfix != "" {
		t.Errorf("the file's radio did not replace the preset: %+v", c.Elements["radio"].Get("speaker"))
	}
	if _, ok := c.Elements["mine"]; !ok {
		t.Error("the file's own set is gone")
	}
}

// The av preset prints a shot beside its sound (SideBySide): the shot's
// column left of the speech's, the scene heading across both; the
// switch counts no margin (IsSwitch) and is the av preset's alone.
func TestAVPreset(t *testing.T) {
	p, ok := GetPreset("av")
	if !ok {
		t.Fatal("no av preset")
	}
	if !p.Elements.SideBySide() || !IsSwitch(KeySideBySide.String()) || !KeySideBySide.IsValid() {
		t.Error("av does not print side by side")
	}
	action, dialog, scene := p.Elements.Get("action"), p.Elements.Get("dialog"), p.Elements.Get("scene")
	if 8.5-action.Right > dialog.Left || scene.Left != action.Left || scene.Right != dialog.Right {
		t.Errorf("columns: action %+v, dialog %+v, scene %+v", action, dialog, scene)
	}
	if sp := p.Elements.Get("speaker"); sp.Postfix != ":" || sp.Left != dialog.Left {
		t.Errorf("speaker %+v", sp)
	}
	for _, q := range Presets() {
		if q.Key != "av" && q.Key != "adr" && q.Elements.SideBySide() {
			t.Errorf("%s prints side by side", q.Key)
		}
	}
	if (Set{"sidebyside": {Hide: true}}).SideBySide() {
		t.Error("a hidden sidebyside is on")
	}
	if h := p.Elements.SideHeadings(); len(h) != 2 || h[0] != "VIDEO" || p.Elements.SideNotes() {
		t.Errorf("av headings %q", h)
	}
}

// The ADR sheet: AV's rows side by side, in three columns, the third the
// transitions' (the reason and take), right of the speeches'.
func TestADRPreset(t *testing.T) {
	p, ok := GetPreset("adr")
	if !ok {
		t.Fatal("no adr preset")
	}
	e := p.Elements
	if h := e.SideHeadings(); len(h) != 3 || h[0] != "CUE" || !e.SideNotes() {
		t.Errorf("headings %q", h)
	}
	action, dialog, trans := e.Get("action"), e.Get("dialog"), e.Get("trans")
	if 8.5-action.Right > dialog.Left || 8.5-dialog.Right > trans.Left || e.Get("speaker").Postfix != "" {
		t.Errorf("columns: action %+v, dialog %+v, trans %+v", action, dialog, trans)
	}
}

// The layouts from Final Draft 7's templates (docs/formats.md) and the
// continuité dialoguée.
func TestTelevisionPresets(t *testing.T) {
	get := func(key string) Set {
		p, ok := GetPreset(key)
		if !ok {
			t.Fatalf("no %s", key)
		}
		return p.Elements
	}
	sitcom := get("sitcom")
	if d := sitcom.Get("dialog"); d.Spacing != 2 || d.Left != 2.25 {
		t.Errorf("sitcom dialog %+v", d)
	}
	if a := sitcom.Get("action"); !a.Caps {
		t.Errorf("sitcom action %+v", a)
	}
	if s := sitcom.Get("scene"); s.Style != "u" {
		t.Errorf("sitcom scene %+v", s)
	}
	// Based on the sitcom: its dialogue, its own action
	anim := get("animation")
	if anim.Get("dialog") != sitcom.Get("dialog") || anim.Get("action").Caps {
		t.Errorf("animation %+v %+v", anim.Get("dialog"), anim.Get("action"))
	}
	if p, _ := GetPreset("uk-drama"); p.Page != "a4" || p.Elements.Get("speaker").Align == "C" {
		t.Errorf("uk-drama %+v", p)
	}
	if tr := get("screenplay-uk").Get("trans"); tr.Align != "L" || tr.Left != Default.Get("action").Left {
		t.Errorf("screenplay-uk trans %+v", tr)
	}
	c := get("continuite")
	if c.Get("scene").ScenePattern() != "{n}/{any}" || c.Get("paren").Join != JoinAfter ||
		c.Get("dialog").Align != "C" || c.Get("speaker").Align != "C" {
		t.Errorf("continuite %+v", c)
	}
}

// The presets with heading patterns print a heading as their sources
// do, from the heading as typed in Fountain, in the script's language.
func TestHeadingPresets(t *testing.T) {
	get := func(key string) Set {
		for _, p := range Presets() {
			if p.Key == key {
				return p.Elements
			}
		}
		t.Fatalf("no preset %s", key)
		return nil
	}
	c := DefaultConf()
	for _, x := range []struct{ preset, lang, heading, want string }{
		{"uk-tv", "en", "INT. NEWSAGENTS - DAY 1. 10.00 #1#", "INT. NEWSAGENTS. DAY 1. 10.00 #1#"},
		{"uk-tv", "en", "EXT. TOWER BLOCK - NIGHT", "EXT. TOWER BLOCK. NIGHT"},
		{"drehbuch", "de", "INNEN. KÜCHE - TAG #2#", "KÜCHE - INNEN/TAG #2#"},
		{"drehbuch", "de", "INT. KÜCHE - NACHT", "KÜCHE - INT/NACHT"},
		{"scenario-fr", "fr", "INT. CUISINE - JOUR #12#", "12. INT/JOUR – CUISINE"},
		{"continuite", "fr", "INT. CUISINE - JOUR #12#", "12/INT. CUISINE - JOUR"},
	} {
		sp := lex.Screenplay{{Type: lex.TypeScene, Contents: x.heading}}
		if got := get(x.preset).ArrangeIn(sp, c.Language(x.lang))[0].Contents; got != x.want {
			t.Errorf("%s %q: %q, want %q", x.preset, x.heading, got, x.want)
		}
	}
}
