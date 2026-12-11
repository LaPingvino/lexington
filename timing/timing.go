// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

// Package timing reads the timing of a cut, the lines as spoken with
// their times, from the files people have it in, and ties it to a
// script's lines (docs: Accolade's TIMING.md):
//
//   - SRT, as every subtitle tool, YouTube and Whisper write it; a
//     speaker as "JOHN: …" or two speakers' lines each after a dash;
//   - WebVTT, a speaker as <v John>;
//   - Audacity's and Tenacity's labels: start⇥end⇥label, in seconds;
//   - CSV: start,end,text[,character][,reason][,notes], a header row
//     naming the columns (in, out, line, speaker, … as well) or not.
//
// All of them are read into one model, a list of Entry: a stretch of
// time and what is said in it, by whom, and an ADR reason and notes
// where the file has them. A cue with two speakers' lines (SRT's
// dashes, WebVTT's two voices) is two entries with the same times;
// the writers put them back in one cue.
package timing

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/LaPingvino/lexington/timecode"
)

// Entry is a timed line: from Start to End (clock times from the start
// of the film), its text (lines joined by a line break), who says it,
// and, for ADR, why it is to be recorded again and notes.
type Entry struct {
	Start, End time.Duration
	Text       string
	Speaker    string
	Reason     string
	Notes      string
	// ID is the cue's identifier in its file (SRT's number, a WebVTT
	// cue's id, a CSV's cue column), "" for none.
	ID string
}

