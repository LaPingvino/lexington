package rules

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/lexington/lex"
)

// Reading a scene heading by its slots. A language reads a heading by
// its scene words (Scenes: Fountain's INT. KITCHEN - DAY, the word its
// {io}, the rest up to its last dash its {place}, the words after the
// dash its {time}) or by its patterns (Headings, in the grammar of
// heading.go). The parser asks whether a line is a heading (IsHeading,
// through fountain.Dialect); a format that prints a heading's parts
// apart asks what they are (HeadingSlots). Both read by the same
// patterns, compiled once per language.

// A headingReader is a language's heading patterns ready to read lines
// with.
type headingReader struct {
	lang     Language
	patterns []*regexp.Regexp
	maxWord  int // the longest scene word, in bytes
}

var headingReaders sync.Map // a language's heading words and patterns, as text, to its *headingReader

// reader is the language's heading reader.
func (l Language) reader() *headingReader {
	var b strings.Builder
	for _, part := range [][]string{l.Scenes, l.Headings, l.Settings, l.Times} {
		b.WriteString(strings.Join(part, "\x1f"))
		b.WriteByte(0)
	}
	key := b.String()
	if v, ok := headingReaders.Load(key); ok {
		if r, ok := v.(*headingReader); ok {
			return r
		}
	}
	r := &headingReader{lang: l}
	for _, p := range l.Headings {
		if re := headingPattern(p, l); re != nil {
			r.patterns = append(r.patterns, re)
		}
	}
	for _, w := range l.Scenes {
		r.maxWord = max(r.maxWord, len(strings.ToUpper(w)))
	}
	headingReaders.Store(key, r)
	return r
}

// Squash is a word to compare: in capitals, its spaces one, dots kept.
func Squash(s string) string { return strings.ToUpper(strings.Join(strings.Fields(s), " ")) }

// Squashed is Squash(s), and where each of its bytes came from in s:
// at[k] is the byte of s its k-th byte was written for (a space for the
// run of spaces it stands for), at[len] the end of s's last word.
func Squashed(s string) (string, []int) {
	var b strings.Builder
	var at []int
	space, end := -1, 0
	for i, r := range s {
		if unicode.IsSpace(r) {
			if space < 0 && b.Len() > 0 {
				space = i
			}
			continue
		}
		if space >= 0 {
			b.WriteByte(' ')
			at = append(at, space)
			space = -1
		}
		u := string(unicode.ToUpper(r))
		b.WriteString(u)
		for range len(u) {
			at = append(at, i)
		}
		end = i + len(string(r))
	}
	return b.String(), append(at, end)
}

// StartsScene reports whether row starts with a scene heading's word,
// followed by a space or a dot, or by anything when the word ends in a
// sign (Japanese headings: ○喫茶店).
func StartsScene(row, word string) bool {
	if strings.HasPrefix(row, word+" ") || strings.HasPrefix(row, word+".") {
		return true
	}
	last, _ := utf8.DecodeLastRuneInString(word)
	return word != "" && !unicode.IsLetter(last) && !unicode.IsDigit(last) && last != '.' && strings.HasPrefix(row, word)
}

// SplitBrackets is text and what is in the brackets at its end ("ANNA
// (V.O.)": "ANNA", "V.O."; "张三（画外音）": "张三", "画外音"; "駅（朝）": "駅",
// "朝"), "" for none.
func SplitBrackets(s string) (string, string) {
	s = strings.TrimSpace(s)
	for _, br := range [][2]string{{"(", ")"}, {"（", "）"}, {"[", "]"}, {"【", "】"}} {
		if strings.HasSuffix(s, br[1]) {
			if i := strings.LastIndex(s, br[0]); i > 0 {
				return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+len(br[0]) : len(s)-len(br[1])])
			}
		}
	}
	return s, ""
}

// numberSlot is what a scene number in a heading pattern is: digits
// (Western, Arabic, Persian, Chinese), letters after them or before
// them (15B, A15, 15AA, 15aA, AB15: a locked script's scenes put in
// between, lex.NumberStyle).
const numberSlot = `[A-Za-z]{0,4}[0-9٠-٩۰-۹零〇一二三四五六七八九十百]+[A-Za-z]{0,4}`

// headingPattern is a heading pattern as a regular expression over a
// line in capitals, nil for one that cannot be read: the pattern, or it
// with slots left out (PatternVariants: "场景2 厨房 内", no time).
func headingPattern(p string, l Language) *regexp.Regexp {
	var alts []string
	for _, v := range PatternVariants(p) {
		alts = append(alts, HeadingRegexp(v, l))
	}
	re, err := regexp.Compile(`^(?:` + strings.Join(alts, "|") + `)\s*$`)
	if err != nil {
		return nil
	}
	return re
}

