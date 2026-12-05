package fountain

import (
	"bufio"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// Scene contains all the prefixes the scene detection looks for.
// This can be changed with the toml configuration in the rules package.
var Scene = []string{"INT", "EXT", "EST", "INT./EXT", "INT/EXT", "EXT/INT", "EXT./INT", "I/E"}

// AllCaps reports whether s is written in capitals: it has a capital and
// no small letters. Scripts without capitals (Hebrew, Arabic, Chinese)
// count as small letters, so their character cues are marked with @.
func AllCaps(s string) bool {
	return s == strings.ToUpper(s) && strings.IndexFunc(s, unicode.IsUpper) >= 0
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

// CheckScene determines if a row is a scene heading, by Scene's words.
func CheckScene(row string) (bool, string, string) {
	return checkSceneWith(row, Scene)
}

// checkSceneWith is CheckScene by the words scenes.
func checkSceneWith(row string, scenes []string) (bool, string, string) {
	upperRow := strings.ToUpper(row)

	// Check if any scene prefix matches
	_, found := internal.Find(scenes, func(prefix string) bool { return StartsScene(upperRow, prefix) })

	if found {
		return true, internal.ElementScene, upperRow
	}

	// Check for forced scene (starts with .)
	if strings.HasPrefix(row, ".") && !strings.HasPrefix(row, "..") {
		return true, "scene", row[1:]
	}

	return false, "scene", upperRow
}

// CheckCrow determines if a row is a transition or a centered text.
func CheckCrow(row string) (bool, string, string) {
	var crow bool
	var el string
	// leading spaces are not significant: an indented "> FADE OUT." is
	// still a forced transition
	row = strings.ToUpper(strings.TrimSpace(row))
	if strings.HasPrefix(row, ">") || strings.HasSuffix(row, " TO:") {
		crow = true
		el = "trans"
	}
	inner := strings.TrimPrefix(row, ">")
	if strings.HasPrefix(row, ">") && strings.HasSuffix(row, "<") && len(row) > 1 {
		el = "center"
		inner = strings.TrimSuffix(inner, "<")
	}
	// the marks only: one > (and one <), the text's own kept ("><THE END<")
	return crow, el, strings.TrimSpace(inner)
}

// CheckEqual determines if a row is a synopsis or a page break.
func CheckEqual(row string) (bool, string, string) {
	var equal bool
	var el string
	if strings.HasPrefix(row, "=") {
		equal = true
		el = "synopse"
	}
	if len(row) >= 3 && strings.Trim(row, "=") == "" {
		el = "newpage"
	}
	return equal, el, strings.TrimLeft(row, "= ")
}

// CheckSection determines if a row is a section heading.
func CheckSection(row string) (bool, string, string) {
	var section bool
	if strings.HasPrefix(row, "#") {
		section = true
	}
	return section, "section", row
}

// Escaped is a line whose first character, a mark of Fountain's, is
// escaped with a backslash (as Markdown escapes its marks, and Fountain
// its emphasis): "\#3 on the list" is the text "#3 on the list", in a
// speech its dialogue, where a speech's line has no force mark of its
// own. The marks: . ! @ ~ = # > \ and /* (a boneyard): "\\#3" is the
// text "\#3", a backslash escaped as Markdown has it. ok false for any
// other line ("\*" is emphasis's escape, kept as it is).
func Escaped(row string) (string, bool) {
	if len(row) < 2 || row[0] != '\\' {
		return "", false
	}
	if strings.ContainsRune(escapable, rune(row[1])) || strings.HasPrefix(row[1:], "/*") {
		return row[1:], true
	}
	return "", false
}

// escapable are the marks a line's first character can be escaped from
// (Escaped), but for /*.
const escapable = ".!@~=#>\\"

// speechText are the marks that force nothing within a speech (no blank
// line since its cue): a heading and a cue have a blank line before
// them, so there ".22 calibre" and "@noon" are dialogue.
const speechText = ".@"

// CheckForce determines if a row is a forced type (e.g., @speaker, ~lyrics, !action).
func CheckForce(row string) (bool, string, string) {
	force := true
	var ftype string
	if len(row) < 1 {
		return false, "", ""
	}
	switch row[0] {
	case '@':
		ftype = lex.TypeSpeaker
	case '~':
		ftype = lex.TypeLyrics
	case '!':
		ftype = lex.TypeAction
	default:
		force = false
	}
	if force {
		row = row[1:]
	}
	return force, ftype, row
}

// ParseState holds the state needed during parsing
type ParseState struct {
	d                     *Dialect
	cast                  *Cast  // the script's names, for the list and repeat rules
	next                  string // the row after this one, notes taken out
	loose                 bool   // the reading before 1.19 (ParseLoose)
	prevBlank             bool   // the line before was blank, or there was none
	nextBlank             bool   // the line after is blank, or there is none (notes passed over)
	nextSpaces            bool   // the line after is only spaces: within a speech, its blank line
	titlepage             bool
	inDialogueContext     bool
	inBoneyard            bool // within /* ... */
	inDualDialogue        bool
	titletag              string
	consecutiveEmptyLines int
	hasTitlePageContent   bool
	out                   lex.Screenplay
}

// TypeBoneyard is a line of Fountain's boneyard (/* ... */): kept, not
// printed.
const TypeBoneyard = lex.TypeBoneyard

// Parse converts a Fountain file into the internal lex.Screenplay format.
// It follows the Fountain spec (fountain.io/syntax) where Lexington
// before 1.19 read more loosely: a scene heading and a character cue need
// a blank line before them; a transition is in capitals, ends in TO: and
// has a blank line before it (the spec wants one after it as well;
// Lexington lets that one go, as "CUT TO:" right above text is hardly a
// cue); a line of two spaces (or more) within a speech keeps it going,
// as a blank line of dialogue. Forced elements (. @ > ! ~) are what they
// say anywhere, but for . and @ within a speech, where they are its text
// (a heading and a cue have a blank line before them); a lyric (~)
// within a speech keeps it going. ParseLoose is the old reading,
// KeepLoose writes a script that relied on it so that it reads the same.
func Parse(scenes []string, file io.Reader) (out lex.Screenplay) {
	return parse(rules.Words(scenes), file, false, false)
}

// ParseIn is Parse with a language's rules (rules.Language: its scene
// words and heading patterns, cue and transition rules, title keys).
func ParseIn(lang rules.Language, file io.Reader) lex.Screenplay {
	return parse(lang, file, false, false)
}

// ParseLinesIn is ParseLines with a language's rules.
func ParseLinesIn(lang rules.Language, file io.Reader) lex.Screenplay {
	return parse(lang, file, true, false)
}

// ParseLoose is Parse as Lexington read Fountain before 1.19: a line
// starting with a scene word is a heading wherever it is, a line in
// capitals right after action a character cue, any line ending in " TO:"
// (in any case) a transition, and a line of spaces ends a speech. A
// scene word that needs its dot from 1.67.3 (ENE., INNEN.: rules.Undotted)
// starts a heading without it as well (ENE KUIREJO), as it did then.
func ParseLoose(scenes []string, file io.Reader) lex.Screenplay {
	return parse(rules.Words(scenes), file, false, true)
}

// ParseLinesLoose is ParseLines with ParseLoose's reading.
func ParseLinesLoose(scenes []string, file io.Reader) lex.Screenplay {
	return parse(rules.Words(scenes), file, true, true)
}

// ParseLines is Parse with each row's Source: the line of the text it
// was read from, counted from 1 (a note over several lines: its first;
// the rows Parse adds itself, a dual dialogue's markers, the line they
// were added at). With it a caller that knows things per line of its
// text (a revision's changed lines) can put them on the rows.
func ParseLines(scenes []string, file io.Reader) lex.Screenplay {
	return parse(rules.Words(scenes), file, true, false)
}

func parse(lang rules.Language, file io.Reader, lines, loose bool) lex.Screenplay {
	return read(lang, readAllLines(file), lines, loose, -1).out
}

// inSpeechAfter tells whether the line n (from 0) of text, read as Parse
// reads it (the lines after it looked at as it looks at them), leaves
// the reading within a speech: a cue or a heading right under it would
// read as dialogue.
func inSpeechAfter(lang rules.Language, text string, n int) bool {
	return read(lang, readAllLines(strings.NewReader(text)), false, false, n+1).inDialogueContext
}

// read reads the lines toParse (readAllLines), up to line stop (from 0,
// not read; -1 all of them), and is the reading's state after them.
func read(lang rules.Language, toParse []string, lines, loose bool, stop int) *ParseState {
	state := newParseState(lang, toParse, loose)
	closeAt := lastClose(toParse)
	stamped, from := 0, 0 // the rows given their line so far; the line being read
	stamp := func() {
		if !lines {
			return
		}
		for k := stamped; k < len(state.out); k++ {
			if state.out[k].Source == 0 {
				state.out[k].Source = from + 1
			}
		}
		stamped = len(state.out)
	}
	defer stamp()
	for i := 0; i < len(toParse) && (stop < 0 || i < stop); i++ {
		stamp()
		from = min(i, len(toParse)-2)
		originalRow := toParse[i]
		row := strings.TrimRight(originalRow, "\n\r")
		if !state.inBoneyard && !strings.HasPrefix(strings.TrimSpace(row), "/*") {
			// a note over several lines: one row
			if j, joined := joinNote(toParse, i); j > i {
				i, row, originalRow = j, joined, joined
			}
		}
		trimmedSpaceRow := strings.TrimSpace(row)
		if state.boneyard(row, trimmedSpaceRow, i < closeAt) {
			continue
		}
		if state.titlepage {
			next := ""
			if i+1 < len(toParse) {
				next = strings.TrimRight(toParse[i+1], "\n\r")
			}
			var currentLine lex.Line
			if handled := state.handleTitlePage(row, trimmedSpaceRow, next, &currentLine); handled {
				state.prevBlank = trimmedSpaceRow == ""
				continue
			}
		}
		state.readBody(toParse, i, originalRow, row, trimmedSpaceRow)
	}
	return state
}

// newParseState is the state a reading of the lines toParse starts in.
func newParseState(lang rules.Language, toParse []string, loose bool) *ParseState {
	if loose { // the words that needed no dot before 1.67.3 need none here
		lang.Scenes = rules.Undotted(lang.Scenes)
	}
	d := NewDialect(lang)
	var cast *Cast
	if d.Lang.Has(rules.CueList) || d.Lang.Has(rules.CueRepeat) { // the whole text read for its names only then
		rows := make([]string, len(toParse))
		for i, r := range toParse {
			rows[i] = strings.TrimRight(r, "\n\r")
		}
		cast = d.castOf(rows, listedInLines(rows))
	}
	return &ParseState{
		d:         d,
		cast:      cast,
		loose:     loose,
		prevBlank: true,
		titlepage: true,
		out:       make(lex.Screenplay, 0),
	}
}

// lastClose is the last line that closes a boneyard: one opened after
// it never is, and is no boneyard but text ("/* not yet" a line of
// action); -1 for none.
func lastClose(toParse []string) int {
	last := -1
	for k, r := range toParse {
		if strings.Contains(r, "*/") {
			last = k
		}
	}
	return last
}

// boneyard reads row as a line of Fountain's boneyard, if it is one:
// lines from one starting with /* up to the one with */ are kept as they
// are (for writing Fountain again) but not printed: the "boneyard" type
// has no rule, so it is hidden. A /* that no */ closes opens none
// (closed: a */ comes on a later line).
func (state *ParseState) boneyard(row, trimmed string, closed bool) bool {
	opens := strings.HasPrefix(trimmed, "/*") && (strings.Contains(trimmed[2:], "*/") || closed)
	if !state.inBoneyard && !opens {
		return false
	}
	if !state.inBoneyard {
		state.inBoneyard = !strings.Contains(trimmed[2:], "*/")
	} else {
		state.inBoneyard = !strings.Contains(trimmed, "*/")
	}
	state.out = append(state.out, lex.Line{Type: TypeBoneyard, Contents: row})
	state.prevBlank = false
	return true
}

// readBody reads the line i of toParse, a line of the script's body.
func (state *ParseState) readBody(toParse []string, i int, originalRow, row, trimmedSpaceRow string) {
	state.nextBlank, state.nextSpaces = nextBlank(toParse, i)
	state.next = ""
	if i+1 < len(toParse) {
		state.next = strings.TrimSpace(lex.StripNotes(strings.TrimRight(toParse[i+1], "\n\r")))
	}
	currentLine, dual := state.parseScreenplayLine(originalRow, row, trimmedSpaceRow)
	state.handleDualDialogue(currentLine, dual, i, len(toParse))
	if state.shouldAppendLine(currentLine, trimmedSpaceRow, i, len(toParse)) {
		state.out = append(state.out, currentLine)
	}
	if currentLine.Type == lex.TypeSpeaker && state.d.Lang.Has(rules.CueList) {
		state.cast.Add(currentLine.Contents) // Hekaya's registry: a later bare name is a cue
	}
	state.updateDialogueContext(currentLine)
	state.prevBlank = currentLine.Type == lex.TypeEmpty
}

// nextBlank tells whether the line after rows[i] is blank, or there is
// none, passing over lines of only notes (as "BOB" with a note below it
// and a blank line after that is no cue); spaces tells whether that
// blank line is two spaces or more.
func nextBlank(rows []string, i int) (blank, spaces bool) {
	for k := i + 1; k < len(rows) && k < i+17; k++ {
		r := strings.TrimRight(rows[k], "\n\r")
		if strings.TrimSpace(r) == "" {
			return true, onlySpaces(r)
		}
		if strings.TrimSpace(lex.StripNotes(r)) != "" || !strings.Contains(r, "[[") {
			return false, false
		}
	}
	return true, false
}

// onlySpaces tells whether row is two spaces or more and nothing else:
// within a speech, its blank line.
func onlySpaces(row string) bool {
	return len(row) >= 2 && strings.Trim(row, " ") == ""
}

// openNote is where the note ([[) that s opens and does not close (]])
// starts in s, -1 if there is none.
func openNote(s string) int {
	at := 0
	for {
		open := strings.Index(s[at:], "[[")
		if open < 0 {
			return -1
		}
		open += at
		end := strings.Index(s[open+2:], "]]")
		if end < 0 {
			return open
		}
		at = open + 2 + end + 2
	}
}

// joinNote joins rows[i] with the rows after it up to the one that closes
// the note the row opens, with line breaks: Fountain's notes may span
// lines. A note goes on over a line of two spaces, not over a blank line:
// when one comes first, or the script ends, the "[[" is no note, and
// joinNote returns i. (A row that closes the note and opens another that
// is never closed is the last row joined, as a row by itself would be.)
func joinNote(rows []string, i int) (int, string) {
	joined := strings.TrimRight(rows[i], "\n\r")
	if openNote(joined) < 0 {
		return i, joined
	}
	last, lastJoined := i, joined
	for k := i + 1; k < len(rows); k++ {
		r := strings.TrimRight(rows[k], "\n\r")
		if strings.TrimSpace(r) == "" && !strings.HasPrefix(r, "  ") {
			break
		}
		start := len(joined) + 1 // of row k in joined
		joined += "\n" + r
		if open := openNote(joined); open < 0 {
			return k, joined
		} else if open >= start { // the notes before this row are closed
			last, lastJoined = k, joined
		}
	}
	return last, lastJoined
}

// The notes of a row are masked while it is read, so that they do not
// change what it is ("BOB [[note]]" is a speaker, "(beat) [[note]]" a
// parenthetical) and stay as they are written (a scene heading is put in
// capitals, not its notes): each note is a character of Unicode's
// private use area, from maskBase on, in the row.
const maskBase = '\uE000'

// maskNotes masks the notes in row and returns them, in order.
func maskNotes(row string) (string, []string) {
	ns := lex.Notes(row)
	if len(ns) == 0 || strings.ContainsFunc(row, isMask) || len(ns) > 6400 {
		return row, nil
	}
	var b strings.Builder
	var out []string
	rest := row
	for i, n := range ns {
		note := "[[" + n + "]]"
		at := strings.Index(rest, note)
		b.WriteString(rest[:at])
		b.WriteRune(maskBase + rune(i))
		rest = rest[at+len(note):]
		out = append(out, note)
	}
	b.WriteString(rest)
	return b.String(), out
}

func isMask(r rune) bool { return r >= maskBase && r < maskBase+6400 }

// unmask puts the notes back in a masked text.
func unmask(s string, notes []string) string {
	if len(notes) == 0 {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if isMask(r) && int(r-maskBase) < len(notes) {
			b.WriteString(notes[r-maskBase])
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isMaskOrSpace(r rune) bool { return isMask(r) || unicode.IsSpace(r) }

func readAllLines(file io.Reader) []string {
	var toParse []string
	f := bufio.NewReader(file)

	for {
		s, err := f.ReadString('\n')
		if err != nil {
			if err == io.EOF && len(s) > 0 {
				toParse = append(toParse, s)
			}
			break
		}
		toParse = append(toParse, s)
	}

	// Add sentinel empty line for final closing logic
	toParse = append(toParse, "")
	return toParse
}

func (state *ParseState) handleTitlePage(row, trimmedSpaceRow, next string, currentLine *lex.Line) bool {
	// a note is no field's value, nor its colon ("Action [[todo: x]]")
	isKeyValLine := isTitleKeyValue(lex.StripNotes(row), lex.StripNotes(next), state.d)
	isContinuation := isIndented(row) && trimmedSpaceRow != "" && state.titletag != ""

	if isContinuation {
		// An indented line continues the previous field's value
		// ("Contact:" followed by address lines).
		state.consecutiveEmptyLines = 0
		currentLine.Type = state.titletag
		currentLine.Contents = trimmedSpaceRow
		state.out = append(state.out, *currentLine)
		return true
	}

	// Check for consecutive empty lines
	if trimmedSpaceRow == "" {
		state.consecutiveEmptyLines++
	} else {
		state.consecutiveEmptyLines = 0
	}

	// Check if we should exit title page mode
	if (!isKeyValLine && trimmedSpaceRow != "") || (state.consecutiveEmptyLines >= 2) {
		state.titlepage = false
		if state.hasTitlePageContent {
			state.out = append(state.out, lex.Line{Type: lex.TypeNewPage})
		}
		if trimmedSpaceRow == "" {
			return true // Skip this empty line
		}
		return false // Process as screenplay body
	}

	// Still in title page mode
	if state.titletag == "" && trimmedSpaceRow != "" {
		state.out = append(state.out, lex.Line{Type: lex.TypeTitlePage})
		state.hasTitlePageContent = true
	}

	if isKeyValLine {
		state.parseTitlePageKeyValue(row, currentLine)
	} else if trimmedSpaceRow != "" {
		currentLine.Type = state.titletag
		currentLine.Contents = trimmedSpaceRow
		state.hasTitlePageContent = true
	}

	if currentLine.Contents == "" {
		return true // Skip empty content lines
	}

	state.out = append(state.out, *currentLine)
	return true
}

// isIndented reports whether a line starts with a tab or three spaces,
// which on the title page marks a continuation of the previous value.
func isIndented(row string) bool {
	return strings.HasPrefix(row, "\t") || strings.HasPrefix(row, "   ")
}

// isTitleKeyValue reports whether row is a "Key: value" title page field.
// Script text that happens to contain a colon is not: a scene heading, or
// an uppercase cue with nothing after the colon and no indented value on
// the next line, such as "FADE IN:" opening the script.
func isTitleKeyValue(row, next string, d *Dialect) bool {
	if isIndented(row) {
		return false
	}
	key, value, ok := strings.Cut(row, ":")
	if !ok || strings.TrimSpace(key) == "" {
		return false
	}
	// a key is a word ("Draft date"), not Fountain markup: "# Act 1: the
	// kitchen" is a section, ".SCENE 1: NIGHT" a forced scene heading
	if r, _ := utf8.DecodeRuneInString(key); !unicode.IsLetter(r) && !unicode.IsDigit(r) {
		return false
	}
	if d.Heading(row) {
		return false
	}
	if strings.TrimSpace(value) != "" || key != strings.ToUpper(key) {
		return true
	}
	return isIndented(next) && strings.TrimSpace(next) != ""
}

func (state *ParseState) parseTitlePageKeyValue(row string, currentLine *lex.Line) {
	masked, notes := maskNotes(row)
	split := strings.SplitN(masked, ":", 2)
	split[0], split[1] = unmask(split[0], notes), unmask(split[1], notes)
	currentMetaTag := state.d.TitleKey(split[0])

	switch strings.ToLower(currentMetaTag) {
	case "title":
		state.titletag = "Title"
	case "credit":
		state.titletag = "Credit"
	case "author", "authors":
		state.titletag = "Author"
	case "source":
		state.titletag = "Source"
	default:
		// where a key goes on the page is the writers' (package
		// titlepage), by its key: the rows keep the text's order. A key
		// spelled as a body element ("picture", "action") takes a
		// capital, so it stays a key.
		if lex.IsBodyType(currentMetaTag) || currentMetaTag == lex.TypeNewPage || currentMetaTag == lex.TypeMetaSection {
			r, n := utf8.DecodeRuneInString(currentMetaTag)
			currentMetaTag = string(unicode.ToUpper(r)) + currentMetaTag[n:]
		}
		state.titletag = currentMetaTag
	}

	currentLine.Type = state.titletag
	currentLine.Contents = strings.TrimSpace(split[1])
	state.hasTitlePageContent = true
}

func (state *ParseState) parseScreenplayLine(originalRow, row, trimmedSpaceRow string) (lex.Line, bool) {
	masked, notes := maskNotes(row)
	if len(notes) == 0 {
		return state.parseLine(originalRow, row, trimmedSpaceRow)
	}
	// notes at the start and the end of the row are set apart, so that
	// they do not hide its markers (">THE END< [[note]]", "BOB ^ [[note]]")
	body := strings.TrimLeftFunc(masked, isMaskOrSpace)
	lead := masked[:len(masked)-len(body)]
	body = strings.TrimRightFunc(body, isMaskOrSpace)
	if body == "" { // only notes
		return lex.Line{Type: lex.TypeNote, Contents: trimmedSpaceRow}, false
	}
	trail := strings.TrimPrefix(masked, lead)[len(body):]
	line, dual := state.parseLine(body, body, body)
	line.Contents = strings.TrimSpace(unmask(strings.TrimLeftFunc(lead, unicode.IsSpace)+line.Contents+
		strings.TrimRightFunc(trail, unicode.IsSpace), notes))
	return line, dual
}

func (state *ParseState) parseLine(originalRow, row, trimmedSpaceRow string) (lex.Line, bool) {
	var currentLine lex.Line
	var isCurrentLineDualSpeakerCandidate bool

	if trimmedSpaceRow == "" {
		// two spaces within a speech: its blank line, the speech goes on
		// (not right after the name: a name with no speech is no cue)
		if !state.loose && state.inDialogueContext && onlySpaces(row) && !state.afterSpeaker() {
			return lex.Line{Type: lex.TypeDialog}, false
		}
		currentLine.Type = lex.TypeEmpty
		currentLine.Contents = ""
		return currentLine, false
	}

	// a mark escaped: the text as it is, in a speech or the action
	if text, ok := Escaped(originalRow); ok {
		if state.inDialogueContext {
			return lex.Line{Type: lex.TypeDialog, Contents: strings.TrimSpace(text)}, false
		}
		return lex.Line{Type: lex.TypeAction, Contents: strings.TrimSpace(text)}, false
	}

	// within a speech a heading's dot and a cue's @ are text: both need
	// a blank line before them
	if !state.loose && state.inDialogueContext && strings.ContainsRune(speechText, rune(originalRow[0])) {
		return lex.Line{Type: lex.TypeDialog, Contents: trimmedSpaceRow}, false
	}

	// Check forced types first
	if check, ftype, contents := CheckForce(originalRow); check {
		currentLine.Type = ftype
		currentLine.Contents = strings.TrimSpace(contents)
		if ftype == lex.TypeSpeaker && strings.HasSuffix(currentLine.Contents, "^") {
			isCurrentLineDualSpeakerCandidate = true
			currentLine.Contents = strings.TrimRight(currentLine.Contents, " ^")
		}
		return currentLine, isCurrentLineDualSpeakerCandidate
	}

	// Check structural types
	if currentLine = state.checkStructuralTypes(row); currentLine.Type != "" {
		return currentLine, false
	}

	// Check inferred types
	return state.checkInferredTypes(row, trimmedSpaceRow)
}

// afterSpeaker tells whether the row read last, notes passed over, is
// a character's name.
func (state *ParseState) afterSpeaker() bool {
	for k := len(state.out) - 1; k >= 0; k-- {
		if state.out[k].Type != lex.TypeNote {
			return state.out[k].Type == lex.TypeSpeaker
		}
	}
	return false
}

func (state *ParseState) checkStructuralTypes(row string) lex.Line {
	checkfuncs := []func(string) (bool, string, string){
		func(row string) (bool, string, string) {
			ok, el, contents := state.checkScene(row)
			// a scene word starts a heading after a blank line only; a
			// forced one (.) is one anywhere but within a speech (parseLine)
			if ok && !state.loose && !state.prevBlank && !strings.HasPrefix(row, ".") {
				return false, "", ""
			}
			return ok, el, contents
		},
		state.checkCrow,
		CheckEqual,
		CheckSection,
	}

	for _, checkfunc := range checkfuncs {
		if check, element, contents := checkfunc(row); check {
			return lex.Line{
				Type:     element,
				Contents: strings.TrimSpace(contents),
			}
		}
	}

	return lex.Line{}
}

// checkScene is checkSceneWith by the dialect: its words, its patterns.
func (state *ParseState) checkScene(row string) (bool, string, string) {
	// a forced heading's dot is the mark, whatever follows it: ".1. 厨房
	// 晨 内" is the heading "1. 厨房 晨 内", which a pattern with a number
	// would otherwise read with its dot
	if strings.HasPrefix(row, ".") && !strings.HasPrefix(row, "..") {
		return true, internal.ElementScene, row[1:]
	}
	if state.d.Heading(row) {
		return true, internal.ElementScene, strings.ToUpper(row)
	}
	return checkSceneWith(row, nil)
}

// checkCrow is CheckCrow, where a transition not forced with > is one by
// the language's rules (Dialect.Transition: in capitals, ending in " TO:"
// in English) and has blank lines around it, but for one leniency: one
// ending in TO: needs none after it.
func (state *ParseState) checkCrow(row string) (bool, string, string) {
	bare := strings.TrimSpace(row)
	if strings.HasPrefix(bare, ">") || state.loose {
		return CheckCrow(row)
	}
	if !state.prevBlank || !state.d.Transition(bare) {
		return false, "", ""
	}
	// the one leniency: a line ending in TO: is a transition without the
	// blank line after it too ("CUT TO:" right above the next scene's
	// text); otherwise it would be a cue nobody meant
	if !state.nextBlank && !strings.HasSuffix(bare, "TO:") {
		return false, "", ""
	}
	return true, lex.TypeTrans, strings.ToUpper(bare)
}

func (state *ParseState) checkInferredTypes(row, trimmedSpaceRow string) (lex.Line, bool) {
	var currentLine lex.Line
	var isCurrentLineDualSpeakerCandidate bool

	charcheck := strings.Split(row, "(")
	// a name after a blank line only (and a speech after it: one followed
	// by a blank line is action again, updateDialogueContext)
	cue := false
	if !state.inDialogueContext && (state.loose || state.prevBlank) {
		if state.loose {
			cue = len(charcheck) > 0 && AllCaps(charcheck[0]) && strings.TrimSpace(charcheck[0]) != ""
		} else {
			cue = state.d.Cue(trimmedSpaceRow, state.next, state.cast)
		}
	}
	if cue {
		// Speaker name (all caps); within a speech an all-caps line is
		// dialogue (a shout, a sung lyric, SFX's KRAKOOM!)
		currentLine.Type = lex.TypeSpeaker
		currentLine.Contents = trimmedSpaceRow
		if strings.HasSuffix(currentLine.Contents, "^") {
			isCurrentLineDualSpeakerCandidate = true
			currentLine.Contents = strings.TrimRight(currentLine.Contents, " ^")
		}
	} else if paren(trimmedSpaceRow) {
		// Parenthetical
		if state.inDialogueContext {
			currentLine.Type = lex.TypeParen
		} else {
			currentLine.Type = lex.TypeAction
		}
		currentLine.Contents = trimmedSpaceRow
	} else if state.inDialogueContext {
		// Dialogue
		currentLine.Type = lex.TypeDialog
		currentLine.Contents = trimmedSpaceRow
	} else {
		// Action
		currentLine.Type = lex.TypeAction
		currentLine.Contents = trimmedSpaceRow
	}

	return currentLine, isCurrentLineDualSpeakerCandidate
}

func (state *ParseState) handleDualDialogue(currentLine lex.Line, isCurrentLineDualSpeakerCandidate bool,
	i, totalLines int) {
	// Handle dual dialogue closing
	if state.inDualDialogue && state.shouldCloseDualDialogue(currentLine, isCurrentLineDualSpeakerCandidate,
		i, totalLines) {
		state.out = append(state.out, lex.Line{Type: lex.TypeDualClose})
		state.inDualDialogue = false
	}

	// A "NAME ^" speaker shares the screen with the dialogue block right
	// before it. Without such a partner (or when that block is already the
	// second half of a pair) it is ordinary dialogue.
	if isCurrentLineDualSpeakerCandidate {
		if state.inDualDialogue {
			state.out = append(state.out, lex.Line{Type: lex.TypeDualClose})
			state.inDualDialogue = false
			return
		}
		if start, ok := state.previousDialogueBlock(); ok {
			state.out = append(state.out[:start], append(lex.Screenplay{{Type: lex.TypeDualOpen, Source: state.out[start].Source}}, state.out[start:]...)...)
			state.out = append(state.out, lex.Line{Type: lex.TypeDualNext})
			state.inDualDialogue = true
		}
	}
}

// previousDialogueBlock finds the dialogue block the output ends with
// (speaker, then dialogue and parentheticals, then one blank line) and
// returns the index of its speaker.
func (state *ParseState) previousDialogueBlock() (int, bool) {
	j := len(state.out) - 1
	if j < 0 || state.out[j].Type != lex.TypeEmpty {
		return 0, false
	}
	j--
	lines := 0
	for ; j >= 0; j-- {
		switch state.out[j].Type {
		case lex.TypeDialog, lex.TypeParen, lex.TypeLyrics:
			lines++
			continue
		case lex.TypeNote:
			continue
		case lex.TypeSpeaker:
			return j, lines > 0
		}
		break
	}
	return 0, false
}

func (state *ParseState) shouldCloseDualDialogue(currentLine lex.Line, isCurrentLineDualSpeakerCandidate bool,
	i, totalLines int) bool {
	switch currentLine.Type {
	case lex.TypeScene, lex.TypeAction, lex.TypeTrans, lex.TypeCenter, "section", "synopse", lex.TypeNewPage,
		lex.TypeTitlePage:
		return true
	case lex.TypeSpeaker:
		return !isCurrentLineDualSpeakerCandidate
	case lex.TypeEmpty:
		return i == totalLines-1 // Last line
	default:
		return false
	}
}

func (state *ParseState) shouldAppendLine(currentLine lex.Line, trimmedSpaceRow string, i, totalLines int) bool {
	// Don't append the final sentinel empty line if it just closed dual dialogue
	if i == totalLines-1 && trimmedSpaceRow == "" && state.inDualDialogue {
		return false
	}
	// Append final sentinel if no dual dialogue was open (for tests)
	if i == totalLines-1 && trimmedSpaceRow == "" && !state.inDualDialogue {
		return true
	}
	return true
}

func (state *ParseState) updateDialogueContext(currentLine lex.Line) {
	if currentLine.Type == lex.TypeNote {
		return // a note between a name and its speech is no break
	}
	if currentLine.Type == lex.TypeLyrics && state.inDialogueContext && !state.loose {
		return // a lyric within a speech: the speech goes on after it
	}
	if currentLine.IsDialogueElement() {
		state.inDialogueContext = true
	} else if currentLine.Type == lex.TypeEmpty {
		// Revert speaker to action if followed only by empty line
		// (and notes)
		prev := len(state.out) - 2
		for prev >= 0 && state.out[prev].Type == lex.TypeNote {
			prev--
		}
		if prev >= 0 && state.out[prev].Type == lex.TypeSpeaker && !state.inDualDialogue {
			state.out[prev].Type = lex.TypeAction
			state.inDialogueContext = false
		} else {
			state.inDialogueContext = false
		}
	} else {
		state.inDialogueContext = false
	}
}