// entryJSON is an Entry as JSON has it: times as WebVTT writes them.
type entryJSON struct {
	Start   string `json:"start"`
	End     string `json:"end"`
	Text    string `json:"text"`
	Speaker string `json:"speaker,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Notes   string `json:"notes,omitempty"`
	ID      string `json:"id,omitempty"`
}

// MarshalJSON writes the entry with its times as HH:MM:SS.mmm.
func (e Entry) MarshalJSON() ([]byte, error) {
	return json.Marshal(entryJSON{timecode.Clock(e.Start, '.'), timecode.Clock(e.End, '.'),
		e.Text, e.Speaker, e.Reason, e.Notes, e.ID})
}

// UnmarshalJSON reads what MarshalJSON writes.
func (e *Entry) UnmarshalJSON(b []byte) error {
	var j entryJSON
	if err := json.Unmarshal(b, &j); err != nil {
		return err
	}
	start, err := timecode.ParseClock(j.Start)
	if err != nil {
		return err
	}
	end, err := timecode.ParseClock(j.End)
	if err != nil {
		return err
	}
	*e = Entry{start, end, j.Text, j.Speaker, j.Reason, j.Notes, j.ID}
	return nil
}

// Malformed is what a timing file has that is not a timed line as it
// should be: a cue left out (no timing line to read, no text), or one
// kept with its fault (it ends before it starts). The readers say each,
// as matching says the lines added and cut, and read on.
type Malformed struct {
	Line int    // the line it is at in the file (a cue's first), from 1
	What string // what is wrong, and what was done with it
	Text string // its text, "" for none
}

func (m Malformed) String() string {
	if m.Text == "" {
		return fmt.Sprintf("line %d: %s", m.Line, m.What)
	}
	return fmt.Sprintf("line %d: %s: %q", m.Line, m.What, strings.ReplaceAll(m.Text, "\n", " / "))
}

// faults collects a file's Malformed.
type faults []Malformed

func (f *faults) add(line int, what, text string) {
	*f = append(*f, Malformed{line, what, text})
}

// times notes a timing that ends before it starts (kept: it is still a
// line, said somewhere about then).
func (f *faults) times(line int, start, end time.Duration, text string) {
	if end < start {
		f.add(line, fmt.Sprintf("ends (%s) before it starts (%s); kept", timecode.Clock(end, ','),
			timecode.Clock(start, ',')), text)
	}
}

// Duration is how long the entry lasts.
func (e Entry) Duration() time.Duration { return e.End - e.Start }

// The formats, by the names Read and Format take.
const (
	FormatSRT    = "srt"
	FormatVTT    = "vtt"
	FormatLabels = "labels"
	FormatCSV    = "csv"
)

// FormatOf is the format a file's name says (.srt, .vtt, .csv, .tsv;
// .txt is Audacity's labels), "" if it says none.
func FormatOf(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".srt":
		return FormatSRT
	case ".vtt", ".webvtt":
		return FormatVTT
	case ".csv", ".tsv":
		return FormatCSV
	case ".txt", ".labels":
		return FormatLabels
	}
	return ""
}

// Sniff is the format the content says: WEBVTT at the top, a line with
// --> (SRT), lines of two numbers and a label between tabs (labels),
// else CSV.
func Sniff(data []byte) string {
	t := bytes.TrimLeft(bytes.TrimPrefix(data, []byte("\uFEFF")), " \t\r\n")
	switch {
	case bytes.HasPrefix(t, []byte("WEBVTT")):
		return FormatVTT
	case bytes.Contains(t, []byte("-->")):
		return FormatSRT
	case labelLine.Match(firstLine(t)):
		return FormatLabels
	}
	return FormatCSV
}

func firstLine(b []byte) []byte {
	if i := bytes.IndexByte(b, '\n'); i >= 0 {
		return bytes.TrimRight(b[:i], "\r")
	}
	return b
}

var labelLine = regexp.MustCompile(`^-?\d+(\.\d+)?\t-?\d+(\.\d+)?(\t|$)`)

// Read reads a timing file in its format: the name's (FormatOf), else
// the content's (Sniff); format names it when not "". SMPTE times in a
// CSV are read at rate r. What it reads that is not a timed line as it
// should be is Malformed, each said and the rest read.
func Read(r io.Reader, name, format string, rate timecode.Rate) ([]Entry, []Malformed, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, err
	}
	data = bytes.TrimPrefix(data, []byte("\uFEFF"))
	if format == "" {
		format = FormatOf(name)
	}
	if format == "" {
		format = Sniff(data)
	}
	switch format {
	case FormatSRT:
		return ReadSRT(bytes.NewReader(data))
	case FormatVTT:
		return ReadVTT(bytes.NewReader(data))
	case FormatLabels:
		return ReadLabels(bytes.NewReader(data))
	case FormatCSV:
		return ReadCSV(bytes.NewReader(data), rate)
	}
	return nil, nil, fmt.Errorf("no timing format %q: choose from srt, vtt, labels, csv", format)
}

// block is a text's lines between blank lines, and the line it starts
// at (from 1).
type block struct {
	line  int
	lines []string
}

// blocks are a text's blocks of lines between blank lines, line ends
// and a byte order mark aside.
func blocks(r io.Reader) ([]block, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	var out []block
	var cur []string
	first := true
	n, at := 0, 0
	for sc.Scan() {
		n++
		line := strings.TrimRight(sc.Text(), "\r")
		if first {
			line, first = strings.TrimPrefix(line, "\uFEFF"), false
		}
		if strings.TrimSpace(line) == "" {
			if len(cur) > 0 {
				out, cur = append(out, block{at, cur}), nil
			}
			continue
		}
		if len(cur) == 0 {
			at = n
		}
		cur = append(cur, line)
	}
	if len(cur) > 0 {
		out = append(out, block{at, cur})
	}
	return out, sc.Err()
}

// cueTimes reads a cue's timing line, "start --> end" and WebVTT's
// settings after it.
func cueTimes(line string) (start, end time.Duration, ok bool) {
	a, b, found := strings.Cut(line, "-->")
	if !found {
		return 0, 0, false
	}
	fs := strings.Fields(b)
	if len(fs) == 0 {
		return 0, 0, false
	}
	start, err1 := timecode.ParseClock(a)
	end, err2 := timecode.ParseClock(fs[0])
	return start, end, err1 == nil && err2 == nil
}

// ReadSRT reads SubRip subtitles: each cue a number, a timing line
// (00:00:01,000 --> 00:00:02,500) and its text; tags (<i>, <font …>,
// {\an8}) are left out. A cue whose lines begin with a dash is each
// speaker's line an entry; a line "NAME: …" (the name in capitals)
// gives the speaker. A block without a timing line it reads, and a cue
// without text, are left out, each Malformed.
func ReadSRT(r io.Reader) ([]Entry, []Malformed, error) {
	bs, err := blocks(r)
	if err != nil {
		return nil, nil, err
	}
	var out []Entry
	var bad faults
	for _, blk := range bs {
		b, i, id := blk.lines, 0, ""
		if len(b) > 1 && !strings.Contains(b[0], "-->") {
			id, i = strings.TrimSpace(b[0]), 1
		}
		out = cue(out, &bad, blk.line, id, b[i], b[i+1:], false)
	}
	return out, bad, nil
}

// cue adds a cue's entries to out, from its timing line and its text
// lines, noting what is wrong with it in bad.
func cue(out []Entry, bad *faults, line int, id, timing string, text []string, vtt bool) []Entry {
	start, end, ok := cueTimes(timing)
	if !ok {
		bad.add(line, fmt.Sprintf("no timing line (start --> end) but %q; left out", timing),
			strings.Join(text, "\n"))
		return out
	}
	es := speakers(start, end, id, text, vtt)
	if len(es) == 0 {
		bad.add(line, fmt.Sprintf("a cue (%s) without text; left out", strings.TrimSpace(timing)), "")
		return out
	}
	bad.times(line, start, end, es[0].Text)
	return append(out, es...)
}

// ReadVTT reads WebVTT: the header, then cues (an id or not, a timing
// line with its settings, the text); NOTE, STYLE and REGION blocks are
// passed over. A voice, <v John> or <v.loud John>, is the speaker; a cue
// with two voices is two entries. Other tags are left out, character
// references read. A block that is none of those and has no timing
// line it reads, and a cue without text, are left out, each Malformed.
func ReadVTT(r io.Reader) ([]Entry, []Malformed, error) {
	bs, err := blocks(r)
	if err != nil {
		return nil, nil, err
	}
	var out []Entry
	var bad faults
	for k, blk := range bs {
		b := blk.lines
		if k == 0 && strings.HasPrefix(b[0], "WEBVTT") {
			continue
		}
		if head := strings.Fields(b[0] + " "); len(head) > 0 && !strings.Contains(b[0], "-->") &&
			slices.Contains([]string{"NOTE", "STYLE", "REGION"}, head[0]) {
			continue
		}
		i, id := 0, ""
		if !strings.Contains(b[0], "-->") {
			if len(b) < 2 {
				bad.add(blk.line, "no timing line (start --> end); left out", b[0])
				continue
			}
			id, i = strings.TrimSpace(b[0]), 1
		}
		out = cue(out, &bad, blk.line, id, b[i], b[i+1:], true)
	}
	return out, bad, nil
}

var (
	voiceTag  = regexp.MustCompile(`<v(?:\.[^ \t>]*)?[ \t]+([^>]*)>`)
	anyTag    = regexp.MustCompile(`</?[A-Za-z][^>]*>|<\d[\d:.]*>`)
	assTag    = regexp.MustCompile(`\{\\[^}]*\}`)
	nameColon = regexp.MustCompile(`^([\p{Lu}][\p{Lu}\p{M}0-9 .'’-]{0,40}?)(?: \([^)]*\))?:\s+(.+)$`)
)

// speakers are a cue's entries: one, or one per speaker when its lines
// start with dashes or (WebVTT) with voices of their own.
func speakers(start, end time.Duration, id string, lines []string, vtt bool) []Entry {
	type part struct{ speaker, text string }
	var parts []part
	for _, l := range lines {
		speaker := ""
		if m := voiceTag.FindStringSubmatch(l); m != nil {
			speaker = strings.TrimSpace(m[1])
		}
		text := clean(l, vtt)
		dash := strings.HasPrefix(text, "-") && !strings.HasPrefix(text, "--")
		if dash {
			text = strings.TrimSpace(text[1:])
		}
		if speaker == "" {
			if m := nameColon.FindStringSubmatch(text); m != nil && hasLetters(m[1]) {
				speaker, text = strings.TrimSpace(m[1]), m[2]
			}
		}
		switch {
		case len(parts) == 0, dash, speaker != "" && speaker != parts[len(parts)-1].speaker:
			parts = append(parts, part{speaker, text})
		default: // the line goes on the one before
			p := &parts[len(parts)-1]
			p.text += "\n" + text
		}
	}
	var out []Entry
	for _, p := range parts {
		if strings.TrimSpace(p.text) == "" {
			continue
		}
		out = append(out, Entry{Start: start, End: end, Text: p.text, Speaker: p.speaker, ID: id})
	}
	return out
}

func hasLetters(s string) bool {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			n++
		}
	}
	return n >= 2
}

