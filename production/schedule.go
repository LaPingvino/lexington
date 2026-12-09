// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package production

import (
	"cmp"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/LaPingvino/lexington/lex"
	lexreport "github.com/LaPingvino/lexington/report"
)

// The shooting schedule (Accolade's docs/PRODUCTION.md §14, step 8): the
// shoot days in order, each with its date, call time and location notes
// and its scenes in shooting order; the scenes on no day are the
// unscheduled pool. Kept in assets/production/schedule.json, beside the
// script as the breakdown is, never in the text:
//
//	{"version": 1,
//	 "days": [{"id": "5f1c…", "date": "2026-12-01", "call": "07:00",
//	           "notes": "Kovač house, the kitchen",
//	           "strips": [{"scene": "12", "heading": "int kitchen night",
//	                       "start": "anna makes tea rain on the window",
//	                       "sum": "1c9e…", "set": "Blue"}]}],
//	 "pool": "location"}
//
// A strip is its scene, named as a breakdown tag's scene is (its written
// number, its heading's words and which of the scenes with that heading
// it is) and by its first words, so a scene keeps its strip when a scene
// is put before it, when its number is locked after scheduling, and when
// its heading changes. Its sum is the scene's words when it was put on
// the day (or checked): a scene changed since is flagged on its strip,
// with the revision it changed in. A strip whose scene is gone stays in
// the file, shown as lost.

// ScheduleName is the schedule's file in a bundle.
const ScheduleName = Dir + "schedule.json"

// Schedule is a schedule.json.
type Schedule struct {
	Version int   `json:"version"`
	Days    []Day `json:"days"`
	// Pool is how the unscheduled strips are sorted: "" script order,
	// "location", "cast".
	Pool string `json:"pool,omitempty"`
}

// Day is a shoot day.
type Day struct {
	ID     string  `json:"id"`
	Date   string  `json:"date,omitempty"` // 2006-01-02
	Call   string  `json:"call,omitempty"` // 07:00
	Notes  string  `json:"notes,omitempty"`
	Strips []Strip `json:"strips"`
}

// Strip is a scene on a day.
type Strip struct {
	SceneKey
	Start string `json:"start,omitempty"` // its first words after the heading, normalised
	Sum   string `json:"sum,omitempty"`   // its words when put on the day or checked
	Set   string `json:"set,omitempty"`   // the revision then (the open set, or the last issued)
}

// Time is the day's date (zero for none).
func (d Day) Time() time.Time {
	t, err := time.Parse("2006-01-02", d.Date)
	if err != nil {
		return time.Time{}
	}
	return t
}

// ParseSchedule reads a schedule.json (none: an empty schedule).
func ParseSchedule(data []byte) (Schedule, error) {
	f := Schedule{Version: 1}
	if len(data) == 0 {
		return f, nil
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return Schedule{Version: 1}, fmt.Errorf("%s: %w", ScheduleName, err)
	}
	return f, nil
}

// startWords is how many of a scene's first words a strip keeps.
const startWords = 8

// SceneBody are the words of scene sc after its heading's line, [i, j).
func (t *Text) SceneBody(sc int) (int, int) {
	lo, hi := t.SceneWords(sc)
	next := len(t.Runes)
	if l := t.Scenes[sc].Line + 1; l < len(t.LineStart) {
		next = t.LineStart[l]
	}
	for lo < hi && t.Words[lo].Start < next {
		lo++
	}
	return lo, hi
}

// SceneStart is a scene's first words, normalised.
func (t *Text) SceneStart(sc int) string {
	lo, hi := t.SceneBody(sc)
	var ws []string
	for i := lo; i < hi && len(ws) < startWords; i++ {
		ws = append(ws, t.Words[i].Norm)
	}
	return strings.Join(ws, " ")
}

// SceneSum is a scene's words, heading included, as a short hash: the
// same words (whatever the spaces and line breaks), the same sum.
func (t *Text) SceneSum(sc int) string {
	lo, hi := t.SceneWords(sc)
	return wordsSum(t.Scenes[sc].Key.Heading, t.Words[lo:hi])
}

