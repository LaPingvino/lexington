package fix

import (
	"fmt"
	"strings"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// TextChange is one place a correction changes Fountain text: lines
// [Line, Line+len(Before)) (counted from 0) become After.
type TextChange struct {
	Line   int
	Before []string
	After  []string
}

// TextResult is what one correction did to Fountain text: the lines it
// matched and its changes, both of the text as it was before it.
type TextResult struct {
	Key        string
	Correction rules.Correction
	Matched    []int
	Changes    []TextChange
}

// CorrectText is Fountain text with the correction applied, every line
// it does not change kept as it is, byte for byte: the script's body
// only (not its end blocks, fountain.EndBlocks; the title page and a
// boneyard are no element it looks at), read with lang. The lines it
// changes are written as Fountain reads them as what they now are, with
// the force marks that takes (fountain.Splice). A change that would
// take dual dialogue apart is left out, as Fountain marks the second
// speaker on its line (^).
func CorrectText(text string, lang rules.Language, c rules.Correction) (string, TextResult, error) {
	if strings.Contains(text, "\r\n") { // a Windows text: its line ends kept
		out, res, err := CorrectText(strings.ReplaceAll(text, "\r\n", "\n"), lang, c)
		return strings.ReplaceAll(out, "\n", "\r\n"), res, err
	}
	res := TextResult{Correction: c}
	_, end := fountain.EndBlocks(text)
	body, tail := text[:end], text[end:]
	rows := Rows(body, lang)
	lines := strings.Split(body, "\n")
	matched, changes, err := Changes(rows, c, EnvOf(lang))
	if err != nil {
		return text, res, err
	}
	for _, r := range matched {
		if l := rows[r].Source - 1; l >= 0 && l < len(lines) {
			res.Matched = append(res.Matched, l)
		}
	}
	var edits []fountain.RowEdit
	for _, ch := range changes {
		from, to, ok := rowLines(rows, ch.From, ch.To, len(lines))
		if !ok || len(edits) > 0 && from < edits[len(edits)-1].To {
			continue
		}
		e, ok := rowEdit(rows, ch, from, to)
		if !ok {
			continue
		}
		edits = append(edits, e)
		res.Changes = append(res.Changes, TextChange{Line: from, Before: lines[from:to]})
	}
	if len(edits) == 0 {
		return text, res, nil
	}
	out := fountain.Splice(body, lang, edits)
	// the changes' lines as the text has them now
	now := strings.Split(out, "\n")
	shift := 0 // how many more lines the text has after the edits so far
	for k, e := range edits {
		n := fountain.SplicedLines(e.Rows)
		at := e.From + shift
		if at+n <= len(now) {
			res.Changes[k].After = now[at : at+n]
		}
		shift += n - (e.To - e.From)
	}
	return out + tail, res, nil
}

// rowEdit is the edit of lines [from, to) of the text that makes the
// change ch to its rows: the rows on the same lines that the change does
// not take in written again as they are (a row of no text of its own on
// a line with one, as the title page's end or a centred line's blank
// after it, is none). ok false for a change that would take dual
// dialogue apart.
func rowEdit(rows lex.Screenplay, ch Change, from, to int) (fountain.RowEdit, bool) {
	after := lex.Screenplay{}
	for k := ch.From - 1; k >= 0 && rows[k].Source-1 >= from; k-- {
		if ownLine(rows, k) {
			after = append(lex.Screenplay{rows[k]}, after...)
		}
	}
	after = append(after, ch.After...)
	for k := ch.To; k < len(rows) && rows[k].Source-1 < to; k++ {
		if ownLine(rows, k) {
			after = append(after, rows[k])
		}
	}
	if hasDual(after) || hasDual(rows[ch.From:ch.To]) {
		return fountain.RowEdit{}, false
	}
	return fountain.RowEdit{From: from, To: to, Rows: after}, true
}

// Rows are the rows of a Fountain text's body (not its end blocks) as
// CorrectText reads them, with lang: each with its Source line, its text
// as the writer wrote it where the reading put it in capitals (a
// heading, a transition, a centred line).
func Rows(text string, lang rules.Language) lex.Screenplay {
	_, end := fountain.EndBlocks(text)
	body := text[:end]
	rows := fountain.ParseLinesIn(lang, strings.NewReader(body))
	lines := strings.Split(body, "\n")
	for k, r := range rows {
		if l := r.Source - 1; l >= 0 && l < len(lines) {
			rows[k].Contents = writersCase(lines[l], r)
		}
	}
	return rows
}

// rowLines are the lines of text rows [from, to) were read from: from
// the first's line to the line before the next row's (a row's blank
// lines after it, a note over several lines, are its).
func rowLines(rows lex.Screenplay, from, to, n int) (int, int, bool) {
	if from >= to || from >= len(rows) {
		return 0, 0, false
	}
	first := rows[from].Source - 1
	last := rows[to-1].Source - 1
	if first < 0 || last < first {
		return 0, 0, false
	}
	end := last + 1
	for k := to; k < len(rows); k++ {
		if s := rows[k].Source - 1; s > last {
			end = min(s, n)
			break
		}
	}
	return first, end, true
}

// ownLine: row k is a line of the text of its own: it has text, or no
// other row was read from its line (a blank line).
func ownLine(rows lex.Screenplay, k int) bool {
	if bodyType(rows[k].Type) || rows[k].Type == fountain.TypeBoneyard {
		return true
	}
	for j := k - 1; j >= 0 && rows[j].Source == rows[k].Source; j-- {
		if bodyType(rows[j].Type) {
			return false
		}
	}
	for j := k + 1; j < len(rows) && rows[j].Source == rows[k].Source; j++ {
		if bodyType(rows[j].Type) {
			return false
		}
	}
	return true
}

// writersCase is a row's text as the writer wrote it on its line, where
// the reading put it in capitals (a heading, a transition, a centred
// line): what a correction then changes, and what it keeps.
func writersCase(line string, r lex.Line) string {
	switch r.Type {
	case lex.TypeScene, lex.TypeTrans, lex.TypeCenter:
	default:
		return r.Contents
	}
	t := strings.TrimSpace(line)
	switch {
	case r.Type == lex.TypeScene && strings.HasPrefix(t, ".") && !strings.HasPrefix(t, ".."):
		t = t[1:]
	case r.Type == lex.TypeCenter:
		t = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(t, ">"), "<"))
	case r.Type == lex.TypeTrans:
		t = strings.TrimSpace(strings.TrimPrefix(t, ">"))
	}
	if t != r.Contents && strings.ToUpper(t) == r.Contents {
		return t
	}
	return r.Contents
}

func hasDual(rs lex.Screenplay) bool {
	for _, r := range rs {
		if r.IsDualDialogueMarker() {
			return true
		}
	}
	return false
}

// CorrectTextAll is text with the corrections applied one after the
// other (CorrectText), and what each did. keys name them in the results
// (none: "1", "2"…).
func CorrectTextAll(text string, lang rules.Language, keys []string,
	cs []rules.Correction) (string, []TextResult, error) {
	var out []TextResult
	for k, c := range cs {
		key := fmt.Sprint(k + 1)
		if k < len(keys) {
			key = keys[k]
		}
		t, r, err := CorrectText(text, lang, c)
		if err != nil {
			return text, out, fmt.Errorf("%s: %w", key, err)
		}
		r.Key = key
		out = append(out, r)
		text = t
	}
	return text, out, nil
}
