// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package production

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/bundle"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

var english = rules.DefaultConf().Language("en")

// readText reads a text as Lexington does.
func readText(text string) *Text { return ReadText(text, ScriptOf(text, english)) }

const shed = `Title: The Shed

INT. KITCHEN - NIGHT

Anna puts the revolver on the table. A revolver again.

ANNA
Mine.

EXT. GARDEN - DAY

The revolver lies in the grass. BOB digs.

BOB
Here.
`

// A tag is anchored by its words and found again after edits around it;
// gone with its words, it is lost, not moved.
func TestTagAndPlace(t *testing.T) {
	bt := readText(shed)
	if len(bt.Scenes) != 2 || bt.Scenes[0].Label != "1" || bt.Scenes[1].Key.Heading != "ext garden day" {
		t.Fatalf("scenes %+v", bt.Scenes)
	}
	at := strings.Index(shed, "revolver")
	i, j := bt.WordRange(at, at)
	f := Breakdown{Version: 1}
	e, added := f.TagWords(bt, i, j, "props")
	if !added || e.Category != "Props" || e.Name != "revolver" {
		t.Fatalf("tagged %+v %v", e, added)
	}
	if !strings.HasPrefix(f.Tags[0].At, "text=Anna puts the-,revolver,-on the table") {
		t.Errorf("anchor %q", f.Tags[0].At)
	}
	if _, again := f.TagWords(bt, i, j, "Props"); again {
		t.Error("tagged twice")
	}
	edited := strings.Replace(shed, "INT. KITCHEN", "EXT. YARD - DAY\n\nRain.\n\nINT. KITCHEN", 1)
	bt2 := readText(edited)
	ps := bt2.Place(&f)
	if len(ps) != 1 || ps[0].Lost || string(bt2.Runes[ps[0].Start:ps[0].End]) != "revolver" || ps[0].Scene != 1 {
		t.Errorf("after an edit: %+v", ps)
	}
	gone := strings.NewReplacer("puts the revolver", "puts the knife", "A revolver again", "A knife again").Replace(shed)
	if ps := readText(gone).Place(&f); !ps[0].Lost {
		t.Errorf("not lost: %+v", ps)
	}
	if n := f.Untag(bt, at+1, at+1); n != 1 || len(f.Tags) != 0 || len(f.Elements) != 0 {
		t.Errorf("untagged %d: %+v", n, f)
	}
}

// Done scenes count, OMITTED ones aside.
func TestProgress(t *testing.T) {
	bt := readText(shed)
	var f Breakdown
	f.SetDone(bt.Scenes[0], true)
	if p := f.Progress(bt); p.Done != 1 || p.Total != 2 || p.Next != 1 || p.Percent() != 50 {
		t.Errorf("progress %+v", p)
	}
}

