// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package timing

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Subtitles from a script and its timing: the script's text at the
// times the cut has, so a line corrected in the script is subtitled as
// corrected. A speech with a translation beside it (dual dialogue, one
// side's cue marked (TRANSLATION) or (SUBTITLE)) is subtitled with the
// translation, for the whole time its timed lines take. A line the
// script does not have (added, or ambiguous) keeps the timing's text.
// Each subtitle's text is broken into lines of at most the line length
// at spaces; a line that cannot be kept to it, more than two lines, and
// a subtitle that asks to be read faster than the reading speed are
// reported, never cut.

// SubtitleOptions are the limits a subtitle is checked against.
type SubtitleOptions struct {
	// MaxLine is the most characters a line takes (42 if 0).
	MaxLine int
	// MaxCPS is the most characters a second a subtitle asks to be read
	// at (17 if 0).
	MaxCPS float64
}

// The usual limits.
const (
	DefaultMaxLine = 42
	DefaultMaxCPS  = 17
)

// Problem is a subtitle over a limit.
type Problem struct {
	// Cue is the subtitle's number, from 1, as SRT numbers them.
	Cue   int
	Start time.Duration
	Kind  string // "length", "lines" or "speed"
	// Detail says by how much: "51 characters", "3 lines", "21.5
	// characters a second".
	Detail string
	Text   string
}

func (p Problem) String() string {
	return fmt.Sprintf("subtitle %d (%s): %s: %q", p.Cue, clockOf(p.Start), p.Detail, strings.ReplaceAll(p.Text, "\n", " / "))
}

func clockOf(d time.Duration) string {
	ms := d / time.Millisecond
	return fmt.Sprintf("%02d:%02d:%02d,%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}

// Subtitles are the result's entries as subtitles of the script's text
// (see above), and the subtitles over the limits.
func (r *Result) Subtitles(o SubtitleOptions) ([]Entry, []Problem) {
	if o.MaxLine <= 0 {
		o.MaxLine = DefaultMaxLine
	}
	if o.MaxCPS <= 0 {
		o.MaxCPS = DefaultMaxCPS
	}
	sc := r.Script
	var out []Entry
	lastTranslated := -1 // the unit the last subtitle translates
	for i, e := range r.Entries {
		mt := r.Matches[i]
		sub := Entry{Start: e.Start, End: e.End, Text: e.Text, Speaker: e.Speaker, ID: e.ID}
		if mt.Found() {
			us := sc.UnitsIn(mt.Range)
			sub.Text = sc.Line(mt.Range)
			if len(us) == 1 {
				u := sc.Units[us[0]]
				if u.Speaker != "" {
					sub.Speaker = u.Speaker
				}
				if u.Translation >= 0 {
					if us[0] == lastTranslated && len(out) > 0 {
						out[len(out)-1].End = max(out[len(out)-1].End, e.End)
						continue
					}
					sub.Text = sc.Units[u.Translation].Text
					lastTranslated = us[0]
					out = append(out, sub)
					continue
				}
			}
		}
		lastTranslated = -1
		out = append(out, sub)
	}
	var problems []Problem
	for i := range out {
		out[i].Text = Break(strings.Join(strings.Fields(out[i].Text), " "), o.MaxLine)
	}
	for n, c := range cues(out) {
		chars, lines := 0, 0
		var text []string
		for _, e := range c {
			text = append(text, e.Text)
			for _, l := range strings.Split(e.Text, "\n") {
				lines++
				k := utf8.RuneCountInString(l)
				chars += k
				if k > o.MaxLine {
					problems = append(problems, Problem{n + 1, c[0].Start, "length", fmt.Sprintf("a line of %d characters (%d at most)", k, o.MaxLine), l})
				}
			}
		}
		all := strings.Join(text, "\n")
		if lines > 2 {
			problems = append(problems, Problem{n + 1, c[0].Start, "lines", fmt.Sprintf("%d lines (2 at most)", lines), all})
		}
		if secs := c[0].Duration().Seconds(); secs > 0 {
			if cps := float64(chars) / secs; cps > o.MaxCPS+1e-9 {
				problems = append(problems, Problem{n + 1, c[0].Start, "speed", fmt.Sprintf("%.1f characters a second (%g at most)", cps, o.MaxCPS), all})
			}
		} else if chars > 0 {
			problems = append(problems, Problem{n + 1, c[0].Start, "speed", "no time to read it", all})
		}
	}
	return out, problems
}

// Break breaks a text into as few lines of at most max characters as
// it can, at spaces, the lines as even as it can make them; a word
// longer than max is a line of its own, longer.
func Break(text string, max int) string {
	words := strings.Fields(text)
	total := utf8.RuneCountInString(strings.Join(words, " "))
	if total <= max || len(words) < 2 {
		return strings.Join(words, " ")
	}
	fill := func(width int) []string {
		var lines []string
		cur := ""
		for _, w := range words {
			switch {
			case cur == "":
				cur = w
			case utf8.RuneCountInString(cur)+1+utf8.RuneCountInString(w) <= width:
				cur += " " + w
			default:
				lines, cur = append(lines, cur), w
			}
		}
		return append(lines, cur)
	}
	least := len(fill(max)) // the fewest lines it takes
	for width := (total + least - 1) / least; width <= max; width++ {
		if ls := fill(width); len(ls) <= least {
			return strings.Join(ls, "\n")
		}
	}
	return strings.Join(fill(max), "\n")
}
