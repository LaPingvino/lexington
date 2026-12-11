package timing

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/internal/formattest"
)

func script(t *testing.T, text string, action bool) *Script {
	t.Helper()
	return NewScript(fountain.Parse(formattest.Scenes, strings.NewReader(text)), action)
}

func scriptFile(t *testing.T, action bool) *Script {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "film.fountain"))
	if err != nil {
		t.Fatal(err)
	}
	return script(t, string(b), action)
}

// what each entry matched: the unit's first words, or its quality
func summary(r *Result) []string {
	var out []string
	for _, m := range r.Matches {
		if !m.Found() {
			out = append(out, string(m.Quality))
			continue
		}
		us := r.Script.UnitsIn(m.Range)
		s := ""
		for _, u := range us {
			s += r.Script.Units[u].Speaker + "@" + itoa(u) + " "
		}
		out = append(out, strings.TrimSpace(s)+" "+string(m.Quality))
	}
	return out
}

func itoa(n int) string { return string(rune('0'+n/10)) + string(rune('0'+n%10)) }

// The units of the test script: 0 ANNA lamp, 1 TOM yes, 2 ANNA wait,
// 3 TOM boat, 4 ANNA sure, 5 TOM yes, 6 ANNA ledger (cut), 7 TOM look,
// 8 ANNA boat after all, 9 GRETA ahoy.
var wantFilm = []string{
	"ANNA@00 exact", "TOM@01 exact", "ANNA@02 exact", "TOM@03 exact", "TOM@03 near",
	"ANNA@04 exact", "TOM@05 exact", "TOM@07 exact", "added", "ANNA@08 exact", "GRETA@09 exact", "added",
}

func TestAlignFormats(t *testing.T) {
	sc := scriptFile(t, false)
	if len(sc.Units) != 10 ||
		sc.Units[3].Text != "The boat is not coming tonight. The harbour master closed the port at six." {
		t.Fatalf("units: %d %q", len(sc.Units), sc.Units[3].Text)
	}
	for _, name := range []string{"film.srt", "film.vtt", "film.labels.txt", "film.timing.csv"} {
		res := Align(sc, readFile(t, name))
		got := summary(res)
		if strings.Join(got, "|") != strings.Join(wantFilm, "|") {
			t.Errorf("%s:\n got %q\nwant %q", name, got, wantFilm)
		}
		if len(res.Cut) != 1 || res.Cut[0] != 6 {
			t.Errorf("%s: cut %v", name, res.Cut)
		}
		if l := sc.Line(res.Matches[4].Range); l != "The harbour master closed the port at six." {
			t.Errorf("%s: line to record %q", name, l)
		}
		if l := sc.Line(res.Matches[6].Range); l != "Yes." {
			t.Errorf("%s: %q", name, l)
		}
	}
}

// Without anchors to go by, a repeated line still lands in order; an
// improvised "Yes." before the script's first is added when the line
// before it is found after it.
func TestAlignRepeated(t *testing.T) {
	sc := script(t, "INT. A - DAY\n\nTOM\nYes.\n\nANNA\nNo.\n\nTOM\nYes.\n\nANNA\nMaybe so.\n\nTOM\nYes.\n", false)
	es := []Entry{{Text: "Yes."}, {Text: "No."}, {Text: "Yes."}, {Text: "Maybe so."}, {Text: "Yes."}}
	got := summary(Align(sc, es))
	want := []string{"TOM@00 exact", "ANNA@01 exact", "TOM@02 exact", "ANNA@03 exact", "TOM@04 exact"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q want %q", got, want)
	}
	// an improvised "Yes." before the script's: added, the script's kept for its own
	sc = script(t,
		"INT. A - DAY\n\nANNA\nIs the lamp still burning?\n\nTOM\nThen we wait for the boat tonight.\n\nANNA\nYes.\n", false)
	es = []Entry{{Text: "Is the lamp still burning?"}, {Text: "Yes."},
		{Text: "Then we wait for the boat tonight."}, {Text: "Yes."}}
	got = summary(Align(sc, es))
	want = []string{"ANNA@00 exact", "added", "TOM@01 exact", "ANNA@02 exact"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("improvised: got %q want %q", got, want)
	}
	// the speaker named picks the speaker's line
	es = []Entry{{Text: "Yes.", Speaker: "Tom"}}
	sc = script(t, "INT. A - DAY\n\nANNA\nYes.\n\nTOM\nYes.\n", false)
	if got := summary(Align(sc, es)); got[0] != "TOM@01 exact" {
		t.Errorf("speaker: %q", got)
	}
}

