// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package cli

import (
	"errors"
	"fmt"
	"io"
	"log"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/production"
	"github.com/LaPingvino/lexington/report"
	"github.com/LaPingvino/lexington/rules"
)

// The production's reports, as Accolade's Reports… makes them (package
// production): the script's report with the breakdown's tags, the
// characters introduced in capitals in the action as their scenes' cast,
// and the shoot days. The breakdown and the schedule are an .accolade's
// (assets/production/breakdown.json and schedule.json), else Beat's tags
// in a Fountain script's data block; a script with neither still has its
// cast. -report breakdown (the breakdown sheets), elements, oneliner,
// dood and ics are these; scenes, locations, characters and cast are
// made with the introduced cast too, when the input is Fountain.

// kindICS is -report ics: the shoot days as an iCalendar file.
const kindICS = "ics"

// productionKinds are the reports of the breakdown and the schedule.
var productionKinds = []string{report.KindSheets, report.KindElements, report.KindOneLiner, report.KindDOOD, kindICS}

// reportKinds are -report's kinds, in the order the help lists them.
func reportKinds() []string {
	return append(slices.Clone(report.Kinds), productionKinds...)
}

// readsProduction tells whether a run reads the input's breakdown and
// schedule: a report, or an FDX or Celtx written from an .accolade.
func readsProduction(o Options) bool {
	if o.Report != "" {
		return true
	}
	return o.src != nil && o.Breakdown == nil && (o.To == internal.FormatFDX || o.To == formatCeltx)
}

// keepScript keeps a Fountain input's text for its breakdown (o.script)
// when the run reads it, and gives the input to read on.
func keepScript(o *Options, in io.Reader) (io.Reader, error) {
	if !readsProduction(*o) || o.From != internal.FormatFountain {
		return in, nil
	}
	data, err := io.ReadAll(in)
	if err != nil {
		return nil, err
	}
	o.script = string(data)
	return strings.NewReader(o.script), nil
}

// productionOf is the input's breakdown and schedule found in its text:
// the bundle's, else Beat's tags; empty ones for a script with neither
// (or an input not in Fountain).
func productionOf(o Options, conf rules.TOMLConf) (
	*production.Breakdown, *production.Schedule, *production.Text, error) {
	f, s := production.Breakdown{Version: 1}, production.Schedule{Version: 1}
	sc := production.ScriptOf(o.script, conf.Language(o.SceneIn))
	if o.src != nil {
		var err error
		if f, s, err = production.Read(o.src); err != nil {
			return nil, nil, nil, err
		}
	}
	if len(f.Tags) == 0 && strings.Contains(o.script, production.BeatMarker) {
		beat, _, err := production.BeatBreakdown(o.script, sc)
		if errors.Is(err, production.ErrBeatChanged) {
			log.Printf("%s: %v", filepath.Base(o.Input), err)
		}
		f = beat
	}
	return &f, &s, production.ReadText(o.script, sc), nil
}

// productionReports are the reports of the screenplay with the input's
// breakdown and schedule.
func productionReports(o Options, conf rules.TOMLConf, screenplay lex.Screenplay) (*production.Reports, error) {
	r, err := makeReport(o, conf, screenplay, report.Options{})
	if err != nil {
		return nil, err
	}
	f, s, bt, err := productionOf(o, conf)
	if err != nil {
		return nil, err
	}
	rd := production.MakeReports(r, f, bt, bt.Place(f), s, bt, s.Place(bt))
	rd.Lang, rd.Paper, rd.Title = o.SceneIn, pageFor(o), scriptTitle(o)
	return &rd, nil
}

// scriptTitle is the script's name without its extension ("" for
// standard input).
func scriptTitle(o Options) string {
	if o.Input == "" || o.Input == "-" {
		return ""
	}
	base := filepath.Base(strings.TrimRight(o.Input, `/\`))
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// writeProductionReport writes report kind as CSV, a page to print
// (-to html), a PDF (-to pdf: breakdown, oneliner, dood) or iCalendar
// (ics).
func writeProductionReport(o Options, rd *production.Reports, kind string) error {
	out, closeOut, err := openOutput(o)
	if err != nil {
		return err
	}
	write := func(w io.Writer) error {
		switch {
		case kind == kindICS:
			skipped, err := report.WriteICS(w, rd.Report, rd.Schedule, report.ICSOptions{Title: rd.Title})
			if skipped > 0 {
				log.Printf("%d shoot days without a date left out of the calendar", skipped)
			}
			return err
		case o.To == internal.FormatPDF:
			if !production.DrawsPDF(kind) {
				return fmt.Errorf("-report %s is not drawn as a PDF: -to html makes a page to print", kind)
			}
			data, _, err := rd.PDF(kind)
			if err == nil {
				_, err = w.Write(data)
			}
			return err
		}
		t, err := rd.Table(kind)
		if err != nil {
			return err
		}
		if o.To == internal.FormatHTML {
			return report.WriteHTML(w, reportTitle(o), "", t)
		}
		return t.WriteCSV(w)
	}
	if err := write(out); err != nil {
		return errors.Join(err, closeOut())
	}
	return closeOut()
}

// withBundleTags gives an FDX or Celtx written from an .accolade its
// breakdown's tags (production.ExportTags), as Accolade's export does:
// in an FDX the cast from the cues among them.
func withBundleTags(o *Options, conf rules.TOMLConf) error {
	if !readsProduction(*o) || o.Report != "" || o.script == "" {
		return nil
	}
	f, _, bt, err := productionOf(*o, conf)
	if err != nil || len(f.Elements) == 0 {
		return err
	}
	o.Breakdown, o.LineTags = production.ExportTags(f, bt, bt.Place(f), conf.Language(o.SceneIn), nil,
		o.To == internal.FormatFDX)
	return nil
}
