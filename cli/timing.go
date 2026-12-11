package cli

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/report"
	"github.com/LaPingvino/lexington/rules"
	"github.com/LaPingvino/lexington/timecode"
	"github.com/LaPingvino/lexington/timing"
)

// A script with the timing of its cut (-timing film.srt): its lines
// matched to the timed ones (package timing), written as an ADR cue
// sheet or a spotting list (report.TimingTable: CSV, a page to print,
// a PDF in the ADR layout), as subtitles of the script's text (SRT,
// WebVTT), or as the match itself, a timing layer (JSON) for Accolade.

// TimingOptions are the settings of a run with a timing.
type TimingOptions struct {
	// File is the timing: SRT, WebVTT, Audacity labels, CSV, or a timing
	// layer (.json) written with -to timing.
	File string
	// FPS is the frame rate of the timecodes (timecode.ParseRate; 24 if "").
	FPS string
	// Cue is the cue number pattern (report.DefaultCuePattern if "").
	Cue string
	// Reel is how long a reel runs ("" one reel): 20m, 1200, 00:20:00:00.
	Reel string
	// MaxLine and MaxCPS are the subtitles' limits (0: 42 and 17).
	MaxLine int
	MaxCPS  float64
	// SDH matches action lines too (subtitles for the deaf and hard of
	// hearing describe sounds).
	SDH bool
	// Changed puts the lines the script has changed since they were shot
	// on the ADR sheet (report.TimingOptions.MarkChanged).
	Changed bool
}

// The outputs of a run with a timing (-to): a report, subtitles, or the
// layer.
const (
	timingLayer = "timing"
	formatSRT   = "srt"
	formatVTT   = "vtt"
	formatJSON  = "json"
	formatCSV   = "csv"
)

// timingOutput is what -to (and the output's name) ask of a run with a
// timing: kind (report.KindADR, report.KindSpotting, srt, vtt, timing)
// and format (csv, html, pdf; srt, vtt; json). -to names those only, as
// a file's name would (adr.csv, film.srt): the file written is OUT (or
// -o), standard output without one.
func timingOutput(to, output string) (kind, format string, err error) {
	ext := func(name string) string { return strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".") }
	named := output != "" && output != "-"
	to = strings.ToLower(strings.TrimSpace(to))
	if to == "" {
		if !named {
			return "", "", errors.New("-timing writes what -to says: adr or spotting (.csv, .html, .pdf), srt, vtt or timing")
		}
		to = filepath.Base(output)
		if k, f, ok := subtitle(ext(to)); ok {
			return k, f, nil
		}
	}
	if k, f, ok := subtitle(to); ok {
		return k, f, nil
	}
	if !strings.Contains(to, ".") {
		if slices.Contains(report.TimingKinds, to) {
			f := formatCSV
			if named && slices.Contains(timingTables, ext(output)) {
				f = ext(output)
			}
			return to, f, nil
		}
		return "", "", fmt.Errorf("-to %s: with -timing, choose from adr, spotting (.csv, .html, .pdf), srt, vtt, timing", to)
	}
	return dottedOutput(to)
}

// timingTables are the formats a timing report is written in.
var timingTables = []string{formatCSV, internal.FormatHTML, internal.FormatPDF}

// subtitle is the kind and format of a subtitle (or layer) output's name.
func subtitle(f string) (kind, format string, ok bool) {
	switch f {
	case formatSRT, formatVTT:
		return f, f, true
	case formatJSON, timingLayer:
		return timingLayer, formatJSON, true
	}
	return "", "", false
}

