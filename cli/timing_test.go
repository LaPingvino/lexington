package cli

import (
	"bytes"
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const timingData = "../timing/testdata"

// runTiming runs the command line in dir, and is the file it wrote.
func runTiming(t *testing.T, dir, out string, args ...string) string {
	t.Helper()
	o, ok, err := parseFlags(append([]string{"-config", filepath.Join(dir, "none.toml")}, args...))
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err = Convert(context.Background(), o); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The commands of the help, as written.
func TestTimingCommands(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(timingData, "film.fountain")
	csv := filepath.Join(timingData, "film.timing.csv")
	srt := filepath.Join(timingData, "film.srt")
	out := func(name string) string { return filepath.Join(dir, name) }

	got := runTiming(t, dir, out("adr.csv"), "-timing", csv, "-to", "adr.csv", script, out("adr.csv"))
	if !strings.HasPrefix(got, "cue,reel,character,in,out,") ||
		!strings.Contains(got, "TOM 1-002,1,TOM,00:00:12:00,") || strings.Count(got, "\r\n") != 4 {
		t.Errorf("adr.csv:\n%s", got)
	}
	got = runTiming(t, dir, out("spotting.csv"), "-timing", srt, "-to", "spotting.csv", "-fps", "25", "-reel",
		"20s", "-cue", "{reel}-{n:02}", script, out("spotting.csv"))
	if strings.Count(got, "\r\n") != 13 || !strings.Contains(got, "\r\n2-01,2,TOM,00:00:20:00,") {
		t.Errorf("spotting.csv:\n%s", got)
	}
	got = runTiming(t, dir, out("adr.html"), "-timing", csv, "-o", out("adr.html"), "-to", "adr", "-i", script)
	if !strings.Contains(got, "<h1>ADR cue sheet: film.fountain</h1>") || !strings.Contains(got, "say port") {
		t.Errorf("adr.html:\n%s", got)
	}
	got = runTiming(t, dir, out("adr.pdf"), "-timing", csv, "-to", "adr.pdf", "-i", script, "-o", out("adr.pdf"))
	if !strings.HasPrefix(got, "%PDF-") {
		t.Errorf("adr.pdf: %.40q", got)
	}
	got = runTiming(t, dir, out("film.vtt"), "-timing", srt, script, out("film.vtt"))
	if !strings.HasPrefix(got, "WEBVTT\n") || !strings.Contains(got, "<v TOM>The harbour master closed the port at six.") {
		t.Errorf("film.vtt:\n%s", got)
	}
	got = runTiming(t, dir, out("film.srt"), "-timing", filepath.Join(timingData, "film.vtt"), "-to", "srt", "-o",
		out("film.srt"), "-i", script)
	if !strings.Contains(got, "\n- Are you sure?\n- Yes.\n") {
		t.Errorf("film.srt:\n%s", got)
	}
	// -to film.srt says the format, as a file's name does; the file is OUT
	got = runTiming(t, dir, out("named.srt"), "-timing", srt, "-to", "film.srt", script, out("named.srt"))
	if !strings.HasPrefix(got, "1\n00:00:01,000 --> ") {
		t.Errorf("named.srt:\n%s", got)
	}
	o, _, err := parseFlags([]string{"-config", filepath.Join(dir, "none.toml"), "-timing", srt, "-to", "film.srt",
		script})
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	o.sink = &b
	if err := Convert(context.Background(), o); err != nil || !strings.HasPrefix(b.String(), "1\n00:00:01,000 --> ") {
		t.Errorf("-timing film.srt -to film.srt: %v\n%s", err, b.String())
	}
	// the layer, and the layer read back as the timing
	layer := runTiming(t, dir, out("film.json"), "-timing", srt, "-to", "timing", "-fps", "29.97df", "-o",
		out("film.json"), "-i", script)
	if !strings.Contains(layer, `"rate": "29.97df"`) || !strings.Contains(layer, `"fragment": "text=`) {
		t.Errorf("layer:\n%s", layer)
	}
	got = runTiming(t, dir, out("again.csv"), "-timing", out("film.json"), "-to", "spotting", "-o",
		out("again.csv"), "-i", script)
	if !strings.Contains(got, ",00:00:08;17,") { // 8.6 s at 29.97 DF, the layer's rate: frame 257
		t.Errorf("from the layer:\n%s", got)
	}
}

// Marking lines: the spotting list, reasons filled in, read back as the
// timing: the ADR sheet of those lines.
func TestTimingMarkingRoute(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(timingData, "film.fountain")
	spotting := filepath.Join(dir, "spotting.csv")
	got := runTiming(t, dir, spotting, "-timing", filepath.Join(timingData, "film.srt"), "-to", "spotting.csv",
		script, spotting)
	rows := strings.Split(got, "\r\n")
	rows[7] = strings.Replace(rows[7], ",Yes.,Yes.,,,", ",Yes.,Yes.,noise,plane,", 1)               // TOM's second Yes.
	rows[12] = strings.Replace(rows[12], ",,not in the script,", ",new line,not in the script,", 1) // Hold the rail.
	if err := os.WriteFile(spotting, []byte(strings.Join(rows, "\r\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	adr := filepath.Join(dir, "adr.csv")
	got = runTiming(t, dir, adr, "-timing", spotting, "-to", "adr.csv", "-changed", script, adr)
	want := "TOM 1-002,1,TOM,00:00:11:12,00:00:12:09,00:21,Yes.,Yes.,noise,plane,,exact\r\n" +
		"1-001,1,,00:00:27:12,00:00:28:12,01:00,Hold the rail.,,new line,not in the script,,added\r\n"
	if !strings.HasSuffix(got, want) || strings.Count(got, "\r\n") != 4 {
		t.Errorf("adr.csv:\n%s", got)
	}
}

func TestTimingErrors(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(timingData, "film.fountain")
	srt := filepath.Join(timingData, "film.srt")
	for _, args := range [][]string{
		{"-timing", srt, script},                                   // no -to
		{"-timing", srt, "-to", "pdfx", script},                    // no such output
		{"-timing", srt, "-to", "adr.srt", script},                 // a sheet as subtitles
		{"-timing", srt, "-to", "srt", "-o", srt, "-i", script},    // over the timing
		{"-timing", srt, "-to", "adr", "-fps", "48", script},       // no such rate
		{"-timing", srt, "-to", "adr", "-reel", "a while", script}, // no such length
	} {
		if args[len(args)-2] != "-i" {
			args = append(args[:len(args)-1:len(args)-1], "-i", script)
		}
		o, ok, err := parseFlags(append([]string{"-config", filepath.Join(dir, "none.toml")}, args...))
		if err != nil || !ok {
			t.Fatal(ok, err)
		}
		o.Output = outOr(o.Output, filepath.Join(dir, "x"))
		if err := Convert(context.Background(), o); err == nil {
			t.Errorf("%v: no error", args)
		}
	}
}

func outOr(a, b string) string {
	if a != "" && a != "-" {
		return a
	}
	return b
}

// A timing's malformed cues are said on stderr, and the rest is read.
func TestTimingMalformed(t *testing.T) {
	dir := t.TempDir()
	var notes bytes.Buffer
	log.SetOutput(&notes)
	defer log.SetOutput(os.Stderr)
	got := runTiming(t, dir, filepath.Join(dir, "subs.srt"), "-timing", filepath.Join(timingData, "bad.srt"),
		filepath.Join(timingData, "changed.fountain"), filepath.Join(dir, "subs.srt"))
	if strings.Count(got, "-->") != 3 || !strings.Contains(got, "Listen. Do you hear that humming?\n") {
		t.Errorf("subs.srt:\n%s", got)
	}
	for _, want := range []string{
		`bad.srt: line 9: no timing line (start --> end) but "soon --> later"; left out: "Old ships come back."`,
		"bad.srt: line 13: a cue (00:00:06,000 --> 00:00:07,000) without text; left out",
		"bad.srt: line 16: ends (00:00:08,000) before it starts (00:00:09,000); kept",
		"bad.srt: line 20: a cue",
		"bad.srt: 3 timed lines",
	} {
		if !strings.Contains(notes.String(), want) {
			t.Errorf("no %q in\n%s", want, notes.String())
		}
	}
}