// HeadingRegexp is one heading pattern as a regular expression's body
// over a line in capitals (Squash), each slot a group of its name.
func HeadingRegexp(p string, l Language) string { return headingRegexp(p, l, false) }

// headingRegexp is HeadingRegexp; loose, its {time} any text (a time a
// format printed that is none of the language's words: MOVING, LATER;
// English has none) and its {place} as long as it can be, as Fountain
// reads a heading up to its last dash (ST. LOUIS HOTEL. NIGHT.).
func headingRegexp(p string, l Language, loose bool) string {
	for _, sep := range []string{"-", "–", "—", "/"} { // the separator takes its spaces
		p = strings.ReplaceAll(strings.ReplaceAll(p, " "+sep, sep), sep+" ", sep)
	}
	var b strings.Builder
	for _, pt := range ParsePattern(p) {
		if pt.Slot != "" {
			re := slotRegexp(pt.Slot, l)
			switch {
			case loose && pt.Slot == SlotTime:
				re = slotRegexp(SlotPlace, l)
			case loose && pt.Slot == SlotPlace:
				re = `\S.*`
			}
			b.WriteString(`(?P<` + pt.Slot + `>` + re + `)`)
			continue
		}
		for _, r := range pt.Text {
			switch {
			case unicode.IsSpace(r):
				b.WriteString(`\s+`)
			case r == '-' || r == '–' || r == '—':
				b.WriteString(`\s*[-–—]\s*`)
			case r == '/':
				b.WriteString(`\s*/\s*`)
			default:
				b.WriteString(regexp.QuoteMeta(string(unicode.ToUpper(r))))
			}
		}
	}
	return b.String()
}

// slotRegexp is what a slot of a heading pattern reads: a number, one of
// the language's words for inside and outside or for the time of day
// (with its dot or without), or any text (a place not starting with a
// space).
func slotRegexp(slot string, l Language) string {
	words := func(ws ...[]string) string {
		var alts []string
		for _, list := range ws {
			for _, w := range list {
				if w = strings.TrimSuffix(strings.TrimSpace(w), "."); w != "" {
					alts = append(alts, regexp.QuoteMeta(Squash(w)))
				}
			}
		}
		if len(alts) == 0 {
			return `(?:\x00)` // matches nothing
		}
		return `(?:` + strings.Join(alts, "|") + `)\.?`
	}
	switch slot {
	case SlotNumber:
		return numberSlot
	case SlotIO:
		return words(l.Settings, l.Scenes)
	case SlotTime:
		return words(l.Times)
	case SlotPlace:
		return `\S.*?`
	}
	return `.*?`
}

// HasHeadingPatterns tells whether the language has heading patterns
// that read.
func (l Language) HasHeadingPatterns() bool { return len(l.reader().patterns) > 0 }

// maxHeading is how long (in bytes) a line read as a heading by a
// pattern can be: a paragraph is none, and is not read through for one
// on every key.
const maxHeading = 240

// IsHeading tells whether a line (forced or not: a leading . is no
// word) is a scene heading by the language's words or patterns.
func (l Language) IsHeading(row string) bool {
	r := l.reader()
	row = strings.TrimSpace(row)
	// a scene word is at the start: only so much of the line is read
	head := row
	if len(head) > r.maxWord+8 {
		head = head[:r.maxWord+8]
	}
	upper := strings.ToUpper(head)
	for _, w := range l.Scenes {
		if StartsScene(upper, w) {
			return true
		}
	}
	if len(r.patterns) == 0 || len(row) > maxHeading {
		return false // a paragraph is no heading
	}
	upper = strings.ToUpper(row)
	bare := Squash(endNumber.ReplaceAllString(upper, ""))
	for _, re := range r.patterns {
		if re.MatchString(bare) {
			return true
		}
	}
	return false
}

// numberedPattern tells whether a heading pattern with a number reads
// upper: such a pattern's parts go before a scene word's (Korean's
// "S#14. 거실 (밤)" is scene 14, not the place "14. 거실" after S#).
func (r *headingReader) numberedPattern(upper string) bool {
	for _, re := range r.patterns {
		if m := re.FindStringSubmatch(upper); m != nil {
			if i := re.SubexpIndex(SlotNumber); i >= 0 && strings.TrimSpace(m[i]) != "" {
				return true
			}
		}
	}
	return false
}