// OldSceneSum is SceneSum as it was before the words left out notes and
// source links: a strip summed then is not changed if that matches.
func (t *Text) OldSceneSum(sc int) string {
	s := t.Scenes[sc]
	return wordsSum(s.Key.Heading, WordsIn(t.Runes, s.Start, min(s.End, len(t.Runes))))
}

func wordsSum(heading string, ws []Word) string {
	h := sha1.New()
	h.Write([]byte(heading))
	for _, w := range ws {
		h.Write([]byte{0})
		h.Write([]byte(w.Norm))
	}
	return fmt.Sprintf("%x", h.Sum(nil)[:8])
}

// StripOf is scene sc's strip as put on a day now, in revision set.
func (t *Text) StripOf(sc int, set string) Strip {
	return Strip{SceneKey: t.Scenes[sc].Key, Start: t.SceneStart(sc), Sum: t.SceneSum(sc), Set: set}
}

// Placement is a schedule found in a text: each day's strips' scenes
// (-1: lost), and each scene's day (-1: the pool).
type Placement struct {
	Days  [][]int
	DayOf []int
	At    []int // each scene's place in its day
	Lost  []Strip
	Dups  int // strips of a scene already on a day (left out)
}

// FindStrip finds a strip's scene among those not taken: by its number, else
// among the scenes with its heading (the one with its first words, else
// which of those it was), else the only one with its first words.
//
//nolint:gocyclo // moved from Accolade whole: one way after the other
func (t *Text) FindStrip(s Strip, taken []bool) int {
	free := func(i int) bool { return !taken[i] }
	if s.Scene != "" {
		for i, sc := range t.Scenes {
			if sc.Key.Scene == s.Scene && free(i) {
				return i
			}
		}
	}
	var same []int
	for i, sc := range t.Scenes {
		if sc.Key.Heading == s.Heading && free(i) && (s.Scene == "" || sc.Key.Scene == "" || sc.Key.Scene == s.Scene) {
			same = append(same, i)
		}
	}
	starts := func(list []int) []int {
		var out []int
		for _, i := range list {
			if s.Start != "" && t.SceneStart(i) == s.Start {
				out = append(out, i)
			}
		}
		return out
	}
	if m := starts(same); len(m) == 1 {
		return m[0]
	} else if len(m) > 1 {
		same = m
	} else if i := t.onlyStart(s, taken); i >= 0 {
		return i // its heading changed, and another has its old one
	}
	for _, i := range same {
		if t.Scenes[i].Key.Nth == s.Nth {
			return i
		}
	}
	if len(same) == 1 {
		return same[0]
	}
	// its heading changed: its first words, if no other scene starts so
	return t.onlyStart(s, taken)
}

// onlyStart is the only scene not taken that starts with the strip's
// first words (three at least), -1 none or several.
func (t *Text) onlyStart(s Strip, taken []bool) int {
	if len(strings.Fields(s.Start)) < 3 {
		return -1
	}
	found := -1
	for i := range t.Scenes {
		if !taken[i] && t.SceneStart(i) == s.Start {
			if found >= 0 {
				return -1
			}
			found = i
		}
	}
	return found
}

// Place finds the schedule's strips in the text.
func (f *Schedule) Place(t *Text) Placement {
	p := Placement{Days: make([][]int, len(f.Days)), DayOf: make([]int, len(t.Scenes)), At: make([]int, len(t.Scenes))}
	for i := range p.DayOf {
		p.DayOf[i] = -1
	}
	taken := make([]bool, len(t.Scenes))
	// numbered strips first: a number is surer than a heading
	type ref struct{ d, k int }
	var order []ref
	for d, day := range f.Days {
		p.Days[d] = make([]int, len(day.Strips))
		for k, s := range day.Strips {
			if s.Scene != "" {
				order = append(order, ref{d, k})
			}
		}
	}
	for d, day := range f.Days {
		for k, s := range day.Strips {
			if s.Scene == "" {
				order = append(order, ref{d, k})
			}
		}
	}
	for _, r := range order {
		s := f.Days[r.d].Strips[r.k]
		sc := t.FindStrip(s, taken)
		if sc < 0 {
			// a scene on a day already: the strip twice; else lost
			if t.FindStrip(s, make([]bool, len(t.Scenes))) >= 0 {
				p.Dups++
			} else {
				p.Lost = append(p.Lost, s)
			}
			p.Days[r.d][r.k] = -1
			continue
		}
		taken[sc] = true
		p.Days[r.d][r.k] = sc
	}
	for d, day := range p.Days {
		n := 0
		for _, sc := range day {
			if sc >= 0 {
				p.DayOf[sc], p.At[sc] = d, n
				n++
			}
		}
	}
	return p
}