// A line in the script twice, the entry after the last line of the
// script (out of the film's order), nothing to tell which: ambiguous,
// with both places.
func TestAlignAmbiguous(t *testing.T) {
	sc := script(t,
		"INT. A - DAY\n\nTOM\nWe should go home now.\n\nANNA\nThe night is long and dark here.\n\nTOM\nWe should go "+
			"home now.\n\nANNA\nIt was a fine day for it.\n", false)
	es := []Entry{{Text: "It was a fine day for it."}, {Text: "We should go home now."}}
	res := Align(sc, es)
	got := summary(res)
	if got[0] != "ANNA@03 exact" || got[1] != "ambiguous" || len(res.Matches[1].Candidates) != 2 {
		t.Errorf("got %q %+v", got, res.Matches[1])
	}
}

// SDH: action lines matched too, with action.
func TestAlignAction(t *testing.T) {
	sc := scriptFile(t, true)
	res := Align(sc, []Entry{{Text: "[A gull cries.]"}, {Text: "Look, there on the water."}})
	if got := summary(res); got[0] != "@08 exact" {
		t.Errorf("action: %q", got)
	}
}

// Translations: the two sides of dual dialogue, one a (SUBTITLE).
func TestTranslationPairs(t *testing.T) {
	sc := script(t, "INT. A - DAY\n\nPIERRE\nBonjour, mes amis.\n\nPIERRE (SUBTITLE) ^\nHello, my friends.\n", false)
	if len(sc.Units) != 2 || sc.Units[0].Translation != 1 || sc.Units[1].Translates != 0 {
		t.Errorf("%+v", sc.Units)
	}
}

// The layer: kept as JSON, read back and found again in an edited
// script, the same lines (the repeated Yes. too).
func TestLayerRoundTrip(t *testing.T) {
	sc := scriptFile(t, false)
	res := Align(sc, readFile(t, "film.srt"))
	var b bytes.Buffer
	if err := res.Layer("film.srt", "24").Write(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `"quality": "near"`) {
		t.Errorf("layer:\n%s", b.String())
	}
	l, err := ReadLayer(&b)
	if err != nil || len(l.Links) != 12 || l.Links[0].Entry.Start != res.Entries[0].Start {
		t.Fatalf("read back: %v %d", err, len(l.Links))
	}
	src, err := os.ReadFile(filepath.Join("testdata", "film.fountain"))
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(src), "ANNA\nIs the lamp still burning?\n",
		"GRETA\nA new line at the top.\n\nANNA\nIs the lamp still burning?\n", 1)
	edited = strings.Replace(edited, "closed the port at six", "shut the port at six", 1)
	sc2 := script(t, edited, false)
	res2 := Resolve(l, sc2)
	got := summary(res2)
	var want []string
	for _, w := range wantFilm { // every unit one on
		if i := strings.Index(w, "@"); i >= 0 {
			n := (int(w[i+1]-'0')*10 + int(w[i+2]-'0')) + 1
			w = w[:i+1] + itoa(n) + w[i+3:]
		}
		want = append(want, w)
	}
	want[4] = "TOM@04 near" // still near: the shot line said harbour, the script now says shut
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("resolved:\n got %q\nwant %q", got, want)
	}
	if len(res2.Cut) != 2 || res2.Cut[0] != 0 || res2.Cut[1] != 7 {
		t.Errorf("cut %v", res2.Cut)
	}
}

// Entries are matched in the order of their times, whatever the file's
// (an ADR list grouped by character): the same as in order.
func TestAlignSortsByTime(t *testing.T) {
	es := readFile(t, "film.srt")
	var shuffled []Entry // the cues backwards (a cue's two speakers kept in their order)
	cs := cues(es)
	for i := len(cs) - 1; i >= 0; i-- {
		shuffled = append(shuffled, cs[i]...)
	}
	res := Align(scriptFile(t, false), shuffled)
	if got := summary(res); strings.Join(got, "|") != strings.Join(wantFilm, "|") {
		t.Errorf("got %q", got)
	}
}

// A layer made with the action lines says so: its fragments are of the
// script's words with them.
func TestLayerSDH(t *testing.T) {
	sc := scriptFile(t, true)
	l := Align(sc, []Entry{{Text: "A gull cries."}, {Text: "Look, there on the water."}}).Layer("", "")
	if !l.SDH || l.Links[0].Quality != Exact {
		t.Fatalf("%+v", l)
	}
	if got := summary(Resolve(l, scriptFile(t, l.SDH))); got[0] != "@08 exact" || got[1] != "TOM@09 exact" {
		t.Errorf("%q", got)
	}
}