// HeadingSlots are a scene heading's parts by the slot they are in
// (Slots: "io", "place", "time", "n", "any"), as typed, and whether
// the line reads as a heading: by the language's words or patterns
// (IsHeading), or forced (a leading dot). A heading by a scene word has
// the word as its io, the rest up to its last dash as its place and
// what follows the dash as its time (INT. KITCHEN - DAY); a forced one
// without a word is read so too, without an io (.THE ROOF - NIGHT). One
// by a pattern has the slots of the pattern that reads it. The notes at
// its end are no slot's; a #12# before them is its n where it has none
// of its own.
func (l Language) HeadingSlots(line string) (map[string]string, bool) {
	body := strings.TrimSpace(line)
	forced := strings.HasPrefix(body, ".") && !strings.HasPrefix(body, "..")
	if !forced && !l.IsHeading(body) {
		return nil, false
	}
	return l.readHeading(strings.TrimPrefix(body, "."), forced).values, true
}

// A headingReading is a heading read by its slots.
type headingReading struct {
	words  []PatternPart     // its words: the slots read and the text between them, as typed (FillParts)
	values map[string]string // the slots' text, as typed
	tail   string            // what follows its words: " #12#" and its notes, as typed
	notes  string            // its notes at its end, as typed (" [[blue]]"): the tail without its #12#
}

// without is the heading with the slots keys left out of its words, with
// the text that joins each (FillParts); its number and notes stay.
func (h headingReading) without(keys ...string) string {
	values := maps.Clone(h.values)
	for _, k := range keys {
		delete(values, k)
	}
	return FillParts(h.words, values) + h.tail
}

// A slotSpan is where a slot's text is in a heading's words (bytes).
type slotSpan struct {
	slot       string
	start, end int
}

// readHeading is a heading's text (without the dot that forces it) read
// by its slots (HeadingSlots); forced, it is a heading whatever its
// first word.
func (l Language) readHeading(body string, forced bool) headingReading {
	r := l.reader()
	body = strings.TrimSpace(body)
	h := headingReading{values: map[string]string{}}
	if at := lex.EndNotes(body); at >= 0 {
		body, h.tail = body[:at], body[at:]
		h.notes = h.tail
	}
	if m := endNumber.FindStringIndex(body); m != nil {
		num := strings.TrimSpace(body[m[0]:])
		body, h.tail = body[:m[0]], " "+num+h.tail
		h.values[SlotNumber] = strings.Trim(num, "#")
	}
	body = strings.TrimSpace(body)
	up, at := Squashed(body)
	spans, ok := r.byWord(up, forced)
	if !ok {
		spans = r.byPattern(up)
	}
	// the spans in the words as typed, in their order
	for i, s := range spans {
		spans[i].start, spans[i].end = at[s.start], at[s.end]
	}
	slices.SortFunc(spans, func(a, b slotSpan) int { return cmp.Compare(a.start, b.start) })
	from := 0
	for _, s := range spans {
		v := strings.TrimSpace(body[s.start:s.end])
		if v == "" || s.start < from {
			continue
		}
		s.start += strings.Index(body[s.start:s.end], v)
		if s.start > from {
			h.words = append(h.words, PatternPart{Text: body[from:s.start]})
		}
		h.words = append(h.words, PatternPart{Slot: s.slot})
		h.values[s.slot] = v
		from = s.start + len(v)
	}
	if from < len(body) {
		h.words = append(h.words, PatternPart{Text: body[from:]})
	}
	return h
}

// byWord are a heading's slots by its scene word, in its words in
// capitals (up): the word its io, the rest up to its last dash its
// place, the words after the dash its time (or in brackets at the end:
// ○駅（朝）). Forced, a heading is read so without a word, when no
// pattern reads it. Not ok when it is no heading by a word: a pattern
// reads it before (a number in it: Korean's "S#14. 거실 (밤)"), or it has
// none.
func (r *headingReader) byWord(up string, forced bool) ([]slotSpan, bool) {
	word := ""
	for _, w := range r.lang.Scenes {
		if StartsScene(up, w) && len(w) > len(word) {
			word = w
		}
	}
	if word == "" && (!forced || r.byPattern(up) != nil) || word != "" && r.numberedPattern(up) {
		return nil, false
	}
	var out []slotSpan
	from := 0
	if word != "" {
		from = len(strings.ToUpper(strings.TrimSuffix(word, ".")))
		if strings.HasPrefix(up[from:], ".") {
			from++
		}
		out = append(out, slotSpan{SlotIO, 0, from})
	}
	return append(out, r.placeAndTime(up, from)...), true
}

