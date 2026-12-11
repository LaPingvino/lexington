// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package report

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/timecode"
	"github.com/LaPingvino/lexington/timing"
)

// The reports of a script with a timing (package timing): the ADR cue
// sheet, the lines to record again, and the spotting list, every line of
// the cut. There is no ADR standard, only a convention studios trade as
// spreadsheets: these columns, a cue number per line, the times as SMPTE
// timecodes at the film's frame rate.
const (
	KindADR      = "adr"
	KindSpotting = "spotting"
)

// TimingKinds are the reports of a timing, in the order they are
// offered.
var TimingKinds = []string{KindADR, KindSpotting}

// TimingColumns are the ADR cue sheet's and the spotting list's
// columns, in this order: in, out and duration as timecodes (the
// duration without its zero hours and minutes), the line as the cut has
// it and as the script has it now, the reason it is recorded again,
// notes, and a take column to fill in on the stage; match (the CSV's
// only) says how the line was found in the script.
var TimingColumns = []Column{
	{Key: "cue", Title: "Cue"},
	{Numeric: true, Key: "reel", Title: "Reel"},
	{Key: "character", Title: titleCharacter},
	{Numeric: true, Key: "in", Title: "In"},
	{Numeric: true, Key: "out", Title: "Out"},
	{Numeric: true, Key: "duration", Title: "Duration"},
	{Key: "line_as_shot", Title: "Line as shot"},
	{Key: "line_to_record", Title: "Line to record"},
	{Key: "reason", Title: "Reason"},
	{Key: "notes", Title: "Notes"},
	{Key: "take", Title: "Take"},
	{Key: "match", Title: "Match", Data: true},
}

const titleCharacter = "Character"

// The columns' places in a row.
const (
	ColCue = iota
	ColReel
	ColCharacter
	ColIn
	ColOut
	ColDuration
	ColAsShot
	ColToRecord
	ColReason
	ColNotes
	ColTake
	ColMatch
)

// DefaultCuePattern is how cues are numbered when TimingOptions say
// nothing: the character's initials, the reel, the line's number for
// that character in that reel (JOH 2-014).
const DefaultCuePattern = "{initials} {reel}-{n:03}"

// ReasonChanged is the reason of a line whose words the script has
// changed since it was shot, when the timing gives none: it is to be
// recorded as the script has it now.
const ReasonChanged = "line changed"

// TimingOptions are how a timing's report is numbered and shown.
type TimingOptions struct {
	// Rate is the frame rate of the timecodes (24 fps if not set).
	Rate timecode.Rate
	// CuePattern numbers the cues (DefaultCuePattern if ""): text with
	// slots {initials} (JOHN: JOH; MARY ANN: MA), {name}, {reel} and
	// {n}, the line's number among those the rest of the pattern gives
	// the same text (the character's in the reel, for the default), {n:03}
	// with zeros to three digits.
	CuePattern string
	// ReelLength is how long a reel runs, the first from 0; 0 for all
	// in one reel.
	ReelLength time.Duration
	// MarkChanged gives a line the script has changed since it was shot
	// (a near match) the reason ReasonChanged when the timing gives none,
	// so it goes on the ADR sheet. Off by default: with a transcription
	// (Whisper and the like) as the timing, near matches are mostly the
	// transcription's own slips, not changed lines.
	MarkChanged bool
}

// TimingTable is the report kind (KindADR, KindSpotting) of a timing
// matched to a script: the spotting list a row for each entry, in the
// order of their times; the ADR sheet those with a reason (the timing's,
// or, with MarkChanged, ReasonChanged for a line the script has
// changed). Cut lines are no
// rows: they are not in the film (Result.Cut).
func TimingTable(kind string, res *timing.Result, o TimingOptions) (Table, error) {
	t := Table{Kind: kind, Columns: TimingColumns}
	switch kind {
	case KindADR:
		t.Title = "ADR cue sheet"
	case KindSpotting:
		t.Title = "Spotting list"
	default:
		return Table{}, fmt.Errorf("no timing report %q: choose from %s", kind, strings.Join(TimingKinds, ", "))
	}
	if o.Rate.Num == 0 {
		o.Rate = timecode.R24
	}
	pattern := cmp.Or(o.CuePattern, DefaultCuePattern)
	order := make([]int, len(res.Entries))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(res.Entries[a].Start, res.Entries[b].Start) })
	counts := map[string]int{}
	for _, i := range order {
		row := timingRow(res, i, o)
		if kind == KindADR && row[ColReason].Text == "" {
			continue
		}
		row[ColCue] = text(cueNumber(pattern, row[ColCharacter].Text, int(row[ColReel].Value), counts))
		t.Rows = append(t.Rows, row)
	}
	return t, nil
}

// timingRow is entry i's row, its cue not numbered yet.
func timingRow(res *timing.Result, i int, o TimingOptions) []Cell {
	e, mt, sc := res.Entries[i], res.Matches[i], res.Script
	reason, notes := e.Reason, e.Notes
	character := timing.CueName(e.Speaker)
	toRecord := ""
	switch mt.Quality {
	case timing.Exact, timing.Near:
		toRecord = sc.Line(mt.Range)
		if character == "" {
			var names []string
			for _, u := range sc.UnitsIn(mt.Range) {
				if n := sc.Units[u].Speaker; n != "" && !slices.Contains(names, n) {
					names = append(names, n)
				}
			}
			character = strings.Join(names, " / ")
		}
		if o.MarkChanged && mt.Quality == timing.Near && reason == "" {
			reason = ReasonChanged
		}
	case timing.Ambiguous:
		notes = join(notes, fmt.Sprintf("in the script %d times", len(mt.Candidates)))
	case timing.Added:
		notes = join(notes, "not in the script")
	}
	in, out := timecode.At(e.Start, o.Rate), timecode.At(e.End, o.Rate)
	reel := 1
	if o.ReelLength > 0 {
		reel = 1 + int(e.Start/o.ReelLength)
	}
	dur := out.Sub(in)
	return []Cell{
		{},
		num(reel),
		text(character),
		{Text: in.String(), Value: float64(in.Frame)},
		{Text: out.String(), Value: float64(out.Frame)},
		{Text: shortDuration(dur, o.Rate), Value: float64(dur)},
		text(strings.Join(strings.Fields(e.Text), " ")),
		text(toRecord),
		text(reason),
		text(notes),
		text(""),
		text(string(mt.Quality)),
	}
}