// dottedOutput is timingOutput of a -to as a file's name: adr.csv,
// film.adr.html; film.srt.
func dottedOutput(to string) (kind, format string, err error) {
	parts := strings.Split(to, ".")
	e := parts[len(parts)-1]
	for _, p := range parts[:len(parts)-1] {
		if slices.Contains(report.TimingKinds, p) {
			if !slices.Contains(timingTables, e) {
				return "", "", fmt.Errorf("-to %s: a %s is written as csv, html or pdf", to, p)
			}
			return p, e, nil
		}
	}
	if k, f, ok := subtitle(e); ok {
		return k, f, nil
	}
	return "", "", fmt.Errorf("-to %s: with -timing, choose from adr, spotting (.csv, .html, .pdf), srt, vtt, timing", to)
}

// timingRun reads the timing of a run, and matches it to the script;
// what the timing has that is not a timed line as it should be, too.
func timingRun(o Options, screenplay lex.Screenplay) (*timing.Result, []timing.Malformed, timecode.Rate, error) {
	t := o.Timing
	rate := timecode.R24
	if t.FPS != "" {
		var err error
		if rate, err = timecode.ParseRate(t.FPS); err != nil {
			return nil, nil, rate, err
		}
	}
	f, err := os.Open(t.File)
	if err != nil {
		return nil, nil, rate, err
	}
	defer f.Close()
	if strings.EqualFold(filepath.Ext(t.File), ".json") {
		l, lerr := timing.ReadLayer(f)
		if lerr != nil {
			return nil, nil, rate, fmt.Errorf("%s: %w", t.File, lerr)
		}
		if r, rerr := timecode.ParseRate(l.Rate); t.FPS == "" && rerr == nil {
			rate = r
		}
		return timing.Resolve(l, timing.NewScript(screenplay, l.SDH)), nil, rate, nil // (its fragments are of those words)
	}
	es, bad, err := timing.Read(f, t.File, "", rate)
	if err != nil {
		return nil, nil, rate, fmt.Errorf("%s: %w", t.File, err)
	}
	return timing.Align(timing.NewScript(screenplay, t.SDH), es), bad, rate, nil
}

// reelLength reads -reel: a length (20m, 1h, 90s), seconds (1200), or a
// timecode at the rate (00:20:00:00).
func reelLength(s string, r timecode.Rate) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	if d, err := time.ParseDuration(s); err == nil {
		return d, nil
	}
	if d, err := timecode.ParseAny(s, r); err == nil {
		return d, nil
	}
	return 0, fmt.Errorf("-reel %s: give a length (20m), seconds (1200) or a timecode (00:20:00:00)", s)
}

// matchSummary says how the timing matched the script: how many lines
// of each kind, and the script lines cut, the ambiguous and added ones;
// first what of the timing was not read as it should be (bad).
func matchSummary(w io.Writer, name string, res *timing.Result, bad []timing.Malformed) {
	for _, b := range bad {
		fmt.Fprintf(w, "%s: %s\n", filepath.Base(name), b)
	}
	count := map[timing.Quality]int{}
	for _, m := range res.Matches {
		count[m.Quality]++
	}
	var parts []string
	for _, q := range []timing.Quality{timing.Exact, timing.Near, timing.Ambiguous, timing.Added} {
		if count[q] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", count[q], q))
		}
	}
	cut := "script lines cut"
	if len(res.Cut) == 1 {
		cut = "script line cut"
	}
	fmt.Fprintf(w, "%s: %d timed lines: %s; %d %s\n", filepath.Base(name), len(res.Entries), strings.Join(parts,
		", "), len(res.Cut), cut)
	for i, m := range res.Matches {
		e := res.Entries[i]
		switch m.Quality {
		case timing.Ambiguous:
			fmt.Fprintf(w, "  ambiguous at %s, in the script %d times: %q\n", timecode.Clock(e.Start, ','),
				len(m.Candidates), oneLine(e.Text))
		case timing.Added:
			fmt.Fprintf(w, "  added at %s: %q\n", timecode.Clock(e.Start, ','), oneLine(e.Text))
		}
	}
	for _, u := range res.Cut {
		un := res.Script.Units[u]
		where := ""
		if un.Source > 0 {
			where = fmt.Sprintf(" (line %d)", un.Source)
		}
		who := un.Speaker
		if who != "" {
			who += ": "
		}
		fmt.Fprintf(w, "  cut%s: %s%q\n", where, who, oneLine(un.Text))
	}
}