// clean is a cue line's text: tags out, character references read
// (WebVTT's; SRT has none but &amp; does no harm).
func clean(l string, vtt bool) string {
	l = assTag.ReplaceAllString(l, "")
	l = anyTag.ReplaceAllString(l, "")
	if vtt || strings.Contains(l, "&") {
		l = strings.NewReplacer("&lrm;", "", "&rlm;", "", "&nbsp;", " ").Replace(l)
		l = html.UnescapeString(l)
	}
	return strings.TrimSpace(l)
}

// ReadLabels reads Audacity's (and Tenacity's) labels: a line a label,
// start⇥end⇥text in seconds; the spectral lines (\ before them) are
// passed over. A label "NAME: …" gives the speaker. A label without
// text is left out, Malformed.
func ReadLabels(r io.Reader) ([]Entry, []Malformed, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	var out []Entry
	var bad faults
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimRight(sc.Text(), "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "\\") {
			continue
		}
		fs := strings.SplitN(line, "\t", 3)
		if len(fs) < 2 {
			return nil, nil, fmt.Errorf("label line %d: no start⇥end⇥text in %q", n, line)
		}
		start, err1 := timecode.ParseClock(fs[0])
		end, err2 := timecode.ParseClock(fs[1])
		if err := errors.Join(err1, err2); err != nil {
			return nil, nil, fmt.Errorf("label line %d: %w", n, err)
		}
		text := ""
		if len(fs) == 3 {
			text = strings.TrimSpace(fs[2])
		}
		if text == "" {
			bad.add(n, "a label without text; left out", "")
			continue
		}
		e := Entry{Start: start, End: end, Text: text}
		if m := nameColon.FindStringSubmatch(text); m != nil && hasLetters(m[1]) {
			e.Speaker, e.Text = strings.TrimSpace(m[1]), m[2]
		}
		bad.times(n, start, end, text)
		out = append(out, e)
	}
	return out, bad, sc.Err()
}