// join is a note after the notes there are (once: a sheet read back as
// the timing has it already).
func join(a, b string) string {
	if a == "" || strings.Contains(a, b) {
		return cmp.Or(a, b)
	}
	return a + "; " + b
}

// shortDuration is a length in frames as a timecode without its zero
// hours and minutes: 02:12 (two seconds, twelve frames), 1:02:12.
func shortDuration(frames int64, r timecode.Rate) string {
	if frames < 0 {
		frames = 0
	}
	b := r.Base
	f, s, m, h := frames%b, frames/b%60, frames/b/60%60, frames/b/3600
	switch {
	case h > 0:
		return fmt.Sprintf("%d:%02d:%02d:%02d", h, m, s, f)
	case m > 0:
		return fmt.Sprintf("%d:%02d:%02d", m, s, f)
	}
	return fmt.Sprintf("%02d:%02d", s, f)
}

// The slots of a cue pattern.
const (
	slotInitials = "initials"
	slotName     = "name"
	slotReel     = "reel"
	slotN        = "n"
)

var cueSlot = regexp.MustCompile(`\{(` + strings.Join([]string{slotInitials, slotName, slotReel, slotN}, "|") +
	`)(?::(0?)(\d+))?\}`)

// cueNumber fills a cue pattern for a line; counts are the lines
// numbered so far, by the text of the pattern without {n}.
func cueNumber(pattern, character string, reel int, counts map[string]int) string {
	fill := func(withN bool, n int) string {
		return cueSlot.ReplaceAllStringFunc(pattern, func(s string) string {
			m := cueSlot.FindStringSubmatch(s)
			var v string
			switch m[1] {
			case slotInitials:
				v = Initials(character)
			case slotName:
				v = character
			case slotReel:
				v = strconv.Itoa(reel)
			case slotN:
				if !withN {
					return "\x00"
				}
				v = strconv.Itoa(n)
			}
			if w, err := strconv.Atoi(m[3]); err == nil && len(v) < w {
				pad := " "
				if m[2] == "0" {
					pad = "0"
				}
				v = strings.Repeat(pad, w-len(v)) + v
			}
			return v
		})
	}
	key := fill(false, 0)
	counts[key]++
	return strings.TrimSpace(fill(true, counts[key]))
}

// Initials are a character's letters for a cue number: a one-word name's
// first three letters (JOHN: JOH), else each word's first (MARY ANN: MA),
// in capitals; "" for none.
func Initials(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	var b strings.Builder
	switch len(words) {
	case 0:
		return ""
	case 1:
		for i, r := range []rune(words[0]) {
			if i == 3 {
				break
			}
			b.WriteRune(r)
		}
	default:
		for _, w := range words {
			r := []rune(w)
			b.WriteRune(r[0])
		}
	}
	return strings.ToUpper(b.String())
}

// ADRPreset is the page layout of an ADR sheet (rules/presets/adr.toml).
const ADRPreset = "adr"

// ADRScript is an ADR sheet's (or a spotting list's) table as a script
// to print in the ADR layout (ADRPreset), the table and the page one
// thing shown two ways: a cue a row read across, its cue and timecodes
// the shot (action lines), its character and line to record the speech
// (the line as shot under it, in brackets, when it differs), its reason,
// notes and take the transitions after it; under a heading of the title,
// and one for each reel when there are several.
func ADRScript(t Table, title string) lex.Screenplay {
	var s lex.Screenplay
	add := func(typ lex.ElementType, text string) {
		s = append(s, lex.Line{Type: typ, Contents: text})
	}
	if title != "" {
		add(lex.TypeSection, "# "+title)
		add(lex.TypeEmpty, "")
	}
	reels := map[string]bool{}
	for _, r := range t.Rows {
		reels[r[ColReel].Text] = true
	}
	reel := ""
	for _, r := range t.Rows {
		if len(reels) > 1 && r[ColReel].Text != reel {
			reel = r[ColReel].Text
			add(lex.TypeSection, "## REEL "+reel)
			add(lex.TypeEmpty, "")
		}
		add(lex.TypeAction, cmp.Or(r[ColCue].Text, "—"))
		add(lex.TypeAction, "IN  "+r[ColIn].Text)
		add(lex.TypeAction, "OUT "+r[ColOut].Text)
		add(lex.TypeAction, "DUR "+r[ColDuration].Text)
		add(lex.TypeSpeaker, cmp.Or(r[ColCharacter].Text, "?"))
		line, shot := r[ColToRecord].Text, r[ColAsShot].Text
		add(lex.TypeDialog, cmp.Or(line, shot))
		if line != "" && shot != "" && line != shot {
			add(lex.TypeParen, "(shot: "+shot+")")
		}
		for _, n := range []string{r[ColReason].Text, r[ColNotes].Text} {
			if n != "" {
				add(lex.TypeTrans, n)
			}
		}
		add(lex.TypeTrans, "TAKE "+cmp.Or(r[ColTake].Text, "____"))
		add(lex.TypeEmpty, "")
	}
	return s
}