// writeTiming writes what a run with a timing asks (timingOutput).
func writeTiming(o Options, conf rules.TOMLConf, screenplay lex.Screenplay) error {
	kind, format, err := timingOutput(o.timingTo, o.Output)
	if err != nil {
		return err
	}
	if o.Output != "-" && o.Output != "" && filepath.Clean(o.Output) == filepath.Clean(o.Timing.File) {
		return fmt.Errorf("%s is the timing: give another output (-o)", o.Output)
	}
	res, bad, rate, err := timingRun(o, screenplay)
	if err != nil {
		return err
	}
	reel, err := reelLength(o.Timing.Reel, rate)
	if err != nil {
		return err
	}
	matchSummary(log.Writer(), o.Timing.File, res, bad)
	write := func(w io.Writer) error {
		switch kind {
		case formatSRT, formatVTT:
			subs, problems := res.Subtitles(timing.SubtitleOptions{MaxLine: o.Timing.MaxLine, MaxCPS: o.Timing.MaxCPS})
			for _, p := range problems {
				log.Print(p)
			}
			if kind == formatSRT {
				return timing.WriteSRT(w, subs)
			}
			return timing.WriteVTT(w, subs)
		case timingLayer:
			return res.Layer(o.Timing.File, rate.String()).Write(w)
		}
		t, terr := report.TimingTable(kind, res, report.TimingOptions{Rate: rate, CuePattern: o.Timing.Cue, ReelLength: reel,
			MarkChanged: o.Timing.Changed})
		if terr != nil {
			return terr
		}
		return writeTimingTable(w, o, conf, t, format, rate)
	}
	out, closeOut, err := openOutput(o)
	if err != nil {
		return err
	}
	if err := write(out); err != nil {
		return errors.Join(err, closeOut())
	}
	return closeOut()
}

// writeTimingTable writes a timing report as format: csv, html or pdf.
func writeTimingTable(w io.Writer, o Options, conf rules.TOMLConf, t report.Table, format string,
	rate timecode.Rate) error {
	if t.Kind == report.KindADR && len(t.Rows) == 0 {
		log.Printf("no line is marked for ADR: a reason column (CSV) marks one, and so does a line the script has changed; " +
			"-to spotting lists them all")
	}
	title := t.Title
	if o.Input != "" && o.Input != "-" {
		title += ": " + filepath.Base(o.Input)
	}
	switch format {
	case internal.FormatHTML:
		return report.WriteHTML(w, title, timingNote(rate, o.Timing.File), t)
	case internal.FormatPDF:
		return writeADRPDF(w, o, conf, t, title)
	}
	return t.WriteCSV(w)
}

// timingNote is the line under a timing report's title: the timing and
// the frame rate.
func timingNote(r timecode.Rate, file string) string {
	return fmt.Sprintf("Timing: %s, at %s fps", filepath.Base(file), r)
}

// writeADRPDF writes a timing report as a page in the ADR layout
// (report.ADRScript, the adr preset; -e names another), on o's paper.
func writeADRPDF(w io.Writer, o Options, conf rules.TOMLConf, t report.Table, title string) error {
	if o.Elements == "" || o.Elements == rules.ScreenplayPreset {
		o.Elements = report.ADRPreset
	}
	if _, ok := conf.Elements[o.Elements]; !ok {
		return fmt.Errorf("no element settings %q in %s or the presets", o.Elements, o.ConfigFile)
	}
	pw, err := pdfWriter(o, conf)
	if err != nil {
		return err
	}
	pw.TitlePage, pw.SceneNumbers = nil, ""
	data, err := pw.Render(report.ADRScript(t, title))
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}