// The fields a CSV's columns fill.
const (
	fieldStart = iota
	fieldEnd
	fieldText
	fieldSpeaker
	fieldReason
	fieldNotes
	fieldID
	fieldCount
)

// csvColumns are the names a CSV's header may give its columns, by the
// field they fill (lower case, spaces, dashes and underscores left out).
var csvColumns = [fieldCount][]string{
	fieldStart: {"start", "in", "begin", "from", "starttime", "timecodein", "tcin", "recordin", "recin", "srcin",
		"time", "timecode"},
	fieldEnd: {"end", "out", "stop", "to", "endtime", "timecodeout", "tcout", "recordout", "recout", "srcout"},
	fieldText: {"text", "line", "dialogue", "dialog", "subtitle", "caption", "words", "transcript",
		"lineasshot", "content"},
	fieldSpeaker: {"character", "speaker", "name", "who", "role", "voice", "actor"},
	fieldReason:  {"reason", "adrreason", "why"},
	fieldNotes:   {"notes", "note", "comment", "comments", "remarks"},
	fieldID:      {"cue", "id", "number", "no", "#", "cuenumber"},
}

// csvPlain are the columns of a CSV without a header row:
// start,end,text,character,reason,notes.
var csvPlain = [fieldCount]int{0, 1, 2, 3, 4, 5, -1}

// columnOf is the field a header's name fills, -1 for none.
func columnOf(name string) int {
	k := strings.ToLower(strings.NewReplacer(" ", "", "_", "", "-", "", ".", "").Replace(strings.TrimSpace(name)))
	for field, names := range csvColumns {
		if slices.Contains(names, k) {
			return field
		}
	}
	return -1
}

// csvHeader is the columns a CSV's first row names, if it is a header:
// one that names a start and an end column.
func csvHeader(row []string) (cols [fieldCount]int, ok bool) {
	for i := range cols {
		cols[i] = -1
	}
	for i, f := range row {
		if c := columnOf(f); c >= 0 && cols[c] < 0 {
			cols[c] = i
		}
	}
	return cols, cols[fieldStart] >= 0 && cols[fieldEnd] >= 0
}