// Who is introduced in capitals in the action is a scene's cast: a
// character the script knows (ScriptOf: who speaks), not any word in
// capitals; marked otherwise, not counted.
func TestIntroducedCast(t *testing.T) {
	bt := readText(shed)
	in := bt.IntroducedCast()
	if len(in) != 1 || in[0].Name != "BOB" || in[0].Scene != 1 {
		t.Fatalf("introduced %+v", in)
	}
	var f Breakdown
	if _, counts := f.IntroducedIn(bt, 1); !slices.Equal(counts, []bool{true}) {
		t.Errorf("counts %v", counts)
	}
	f.SetIntroduced("BOB", bt.Scenes[1], false)
	if !f.IsNotIntroduced("BOB", bt.Scenes[1]) {
		t.Error("not marked")
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// Beat's tags: UTF-16 ranges of the text before its block, read while
// its Text Length says the text is as Beat left it.
func TestBeatTags(t *testing.T) {
	body := "INT. CAFÉ - DAY\n\nZoë 🙂 drops the cup.\n\nEXT. ROAD - NIGHT\n\nA truck.\n"
	units := func(s string) int {
		n := 0
		for _, r := range s {
			n++
			if r > 0xffff {
				n++
			}
		}
		return n
	}
	cup := units(body[:strings.Index(body, "cup")])
	truck := units(body[:strings.Index(body, "truck")])
	block := func(length int) string {
		return "\n" + BeatMarker + ` {"Text Length":` + itoa(length) + `,"Tags":[{"range":[` + itoa(cup) +
			`,3],"type":"prop","definition":"d1"},` +
			`{"range":[` + itoa(truck) + `,5],"type":"vehicle","definition":"d2"}],` +
			`"TagDefinitions":[{"type":"prop","name":"cup","id":"d1"},` +
			`{"type":"vehicle","name":"truck","id":"d2"}]} ` + BeatEnd + "\n"
	}
	text := body + block(units(body))
	f, n, err := BeatBreakdown(text, ScriptOf(text, english))
	if err != nil || n != 2 {
		t.Fatalf("%d tags, %v", n, err)
	}
	bt := readText(body)
	var got []string
	for _, p := range bt.Place(&f) {
		got = append(got, p.Element.Category+":"+string(bt.Runes[p.Start:p.End]))
	}
	if strings.Join(got, ",") != "Props:cup,Vehicles:truck" {
		t.Errorf("found %v", got)
	}
	changed := body + "More.\n" + block(units(body))
	if _, _, err := BeatBreakdown(changed, ScriptOf(changed, english)); !errors.Is(err, ErrBeatChanged) {
		t.Error("read though the text changed")
	}
}

// Celtx's departments are the standard categories where they are one.
func TestCeltxDepartments(t *testing.T) {
	for dept, want := range map[string]string{
		"Cast": lex.CastCategory, "Props": "Props", "Sound": "Sound", "Location": "Location",
		"Wardrobe": "Wardrobe", "Makeup": "Makeup/Hair", "Extras": "Background Actors", "Vehicles": "Vehicles",
		"Animals": "Animals", "Livestock": "Animals", "AnimalHandler": "Animal Wrangler", "Music": "Music",
		"Stunts": "Stunts", "Camera": "Camera", "SetDressing": "Set Dressing", "Greenery": "Greenery",
		"Security": "Security", "SpecialEquipment": "Special Equipment", "AdditionalLabour": "Additional Labor",
		"SpecialFX": "Special Effects", "MechanicalFX": "Mechanical Effects", "OpticalFX": "Visual Effects",
		"Misc": "Miscellaneous", "Actor": "Actor", "Lighting": "Lighting",
	} {
		set := &lex.TagSet{Elements: []lex.TagElement{{ID: "e", Category: dept, Name: "x"}}}
		if _, ok := lex.TagCategoryOf(dept); !ok { // as Lexington's reader makes one of its own
			set.Categories = []lex.TagCategory{{ID: dept, Name: dept}}
		}
		got := celtxCategories(set)
		name := got.Elements[0].Category
		if c, ok := got.Category(name); ok {
			name = c.Name
		}
		if name != want {
			t.Errorf("%s: %s, want %s", dept, name, want)
		}
	}
}

// A strip's sum is the scene's words, its notes and source links aside;
// one summed with them (as before) is not changed either.
func TestScheduleSumSkipsNotes(t *testing.T) {
	text := "INT. KITCHEN - NIGHT\n\n[[from: \"Anna opened the door.\"]]\n\nAnna opens the door. [[slower]]\n"
	bt := readText(text)
	f := Schedule{Days: []Day{{Strips: []Strip{bt.StripOf(0, "")}}}}
	old := Schedule{Days: []Day{{Strips: []Strip{bt.StripOf(0, "")}}}}
	old.Days[0].Strips[0].Sum = wordsSum(bt.Scenes[0].Key.Heading, WordsIn(bt.Runes, 0, len(bt.Runes)))
	if bt.SceneStart(0) != "anna opens the door" {
		t.Errorf("start %q", bt.SceneStart(0))
	}
	changed := func(f Schedule, text string) bool {
		bt := readText(text)
		c, _ := f.Changed(bt, f.Place(bt), 0)
		return c
	}
	if changed(old, text) {
		t.Error("summed with the notes, as before: changed")
	}
	for _, edit := range []string{text, strings.Replace(text, "Anna opened", "She opened", 1),
		strings.Replace(text, "slower", "faster", 1)} {
		if changed(f, edit) {
			t.Errorf("changed: %q", edit)
		}
	}
	if edit := strings.Replace(text, "opens the door", "opens the window", 1); !changed(f, edit) {
		t.Error("a word of the script: not changed")
	}
}

// A strip keeps its scene when a scene is put before it; the days are
// the report's schedule by its scenes' order.
func TestSchedulePlace(t *testing.T) {
	bt := readText(shed)
	var f Schedule
	d := f.NewDay()
	f.Move(bt, f.Place(bt), 1, d, 0, "")
	edited := strings.Replace(shed, "INT. KITCHEN", "EXT. YARD - DAY\n\nRain.\n\nINT. KITCHEN", 1)
	bt2 := readText(edited)
	p := f.Place(bt2)
	if got := p.ScenesOf(0); !slices.Equal(got, []int{2}) {
		t.Errorf("scenes of the day %v", got)
	}
	if pool := f.Unscheduled(bt2, p, nil); !slices.Equal(pool, []int{0, 1}) {
		t.Errorf("pool %v", pool)
	}
	s := f.ReportSchedule(p, []int{0, 1, 2})
	if len(s.Days) != 1 || !slices.Equal(s.Days[0].Scenes, []int{3}) {
		t.Errorf("report's %+v", s)
	}
}

// A bundle's breakdown and schedule; none in it: empty ones.
func TestRead(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "film.accolade")
	put := func(rel, s string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("text.fountain", shed)
	put("info.json", `{"version": 2, "type": "net.daringfireball.fountain"}`)
	b, err := bundle.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	f, s, err := Read(b)
	if err != nil || len(f.Tags) != 0 || len(s.Days) != 0 {
		t.Fatalf("none: %+v %+v %v", f, s, err)
	}
	put(BreakdownName, `{"version":1,"elements":[{"id":"e1","category":"Props","name":"revolver"}],`+
		`"tags":[{"element":"e1","heading":"int kitchen night","at":"text=revolver"}]}`)
	put(ScheduleName, `{"version":1,"days":[{"id":"d1","date":"2026-12-01","strips":[{"heading":"ext garden day"}]}]}`)
	if b, err = bundle.Read(dir); err != nil {
		t.Fatal(err)
	}
	if f, s, err = Read(b); err != nil || len(f.Tags) != 1 || len(s.Days) != 1 || s.Days[0].Time().Day() != 1 {
		t.Fatalf("read: %+v %+v %v", f, s, err)
	}
	put(ScheduleName, `{`)
	if b, err = bundle.Read(dir); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Read(b); err == nil || !strings.Contains(err.Error(), "schedule.json") {
		t.Errorf("a broken schedule: %v", err)
	}
}