// ScenesOf are a day's scenes found, in shooting order.
func (p Placement) ScenesOf(d int) []int {
	var out []int
	for _, sc := range p.Days[d] {
		if sc >= 0 {
			out = append(out, sc)
		}
	}
	return out
}

// ScheduleCount is how far the schedule is: the scenes on a day of those to
// shoot (OMITTED ones aside), and the days; with the scenes measured
// (eighths: by scene, nil not yet), their pages likewise.
type ScheduleCount struct {
	Scheduled, Total, Days  int
	Measured                bool
	ScheduledLength, Length lex.Eighths
}

func (p Placement) Count(t *Text, eighths []lex.Eighths) ScheduleCount {
	c := ScheduleCount{Days: len(p.Days), Measured: eighths != nil}
	for i, s := range t.Scenes {
		if s.Omitted {
			continue
		}
		var e lex.Eighths
		if i < len(eighths) && eighths[i] > 0 {
			e = eighths[i]
		}
		c.Total++
		c.Length += e
		if p.DayOf[i] >= 0 {
			c.Scheduled++
			c.ScheduledLength += e
		}
	}
	return c
}

// Unscheduled are the scenes on no day (OMITTED ones aside), in script order or
// sorted as the pool's sort says (Schedule.Pool) (strips: the report's, by scene; nil:
// script order).
func (f *Schedule) Unscheduled(t *Text, p Placement, strips []*lexreport.Strip) []int {
	var out []int
	for i, s := range t.Scenes {
		if !s.Omitted && p.DayOf[i] < 0 {
			out = append(out, i)
		}
	}
	SortStrips(out, f.Pool, strips)
	return out
}

// SortStrips sorts scenes (stable) by location (then INT/EXT, D/N) or by
// cast (the lowest cast numbers first: the lead's scenes together, then
// by location): the stripboard's one-click suggestions.
func SortStrips(scenes []int, by string, strips []*lexreport.Strip) {
	if by == "" || strips == nil {
		return
	}
	get := func(i int) *lexreport.Strip {
		if i < len(strips) && strips[i] != nil {
			return strips[i]
		}
		return &lexreport.Strip{}
	}
	first := map[string]int{} // a location's first place, so groups keep the script's order
	for k, i := range scenes {
		if _, ok := first[locKey(get(i).Location)]; !ok {
			first[locKey(get(i).Location)] = k
		}
	}
	byLoc := func(a, b *lexreport.Strip) int {
		return cmp.Or(cmp.Compare(first[locKey(a.Location)], first[locKey(b.Location)]),
			strings.Compare(a.IE(), b.IE()), strings.Compare(a.DN(), b.DN()))
	}
	slices.SortStableFunc(scenes, func(x, y int) int {
		a, b := get(x), get(y)
		if by == "cast" {
			if c := slices.Compare(castKey(a), castKey(b)); c != 0 {
				return c
			}
		}
		return byLoc(a, b)
	})
}

// castKey orders a strip by its cast: its numbers, none last.
func castKey(s *lexreport.Strip) []int {
	if len(s.CastNumbers) == 0 {
		return []int{1 << 30}
	}
	return s.CastNumbers
}

func locKey(s string) string { return strings.ToUpper(strings.Join(strings.Fields(s), " ")) }

// The schedule's changes. Each works on the file and the strips as found
// (p, of text t), and leaves the file to be written.

