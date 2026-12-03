package rules

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestPartEncodeDecodeWith(t *testing.T) {
	c := DefaultConf()
	c.Languages["xx"] = Language{Scenes: []string{"ENA", "EKA"}, Matchup: []string{"ENA.", "EKA.", "", "", ""}}
	c.Elements["mine"] = Set{"action": {Style: "b"}}
	part := c.Part([]string{"xx", "en"}, []string{"mine", "nothere"})
	if len(part.Languages) != 2 || len(part.Elements) != 1 || part.Standard != "en" {
		t.Fatalf("part: %+v", part)
	}
	text, err := part.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := Decode(text)
	if err != nil {
		t.Fatal(err)
	}
	if !Same(part, back) {
		t.Fatalf("round trip differs:\n%s", text)
	}
	machine := DefaultConf()
	machine.Languages["en"] = Language{Scenes: []string{"INT"}}
	got := machine.With(back)
	if !slices.Equal(got.Scenes("xx"), []string{"ENA", "EKA"}) || len(got.Scenes("en")) != len(DefaultConf().Scenes("en")) {
		t.Fatalf("with: %v", got.Languages)
	}
	// every language travels in full
	if l := back.Languages["xx"]; len(l.Cues) == 0 || len(l.TransitionEnds) == 0 || l.Direction == "" {
		t.Fatalf("xx not in full: %+v", l)
	}
	if len(machine.Scenes("en")) != 1 || machine.Knows("xx") {
		t.Fatal("With changed its receiver")
	}
	if _, ok := got.Elements["mine"]; !ok {
		t.Fatal("the set did not come over")
	}
}

func TestItemsOfRenamed(t *testing.T) {
	c := TOMLConf{Languages: map[string]Language{"xx": {Scenes: []string{"A"}, Matchup: []string{"A."}}}, Elements: map[string]Set{"s": {}}, Standard: "en"}
	items := c.Items()
	want := []Item{{"language", "xx"}, {"elements", "s"}, {"standard", ""}}
	if !slices.Equal(items, want) {
		t.Fatalf("items %v", items)
	}
	one, ok := c.Of(Item{"language", "xx"})
	if !ok || one.Standard != "" || one.Elements != nil {
		t.Fatalf("of: %+v", one)
	}
	r, err := Renamed(one, Item{"language", "xx"}, "xx2")
	if err != nil || r.Scenes("xx2")[0] != "A" || r.Language("xx2").Matchup[0] != "A." {
		t.Fatalf("renamed: %+v %v", r, err)
	}
	if _, err := Renamed(one, Item{"language", "xx"}, "a.b"); err == nil {
		t.Fatal("a dotted name passed")
	}
}

func TestWithPresetFiles(t *testing.T) {
	files := map[string][]byte{
		"child": []byte("Name = \"Child\"\nBase = \"parent\"\n"),
		"parent": []byte("Name = \"Parent\"\nBase = \"stageplay\"\nPage = \"a5\"\n" +
			"[Elements.action]\nStyle = \"b\"\n"),
	}
	list, err := WithPresetFiles(Presets(), files)
	if err != nil {
		t.Fatal(err)
	}
	var child Preset
	for _, p := range list {
		if p.Key == "child" {
			child = p
		}
	}
	if child.Name != "Child" || child.Page != "a5" || child.Elements["action"].Style != "b" {
		t.Fatalf("child: %+v", child)
	}
}

// TestEveryLanguageInFull: the default languages written and read back
// are the same, each with every field.
func TestEveryLanguageInFull(t *testing.T) {
	text, err := DefaultConf().Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := Decode(text)
	if err != nil {
		t.Fatal(err)
	}
	for name, l := range DefaultLanguages() {
		got := back.Languages[name]
		if got.Scenes == nil || got.Cues == nil || got.Extensions == nil || got.TransitionEnds == nil ||
			got.Transitions == nil || got.TitleKeys == nil || got.Headings == nil || got.Direction == "" || got.Repeat == 0 {
			t.Errorf("%s not in full after a round trip: %+v", name, got)
		}
		if !Same(TOMLConf{Languages: map[string]Language{name: l}}, TOMLConf{Languages: map[string]Language{name: back.Language(name)}}) {
			t.Errorf("%s differs after a round trip", name)
		}
	}
}

