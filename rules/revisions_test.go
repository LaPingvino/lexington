package rules

import (
	"strings"
	"testing"
)

// Revision orders of one's own, as element sets: written in the settings
// file, laid over the built-ins, one named as a built-in in its place.
func TestRevisionOrders(t *testing.T) {
	c, err := Decode([]byte(`RevisionOrder = "studio"

[RevisionOrders.studio]
Name = "Our studio"
Colours = ["White", "Pink", "Blue", "Yellow", "Green", "Puce"]
Next = "Double"

[RevisionOrders.bbc]
Colours = ["White", "Pink", "Blue"]
Next = "2nd"
WhiteAgain = true

[RevisionOrders.broken]
Colours = ["White", "Blue", "blue"]

[RevisionColours]
Puce = "#CC8899"
Mauve = { Paper = "#E0B0FF", Ink = "#7A3D99" }
`))
	if err != nil {
		t.Fatal(err)
	}
	c = c.WithPresets()
	q, err := c.RevisionSequence("")
	if err != nil || q.Key != "studio" || q.Name(5) != "Puce" || q.Name(6) != "Double Pink" || q.After("Puce") != "Double Pink" {
		t.Fatalf("studio: %+v %v", q, err)
	}
	if q, err := c.RevisionSequence("bbc"); err != nil || q.Name(3) != "2nd White" {
		t.Errorf("own bbc: %q %v", q.Name(3), err)
	}
	if q, err := c.RevisionSequence("finaldraft"); err != nil || q.Name(10) != "2nd White" {
		t.Errorf("built-in finaldraft: %q %v", q.Name(10), err)
	}
	if _, err := c.RevisionSequence("broken"); err == nil || !strings.Contains(err.Error(), `"broken"`) || !strings.Contains(err.Error(), "twice") {
		t.Errorf("broken: %v", err)
	}
	if _, err := c.RevisionSequence("nope"); err == nil || !strings.Contains(err.Error(), "studio") {
		t.Errorf("unknown: %v", err)
	}
	for _, bad := range []string{`[RevisionOrders.empty]
Colours = []`, `[RevisionOrders.odd]
Colours = ["White", "Blue"]
Next = "Thrice"`} {
		c, err := Decode([]byte(bad))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.RevisionSequences(); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
	shades, err := c.RevisionShades()
	if err != nil || shades["Puce"].Paper != [3]uint8{0xCC, 0x88, 0x99} || shades["Puce"].HasInk ||
		shades["Mauve"].Ink != [3]uint8{0x7A, 0x3D, 0x99} {
		t.Errorf("shades %+v %v", shades, err)
	}
	if bad, _ := Decode([]byte("[RevisionColours]\nPuce = \"pink\"\n")); bad.RevisionColours != nil {
		if _, err := bad.RevisionShades(); err == nil || !strings.Contains(err.Error(), "Puce") {
			t.Errorf("a wrong colour: %v", err)
		}
	}
	names := strings.Join(c.RevisionOrderNames(), " ")
	if !strings.HasPrefix(names, "wga tan finaldraft double ivory bbc") || !strings.Contains(names, "studio") {
		t.Errorf("names %s", names)
	}
	// the travel: written, read back, laid over another configuration
	data, err := TOMLConf{RevisionOrders: c.RevisionOrders, RevisionColours: c.RevisionColours}.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := Decode(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	over := DefaultConf().With(back)
	if q, err := over.RevisionSequence("studio"); err != nil || q.Name(5) != "Puce" {
		t.Errorf("laid over: %v", err)
	}
	if s, _ := over.RevisionShades(); s["Mauve"].Paper != [3]uint8{0xE0, 0xB0, 0xFF} {
		t.Errorf("colours laid over: %+v", s)
	}
	it := Item{ItemRevisionOrder, "studio"}
	part, ok := c.Of(it)
	if !ok {
		t.Fatal("no item")
	}
	if r, err := Renamed(part, it, "ours"); err != nil || len(r.RevisionOrders["ours"].Colours) != 6 {
		t.Errorf("renamed: %+v %v", r, err)
	}
}