// NewDay adds a day at the end: the day after the last dated one, when
// there is one.
func (f *Schedule) NewDay() int {
	d := Day{ID: NewID()[:8], Strips: []Strip{}}
	for i := len(f.Days) - 1; i >= 0; i-- {
		if t := f.Days[i].Time(); !t.IsZero() {
			d.Date = t.AddDate(0, 0, 1).Format("2006-01-02")
			break
		}
	}
	f.Days = append(f.Days, d)
	return len(f.Days) - 1
}

// RemoveDay takes a day away; its strips go back to the pool.
func (f *Schedule) RemoveDay(d int) {
	if d >= 0 && d < len(f.Days) {
		f.Days = slices.Delete(f.Days, d, d+1)
	}
}

// Take takes scene sc's strip off its day (as found); it gives the strip
// it had (ok false: it was in the pool).
func (f *Schedule) Take(p Placement, sc int) (Strip, bool) {
	d := p.DayOf[sc]
	if d < 0 {
		return Strip{}, false
	}
	for k, x := range p.Days[d] {
		if x == sc {
			s := f.Days[d].Strips[k]
			f.Days[d].Strips = slices.Delete(f.Days[d].Strips, k, k+1)
			return s, true
		}
	}
	return Strip{}, false
}

// Move puts scene sc on day d (-1: the pool) before its at-th found strip
// (past the end: last). A strip moved keeps its sum and set (a change
// stays flagged); one from the pool gets the scene's as it is now.
func (f *Schedule) Move(t *Text, p Placement, sc, d, at int, set string) {
	if sc < 0 || sc >= len(t.Scenes) || d >= len(f.Days) {
		return
	}
	s, had := f.Take(p, sc)
	if !had {
		s = t.StripOf(sc, set)
	} else { // its scene as it is named now (a number locked since): its sum and set kept
		s.SceneKey, s.Start = t.Scenes[sc].Key, t.SceneStart(sc)
	}
	if d < 0 {
		return
	}
	// at counts the found strips: its index among all (the lost kept)
	strips := f.Days[d].Strips
	k, n := 0, 0
	day := p.Days[d]
	if p.DayOf[sc] == d { // taken out of this day: its place gone
		day = slices.DeleteFunc(slices.Clone(day), func(x int) bool { return x == sc })
	}
	for k = 0; k < len(day) && n < at; k++ {
		if day[k] >= 0 {
			n++
		}
	}
	k = min(k, len(strips))
	f.Days[d].Strips = slices.Insert(strips, k, s)
}

// Shift moves scene sc's strip one up (-1) or down (+1) in the board's
// order (the days one after the other, then the pool): over the strip
// next to it, or over a day break into the day before or after (from the
// pool's top up: to the last day's end; a day's last down into the next
// day's start, the last day's into the pool). It tells whether it moved.
func (f *Schedule) Shift(t *Text, p Placement, sc, dir int, set string, pool []int) bool {
	d := p.DayOf[sc]
	if d < 0 { // in the pool: up into the last day
		if dir < 0 && len(f.Days) > 0 && len(pool) > 0 && pool[0] == sc {
			last := len(f.Days) - 1
			f.Move(t, p, sc, last, len(p.ScenesOf(last)), set)
			return true
		}
		return false
	}
	day := p.ScenesOf(d)
	at := p.At[sc]
	switch {
	case dir < 0 && at > 0:
		f.Move(t, p, sc, d, at-1, set)
	case dir > 0 && at < len(day)-1:
		f.Move(t, p, sc, d, at+1, set)
	case dir < 0 && d > 0:
		f.Move(t, p, sc, d-1, len(p.ScenesOf(d-1)), set)
	case dir > 0 && d < len(f.Days)-1:
		f.Move(t, p, sc, d+1, 0, set)
	case dir > 0: // the last day's last: back to the pool
		f.Move(t, p, sc, -1, 0, set)
	default:
		return false
	}
	return true
}

