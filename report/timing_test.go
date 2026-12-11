package report

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/internal/formattest"
	"github.com/LaPingvino/lexington/timecode"
	"github.com/LaPingvino/lexington/timing"
)

func timed(t *testing.T, name string) *timing.Result {
	t.Helper()
	dir := filepath.Join("..", "timing", "testdata")
	src, err := os.ReadFile(filepath.Join(dir, "film.fountain"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	es, _, err := timing.Read(f, name, "", timecode.R24)
	if err != nil {
		t.Fatal(err)
	}
	return timing.Align(timing.NewScript(fountain.Parse(formattest.Scenes, bytes.NewReader(src)), false), es)
}

func TestADRSheet(t *testing.T) {
	tb, err := TimingTable(KindADR, timed(t, "film.timing.csv"), TimingOptions{Rate: timecode.R24})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range tb.Rows {
		got = append(got, strings.Join([]string{r[ColCue].Text, r[ColCharacter].Text, r[ColIn].Text, r[ColOut].Text,
			r[ColDuration].Text, r[ColToRecord].Text, r[ColReason].Text, r[ColNotes].Text}, " | "))
	}
	want := []string{
		"TOM 1-001 | TOM | 00:00:08:15 | 00:00:11:00 | 02:09 | The harbour master closed the port at six. | wrong " +
			"word | say port",
		"TOM 1-002 | TOM | 00:00:12:00 | 00:00:12:10 | 00:10 | Yes. | noise | plane overhead",
		"ANN 1-001 | ANNA | 00:00:27:12 | 00:00:28:12 | 01:00 |  | new line | not in the script",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	var b bytes.Buffer
	if err := tb.WriteCSV(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(b.String(),
		"cue,reel,character,in,out,duration,line_as_shot,line_to_record,reason,notes,take,match\r\n") {
		t.Errorf("csv:\n%s", b.String())
	}
	b.Reset()
	if err := WriteHTML(&b, "ADR", "", tb); err != nil || !strings.Contains(b.String(), "<th>Line to record</th>") ||
		strings.Contains(b.String(), "<th>Match</th>") {
		t.Errorf("html: %v\n%s", err, b.String())
	}
}

func TestSpottingList(t *testing.T) {
	res := timed(t, "film.srt")
	tb, err := TimingTable(KindSpotting, res, TimingOptions{Rate: timecode.R25, ReelLength: 20 * time.Second,
		CuePattern: "{reel}{n:03}", MarkChanged: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(tb.Rows) != 12 {
		t.Fatalf("%d rows", len(tb.Rows))
	}
	r := tb.Rows[4]
	if r[ColCue].Text != "1005" || r[ColCharacter].Text != "TOM" || r[ColReason].Text != ReasonChanged ||
		r[ColMatch].Text != "near" {
		t.Errorf("row 5: %v", r)
	}
	if r := tb.Rows[7]; r[ColCue].Text != "2001" || r[ColReel].Text != "2" || r[ColIn].Text != "00:00:20:00" {
		t.Errorf("row 8: %v", r)
	}
	if r := tb.Rows[11]; r[ColMatch].Text != "added" || r[ColNotes].Text != "not in the script" ||
		r[ColCharacter].Text != "" {
		t.Errorf("row 12: %v", r)
	}
	adr, err := TimingTable(KindADR, res, TimingOptions{MarkChanged: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(adr.Rows) != 1 || adr.Rows[0][ColCue].Text != "TOM 1-001" || adr.Rows[0][ColIn].Text != "00:00:08:14" {
		t.Errorf("adr of the srt: %v", adr.Rows)
	}
}

func TestInitials(t *testing.T) {
	for in, want := range map[string]string{"JOHN": "JOH", "MARY ANN": "MA", "AL": "AL", "": "",
		"DR. JEKYLL": "DJ", "ÉLODIE": "ÉLO"} {
		if got := Initials(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

// The sheet as a script in the ADR layout: a cue a shot, its line a
// speech (as shot beside it when it differs), its reason, notes and take
// transitions; a heading per reel when there are several.
func TestADRScript(t *testing.T) {
	tb, err := TimingTable(KindADR, timed(t, "film.timing.csv"), TimingOptions{ReelLength: 20 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range ADRScript(tb, "ADR") {
		got = append(got, l.Type+": "+l.Contents)
	}
	s := strings.Join(got, "\n")
	for _, want := range []string{
		"section: # ADR\nempty: \nsection: ## REEL 1\nempty: \naction: TOM 1-001\naction: IN  00:00:08:15\naction: " +
			"OUT 00:00:11:00\naction: DUR 02:09\n" +
			"speaker: TOM\ndialog: The harbour master closed the port at six.\nparen: (shot: The harbour master closed " +
			"the harbour at six.)\n" +
			"trans: wrong word\ntrans: say port\ntrans: TAKE ____\nempty: ",
		"section: ## REEL 2\nempty: \naction: ANN 2-001",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("no\n%s\nin\n%s", want, s)
		}
	}
}

// A near match is no ADR line unless MarkChanged asks for it: with a
// transcription as the timing, near matches are its own slips.
func TestMarkChangedOff(t *testing.T) {
	res := timed(t, "film.srt")
	off, err := TimingTable(KindSpotting, res, TimingOptions{Rate: timecode.R25, ReelLength: 20 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if r := off.Rows[4]; r[ColReason].Text != "" || r[ColMatch].Text != "near" {
		t.Errorf("row 5 without MarkChanged: %v", r)
	}
	on, err := TimingTable(KindADR, res, TimingOptions{Rate: timecode.R25, MarkChanged: true})
	if err != nil {
		t.Fatal(err)
	}
	adr, err := TimingTable(KindADR, res, TimingOptions{Rate: timecode.R25})
	if err != nil {
		t.Fatal(err)
	}
	if len(on.Rows) != len(adr.Rows)+1 {
		t.Errorf("ADR rows: %d with MarkChanged, %d without", len(on.Rows), len(adr.Rows))
	}
}