// ReadCSV reads a table of timed lines: comma, semicolon or tab
// separated. A first row whose fields name a start and an end column
// (start, in, begin, tc in …; end, out …) is the header, and the other
// columns are found by their names too (text, line, dialogue;
// character, speaker; reason; notes; cue, id); without one the columns
// are start,end,text,character,reason,notes. Times are clock times
// (00:00:01,500, 00:01.5, seconds) or SMPTE timecodes at rate r. A row
// without text is Malformed: left out, or kept when it has a reason or
// notes (a breath, a line still to write).
func ReadCSV(r io.Reader, rate timecode.Rate) ([]Entry, []Malformed, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, err
	}
	data = bytes.TrimPrefix(data, []byte("\uFEFF"))
	cr := csv.NewReader(bytes.NewReader(data))
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	cr.Comma = delimiter(firstLine(data))
	var rows [][]string
	var lines []int // each row's line in the file
	for {
		row, rerr := cr.Read()
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return nil, nil, rerr
		}
		line, _ := cr.FieldPos(0)
		rows, lines = append(rows, row), append(lines, line)
	}
	cols := csvPlain
	if len(rows) > 0 {
		if named, ok := csvHeader(rows[0]); ok {
			cols, rows, lines = named, rows[1:], lines[1:]
		}
	}
	var out []Entry
	var bad faults
	for n, row := range rows {
		get := func(c int) string {
			if i := cols[c]; i >= 0 && i < len(row) {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
		if strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		start, err1 := timecode.ParseAny(get(fieldStart), rate)
		end, err2 := timecode.ParseAny(get(fieldEnd), rate)
		if err := errors.Join(err1, err2); err != nil {
			return nil, nil, fmt.Errorf("CSV row %d: %w", n+1, err)
		}
		e := Entry{Start: start, End: end, Text: get(fieldText), Speaker: get(fieldSpeaker),
			Reason: get(fieldReason), Notes: get(fieldNotes), ID: get(fieldID)}
		if e.Text == "" {
			if e.Reason == "" && e.Notes == "" {
				bad.add(lines[n], "a row without text; left out", "")
				continue
			}
			bad.add(lines[n], "a row without text; kept for its reason and notes", e.Reason)
		}
		bad.times(lines[n], start, end, e.Text)
		out = append(out, e)
	}
	return out, bad, nil
}

// delimiter is the separator a CSV's first line uses most: a tab, a
// semicolon or a comma.
func delimiter(line []byte) rune {
	best, n := ',', bytes.Count(line, []byte(","))
	for _, c := range []rune{';', '\t'} {
		if k := bytes.Count(line, []byte(string(c))); k > n {
			best, n = c, k
		}
	}
	return best
}

// cues are entries grouped as a file's cues: those in a row with the
// same times are one cue (two speakers' lines).
func cues(es []Entry) [][]Entry {
	var out [][]Entry
	for _, e := range es {
		if n := len(out); n > 0 && out[n-1][0].Start == e.Start && out[n-1][0].End == e.End {
			out[n-1] = append(out[n-1], e)
			continue
		}
		out = append(out, []Entry{e})
	}
	return out
}

// WriteSRT writes entries as SubRip, numbered from 1: entries in a row
// with the same times one cue, each speaker's line after a dash.
func WriteSRT(w io.Writer, es []Entry) error {
	bw := bufio.NewWriter(w)
	for i, c := range cues(es) {
		if i > 0 {
			fmt.Fprint(bw, "\n")
		}
		fmt.Fprintf(bw, "%d\n%s --> %s\n", i+1, timecode.Clock(c[0].Start, ','), timecode.Clock(c[0].End, ','))
		for _, e := range c {
			text := e.Text
			if len(c) > 1 {
				text = "- " + text
			}
			fmt.Fprint(bw, text+"\n")
		}
	}
	return bw.Flush()
}

// WriteVTT writes entries as WebVTT: the speaker as a voice (<v Name>),
// entries in a row with the same times one cue, a line each; an entry's
// ID as its cue's.
func WriteVTT(w io.Writer, es []Entry) error {
	bw := bufio.NewWriter(w)
	fmt.Fprint(bw, "WEBVTT\n")
	esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	for _, c := range cues(es) {
		fmt.Fprint(bw, "\n")
		if id := c[0].ID; id != "" && !strings.Contains(id, "-->") && !strings.Contains(id, "\n") {
			fmt.Fprint(bw, id+"\n")
		}
		fmt.Fprintf(bw, "%s --> %s\n", timecode.Clock(c[0].Start, '.'), timecode.Clock(c[0].End, '.'))
		for _, e := range c {
			text := esc.Replace(e.Text)
			if e.Speaker != "" {
				text = "<v " + esc.Replace(e.Speaker) + ">" + text
			} else if len(c) > 1 {
				text = "- " + text
			}
			fmt.Fprint(bw, text+"\n")
		}
	}
	return bw.Flush()
}