// SortDay sorts a day's strips as SortStrips does (the lost kept last).
func (f *Schedule) SortDay(p Placement, d int, by string, strips []*lexreport.Strip) {
	if d < 0 || d >= len(f.Days) {
		return
	}
	scenes := p.ScenesOf(d)
	SortStrips(scenes, by, strips)
	byScene := map[int]Strip{}
	var lost []Strip
	for k, sc := range p.Days[d] {
		if sc >= 0 {
			byScene[sc] = f.Days[d].Strips[k]
		} else {
			lost = append(lost, f.Days[d].Strips[k])
		}
	}
	out := make([]Strip, 0, len(f.Days[d].Strips))
	for _, sc := range scenes {
		out = append(out, byScene[sc])
	}
	f.Days[d].Strips = append(out, lost...)
}

// Check takes a scene's change flag away: its strip gets the scene's
// words as they are now.
func (f *Schedule) Check(t *Text, p Placement, sc int, set string) {
	d := p.DayOf[sc]
	if d < 0 {
		return
	}
	for k, x := range p.Days[d] {
		if x == sc {
			f.Days[d].Strips[k] = t.StripOf(sc, set)
		}
	}
}

// Prune drops the strips of a scene on a day already (the second of
// two), keeping the lost.
func (f *Schedule) Prune(t *Text) {
	p := f.Place(t)
	for d := range f.Days {
		var keep []Strip
		for k, s := range f.Days[d].Strips {
			if p.Days[d][k] >= 0 || slices.Contains(p.Lost, s) {
				keep = append(keep, s)
			}
		}
		if keep == nil {
			keep = []Strip{}
		}
		f.Days[d].Strips = keep
	}
}

// Changed tells whether a scheduled scene's words changed since its
// strip was put on its day (or checked), and the revision set the strip
// was put on in ("" none: changed before
// any, or in no issue's marks).
func (f *Schedule) Changed(t *Text, p Placement, sc int) (bool, string) {
	d := p.DayOf[sc]
	if d < 0 {
		return false, ""
	}
	for k, x := range p.Days[d] {
		if x == sc {
			s := f.Days[d].Strips[k]
			return s.Sum != "" && s.Sum != t.SceneSum(sc) && s.Sum != t.OldSceneSum(sc), s.Set
		}
	}
	return false, ""
}

// SceneChangedIn is the latest revision set of a scene's lines (marks: all
// issues' marks, a line each) newer than since ("" none), in the order q.
func SceneChangedIn(t *Text, sc int, marks []string, since string, q lex.RevisionSequence) string {
	if len(marks) == 0 {
		return ""
	}
	from := t.Scenes[sc].Line
	to := len(t.LineStart)
	if sc+1 < len(t.Scenes) {
		to = t.Scenes[sc+1].Line
	}
	best, bestN := "", q.Index(since)
	for l := from; l < to && l < len(marks); l++ {
		if m := marks[l]; m != "" {
			if n := q.Index(m); n > bestN || (n < 0 && best == "") {
				best, bestN = m, max(n, bestN)
			}
		}
	}
	return best
}

// DayLength is a day's length: its scenes' eighths (eighths: by scene,
// -1 not measured yet).
func DayLength(scenes []int, eighths []lex.Eighths) lex.Eighths {
	var n lex.Eighths
	for _, sc := range scenes {
		if sc < len(eighths) && eighths[sc] > 0 {
			n += eighths[sc]
		}
	}
	return n
}

// ReportSchedule is the schedule as Lexington's reports take it: each day's
// scenes by their report Order (m: the text's scenes to the report's).
func (f *Schedule) ReportSchedule(p Placement, m []int) lexreport.Schedule {
	var s lexreport.Schedule
	for d, day := range f.Days {
		ld := lexreport.Day{ID: day.ID, Date: day.Time(), Call: day.Call, Notes: day.Notes}
		for _, sc := range p.ScenesOf(d) {
			if sc < len(m) && m[sc] >= 0 {
				ld.Scenes = append(ld.Scenes, m[sc]+1)
			}
		}
		s.Days = append(s.Days, ld)
	}
	return s
}