func TestExtensions(t *testing.T) {
	c := DefaultConf()
	if l, ok := c.ExtensionLanguage("Film.HEKAYA"); !ok || l != Hekaya {
		t.Errorf("hekaya: %q %v", l, ok)
	}
	if _, ok := c.ExtensionLanguage("film.ar.fountain"); ok {
		t.Error(".fountain has a language")
	}
	mine, err := Decode([]byte("[Extensions]\nkissa = \"ar\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if l, ok := mine.ExtensionLanguage("x.kissa"); !ok || l != "ar" || mine.ExtensionOf("ar") != ".kissa" {
		t.Errorf("own: %q %v %q", l, ok, mine.ExtensionOf("ar"))
	}
	if _, ok := mine.ExtensionLanguage("x.hekaya"); !ok {
		t.Error("the default's extension went")
	}
	// carried with its language, laid over a machine that lacks it
	part := mine.Part([]string{"ar"}, nil)
	text, _ := part.Encode()
	back, _ := Decode(text)
	if l, ok := DefaultConf().With(back).ExtensionLanguage("x.kissa"); !ok || l != "ar" {
		t.Errorf("carried:\n%s", text)
	}
}

// A title page template of one's own is an item: listed, taken alone,
// renamed, and carried by Part (a preset's name is not: it travels by
// its name alone).
func TestTitlePageItem(t *testing.T) {
	c := TOMLConf{TitlePages: map[string]TitlePage{"mine": {Name: "Mine", Centre: 3, Keys: []TitleKey{{Key: "Title"}}}}}
	if items := c.Items(); !slices.Equal(items, []Item{{ItemTitlePage, "mine"}}) {
		t.Fatalf("items %v", items)
	}
	one, ok := c.Of(Item{ItemTitlePage, "mine"})
	if !ok || one.TitlePages["mine"].Name != "Mine" || one.Standard != "" {
		t.Fatalf("of: %+v", one)
	}
	if _, ok := c.Of(Item{ItemTitlePage, "bold"}); ok {
		t.Fatal("a preset is no item of c's")
	}
	r, err := Renamed(one, Item{ItemTitlePage, "mine"}, "yours")
	if err != nil || r.TitlePages["yours"].Centre != 3 {
		t.Fatalf("renamed: %+v %v", r, err)
	}
	part := c.Part(nil, nil, "mine", "bold")
	text, err := part.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := Decode(text)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.TitlePages) != 1 || !Same(part, back) {
		t.Fatalf("part:\n%s", text)
	}
}

// TestWithKeepsEveryField: every setting a layer gives reaches the
// result of With (DualNames and ParenMerge were once dropped). Each
// field is set in the layer alone, with reflection, so a new field is
// covered without editing this test; Legacy fields are read-only.
func TestWithKeepsEveryField(t *testing.T) {
	typ := reflect.TypeOf(TOMLConf{})
	for i := range typ.NumField() {
		f := typ.Field(i)
		if !f.IsExported() || strings.HasPrefix(f.Name, "Legacy") {
			continue
		}
		var layer TOMLConf
		v := reflect.ValueOf(&layer).Elem().Field(i)
		switch v.Kind() {
		case reflect.Bool:
			v.SetBool(true)
		case reflect.String:
			v.SetString(map[string]string{"ParenMerge": "always", "RevisionOrder": "tan"}[f.Name])
			if v.String() == "" {
				v.SetString("en")
			}
		case reflect.Map:
			v.Set(reflect.MakeMap(v.Type()))
			v.SetMapIndex(reflect.ValueOf("x"), reflect.New(v.Type().Elem()).Elem())
		default:
			t.Errorf("%s: kind %s not covered by this test", f.Name, v.Kind())
			continue
		}
		got := TOMLConf{}.With(layer)
		if reflect.ValueOf(got).Field(i).IsZero() {
			t.Errorf("With drops %s", f.Name)
		}
	}
}
