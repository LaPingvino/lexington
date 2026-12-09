// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const prodScript = `Title: The Shed

INT. KITCHEN - NIGHT #1#

Anna puts the revolver on the table. BOB watches.

ANNA
Mine.

EXT. GARDEN - DAY #2#

The truck waits.

BOB
Here.
`

// prodBundle is an .accolade with a breakdown (a revolver, a truck) and a
// schedule (scene 2 on the first day, scene 1 on the second).
func prodBundle(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "Shed.accolade")
	data := zipOf(t,
		"Shed.textbundle/info.json",
		`{"version":2,"type":"com.quoteunquoteapps.fountain","eu.kiefte.Accolade":{"version":1}}`,
		"Shed.textbundle/text.fountain", prodScript,
		"Shed.textbundle/assets/production/breakdown.json", `{"version":1,"elements":[`+
			`{"id":"p1","category":"Props","name":"revolver"},{"id":"v1","category":"Vehicles","name":"truck"}],`+
			`"tags":[{"element":"p1","scene":"1","heading":"int kitchen night","at":"text=revolver"},`+
			`{"element":"v1","scene":"2","heading":"ext garden day","at":"text=truck"}]}`,
		"Shed.textbundle/assets/production/schedule.json", `{"version":1,"days":[`+
			`{"id":"d1","date":"2026-12-01","call":"07:00","strips":[{"scene":"2","heading":"ext garden day"}]},`+
			`{"id":"d2","date":"2026-12-02","strips":[{"scene":"1","heading":"int kitchen night"}]}]}`,
	)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// The breakdown's and the schedule's reports of an .accolade, as
// Accolade's Reports… makes them.
func TestProductionReports(t *testing.T) {
	in := prodBundle(t)
	dir := t.TempDir()
	cfg := filepath.Join(dir, "none.toml")
	report := func(kind, out string) string {
		t.Helper()
		p := filepath.Join(dir, out)
		if code := Main(context.Background(), []string{"-config", cfg, "-report", kind, in, p}); code != 0 {
			t.Fatalf("-report %s: exit %d", kind, code)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if got := report("breakdown", "sheets.csv"); !strings.Contains(got, "revolver") || !strings.Contains(got, "truck") ||
		!strings.Contains(got, "BOB") {
		t.Errorf("breakdown sheets:\n%s", got)
	}
	if got := report("elements", "elements.csv"); !strings.Contains(got, "Props,revolver") {
		t.Errorf("elements:\n%s", got)
	}
	one := report("oneliner", "one.csv")
	if i, j := strings.Index(one, "GARDEN"), strings.Index(one, "KITCHEN"); i < 0 || j < i {
		t.Errorf("one-liner not in shooting order:\n%s", one)
	}
	if got := report("dood", "dood.csv"); !strings.Contains(got, "ANNA") || !strings.Contains(got, "day_2") {
		t.Errorf("DOOD:\n%s", got)
	}
	if got := report("ics", "days.ics"); strings.Count(got, "BEGIN:VEVENT") != 2 ||
		!strings.Contains(got, "DTSTART:20261201T070000") {
		t.Errorf("calendar:\n%s", got)
	}
	if got := report("dood", "dood.pdf"); !strings.HasPrefix(got, "%PDF") {
		t.Errorf("DOOD as PDF: %.20q", got)
	}
	if got := report("elements", "elements.html"); !strings.Contains(got, "<table") {
		t.Errorf("elements as a page: %.200s", got)
	}
	// BOB is introduced in scene 1's action: its cast too
	if got := report("characters", "chars.csv"); !strings.Contains(got, "BOB,1,2,") {
		t.Errorf("characters:\n%s", got)
	}
	if code := Main(context.Background(), []string{"-config", cfg, "-report", "elements", in,
		filepath.Join(dir, "e.pdf")}); code == 0 {
		t.Error("elements as a PDF: no error")
	}
}

// An FDX written from an .accolade carries its tags, and the cast from
// the cues, as Accolade's export does.
func TestBundleTagsInFDX(t *testing.T) {
	in := prodBundle(t)
	out := filepath.Join(t.TempDir(), "shed.fdx")
	cfg := filepath.Join(t.TempDir(), "none.toml")
	if code := Main(context.Background(), []string{"-config", cfg, in, out}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<TagData>", `Label="revolver"`, `Label="truck"`, `Label="ANNA"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("no %s in the FDX", want)
		}
	}
}

// An outline (OPML) is read as the script's structure, as Accolade's
// File › Open reads one.
func TestOPMLInput(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "rain.opml"), filepath.Join(dir, "rain.fountain")
	src := `<?xml version="1.0"?>
<opml version="2.0"><head><title>Rain</title></head><body>
<outline text="Act One"><outline text="INT. KITCHEN - NIGHT" _note="Anna waits."/>
<outline text="She hears the door."/></outline></body></opml>
`
	if err := os.WriteFile(in, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, "none.toml")
	if code := Main(context.Background(), []string{"-config", cfg, in, out}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want := "# Act One\n\nINT. KITCHEN - NIGHT\n= Anna waits.\n\n= She hears the door."
	if !strings.Contains(string(b), want) {
		t.Errorf("got %q, want %q in it", b, want)
	}
}
