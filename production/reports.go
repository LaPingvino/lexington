// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package production

import (
	"bytes"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/lexington/report"
)

// Reports are a script's production reports: its report with the
// breakdown's tags (ReportWith) and the shoot days, each kind
// (report.Kinds, report.KindSheets, KindElements, KindOneLiner,
// KindDOOD) a table, and the PDFs Lexington draws of some.
type Reports struct {
	Report    report.Report
	Breakdown report.Breakdown // the tags, for the breakdown's reports
	Schedule  report.Schedule  // the shoot days, for the schedule's reports
	// Lost is how many tags were not found; Tags how many were, and
	// TagScenes the scenes they are in.
	Lost, Tags, TagScenes int
	// Lang is the script's language (the one-liner's words), Title its
	// name without its extension, Paper the page as laid out.
	Lang, Title, Paper string
}

// ReportKinds are the reports with the breakdown and the schedule, in
// the order they are offered: the script's, then the production's.
var ReportKinds = append(append([]string{}, report.Kinds...),
	report.KindSheets, report.KindElements, report.KindOneLiner, report.KindDOOD)

// MakeReports are the reports made of r (the script's, laid out as
// printed) with the breakdown f's tags found in t (ps: t.Place(f)) and
// the schedule s placed in st (p: s.Place(st)).
func MakeReports(r report.Report, f *Breakdown, t *Text, ps []Placed, s *Schedule, st *Text, p Placement) Reports {
	var rd Reports
	rd.Report, rd.Breakdown = ReportWith(f, ps, t, r)
	scenes := map[int]bool{}
	for _, x := range ps {
		switch {
		case x.Lost:
			rd.Lost++
		case x.Scene >= 0:
			rd.Tags++
			scenes[x.Scene] = true
		}
	}
	rd.TagScenes = len(scenes)
	rd.Schedule = s.ReportSchedule(p, ReportScenes(st, &rd.Report))
	return rd
}

// Table is a report as a table: the breakdown's made with the tags, the
// schedule's with the shoot days.
func (rd *Reports) Table(kind string) (report.Table, error) {
	switch kind {
	case report.KindSheets:
		return rd.Breakdown.SheetTable(rd.Report.Sheets(rd.Breakdown)), nil
	case report.KindElements:
		return rd.Report.ElementTable(rd.Breakdown), nil
	case report.KindOneLiner:
		return rd.Report.OneLinerTable(rd.Breakdown, rd.Schedule, report.StripOptions{Lang: rd.Lang}), nil
	case report.KindDOOD:
		return rd.Report.DOODTable(rd.Breakdown, rd.Schedule), nil
	}
	return rd.Report.Table(kind)
}

// DrawsPDF tells whether Lexington draws kind's PDF (the others are
// tables printed as a web page).
func DrawsPDF(kind string) bool {
	switch kind {
	case report.KindSheets, report.KindOneLiner, report.KindDOOD:
		return true
	}
	return false
}

// PDF is Lexington's PDF of kind (DrawsPDF), and its drawing.
func (rd *Reports) PDF(kind string) ([]byte, canvas.Drawing, error) {
	var b bytes.Buffer
	var d canvas.Drawing
	var err error
	switch kind {
	case report.KindSheets:
		d, err = report.DrawSheetsPDF(&b, rd.Title, rd.Report.Sheets(rd.Breakdown), rd.Paper)
	case report.KindOneLiner:
		d, err = report.DrawOneLinerPDF(&b, rd.Title, rd.Report, rd.Breakdown, rd.Schedule,
			report.StripOptions{Lang: rd.Lang}, rd.Paper)
	default:
		d, err = report.DrawDOODPDF(&b, rd.Title, rd.Report, rd.Breakdown, rd.Schedule, rd.Paper)
	}
	return b.Bytes(), d, err
}