// placeAndTime are the place and the time of a heading by a scene word,
// in its words in capitals (up) from byte from on: the words up to its
// last dash and after it, else the words before a time in brackets at
// its end (○駅（朝）), else all of them the place.
func (r *headingReader) placeAndTime(up string, from int) []slotSpan {
	rest := up[from:]
	cut, at := -1, ""
	for _, dash := range []string{" - ", " – ", " — ", " -- "} {
		if i := strings.LastIndex(rest, dash); i > cut {
			cut, at = i, dash
		}
	}
	if cut >= 0 {
		return []slotSpan{{SlotPlace, from, from + cut}, {SlotTime, from + cut + len(at), len(up)}}
	}
	place, time := SplitBrackets(rest)
	if time != "" && slices.ContainsFunc(r.lang.Times, func(t string) bool { return Squash(t) == time }) {
		start, at := from+strings.Index(rest, place), strings.LastIndex(up, time)
		return []slotSpan{{SlotPlace, start, start + len(place)}, {SlotTime, at, at + len(time)}}
	}
	return []slotSpan{{SlotPlace, from, len(up)}}
}

// byPattern are a heading's slots by the first of the language's
// patterns that reads its words in capitals (up), one that reads a
// number in it before one without ("3. रसोई/दिन/अंदर" is scene 3 in रसोई,
// not in "3. रसोई"); nil for none.
func (r *headingReader) byPattern(up string) []slotSpan {
	var first []slotSpan
	for _, re := range r.patterns {
		m := re.FindStringSubmatchIndex(up)
		if m == nil {
			continue
		}
		var spans []slotSpan
		numbered := false
		for i, name := range re.SubexpNames() {
			if s, e := m[2*i], m[2*i+1]; name != "" && s >= 0 && strings.TrimSpace(up[s:e]) != "" {
				spans = append(spans, slotSpan{name, s, e})
				numbered = numbered || name == SlotNumber
			}
		}
		if numbered {
			return spans
		}
		if first == nil {
			first = spans
		}
	}
	return first
}

// Unprinted is a heading a format printed by its pattern (Format.Pattern)
// as the script has it: read by the pattern, or by it with slots left
// out (PatternVariants), its {time} one of the language's words or else
// any text, and written by the language's HeadingForm (Fountain's INT.
// KITCHEN - DAY), its number as #12# at its end where the form has no
// {n} (the number the pattern printed, or the #12# the line has: a
// number an importer read from the margins). {any} is the heading as
// typed. Not ok, the line as it is, when the pattern does not read it,
// or reads none of the heading's parts: a line that is no heading by
// the pattern is left to the importer's reading.
func (l Language) Unprinted(line, pattern string) (string, bool) {
	if len(l.Scenes) == 0 && len(l.Headings) == 0 {
		l = english()
	}
	body := strings.TrimSpace(line)
	notes := ""
	if at := lex.EndNotes(body); at >= 0 {
		body, notes = body[:at], body[at:]
	}
	number := ""
	if m := endNumber.FindStringIndex(body); m != nil {
		number = strings.Trim(strings.TrimSpace(body[m[0]:]), "#")
		body = strings.TrimSpace(body[:m[0]])
	}
	values, ok := l.readPrinted(body, pattern)
	if !ok {
		return line, false
	}
	if values[SlotNumber] == "" {
		values[SlotNumber] = number
	}
	return l.headingOf(values) + notes, true
}

// readPrinted are the slots of a heading's words (body) a pattern
// printed, read by the pattern with the most of its slots first
// (PatternVariants), each with the language's words, then with any;
// not ok when none reads it, or reads none of the heading's parts.
func (l Language) readPrinted(body, pattern string) (map[string]string, bool) {
	up, at := Squashed(body)
	for _, v := range PatternVariants(pattern) {
		for _, loose := range []bool{false, true} {
			re, err := regexp.Compile(`^` + headingRegexp(v, l, loose) + `\s*$`)
			if err != nil {
				continue
			}
			m := re.FindStringSubmatchIndex(up)
			if m == nil {
				continue
			}
			values := map[string]string{}
			for i, name := range re.SubexpNames() {
				if s, e := m[2*i], m[2*i+1]; name != "" && s >= 0 {
					if v := strings.TrimSpace(body[at[s]:at[e]]); v != "" {
						values[name] = v
					}
				}
			}
			ok := values[SlotIO] != "" || values[SlotPlace] != "" || values[SlotTime] != "" || values[SlotAny] != ""
			return values, ok
		}
	}
	return nil, false
}

// headingOf is a heading written by the language's HeadingForm from a
// heading's slots, its number as #12# at its end where the form has
// none; {any}, the heading as typed, as it is.
func (l Language) headingOf(values map[string]string) string {
	form := l.HeadingForm()
	text := ""
	if v := values[SlotAny]; v != "" {
		text = v
		if h, ok := l.HeadingSlots(v); ok && h[SlotNumber] != "" {
			return text
		}
	} else {
		text = FillPattern(form, values)
		if slices.Contains(PatternSlots(form), SlotNumber) {
			return text
		}
	}
	if n := values[SlotNumber]; n != "" {
		text += " #" + n + "#"
	}
	return text
}
