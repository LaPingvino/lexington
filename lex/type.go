// The lex format is basically a parse tree for screenplays, which enables quick debugging.
package lex

import (
	"regexp"
	"strings"
)

// Type aliases for better readability
type (
	ElementType = string
	Content     = string
)

// Common element types
const (
	TypeScene     ElementType = "scene"
	TypeAction    ElementType = "action"
	TypeSpeaker   ElementType = "speaker"
	TypeDialog    ElementType = "dialog"
	TypeParen     ElementType = "paren"
	TypeTrans     ElementType = "trans"
	TypeEmpty     ElementType = "empty"
	TypeDualOpen  ElementType = "dualspeaker_open"
	TypeDualNext  ElementType = "dualspeaker_next"
	TypeDualClose ElementType = "dualspeaker_close"
	TypeTitle     ElementType = "title"
	TypeTitlePage ElementType = "titlepage"
	TypeNewPage   ElementType = "newpage"
	TypeCenter    ElementType = "center"
	TypeLyrics    ElementType = "lyrics"
	TypeSection   ElementType = "section"
	TypeSynopsis  ElementType = "synopse"
	// TypeMetaSection is a row only older .lex files and readers have:
	// it opened the title page's foot. Nothing makes it now (a key's
	// place is the writers', package titlepage); it is read and passed
	// over.
	TypeMetaSection ElementType = "metasection"
)

type Screenplay []Line

type Line struct {
	Type     ElementType
	Contents Content
	// Color is the color the notes of a scene heading or section gave it
	// (NoteColor), set by Printable, which takes the notes out.
	Color string
	// Block is the color block a heading begins or is in (Printable,
	// ColorBlocks): the same for a section and its scenes without a color
	// of their own, another for a scene with one; 0 for none.
	Block int
	// Revision is the revision set the line was last changed in (a
	// RevisionSet's Name; "" none): printed with its mark in the right
	// margin, its page with the set's header (Revisions).
	Revision string
	// Source is the line of the Fountain text the row was read from,
	// counted from 1 (fountain.ParseLines; 0 not known).
	Source int
	// Directives are Highland's page directives ({{HEADER: …}},
	// {{FOOTER: …}}, {{PAGENUMBER: n}}) that were before the line or in
	// it, as written, one a line: set by Printable, which takes their
	// lines out, for the writers that make pages (highland.go).
	Directives string
	// TOC, on a line of a {{TOC}}'s table of contents (Printable), is the
	// section it names: its number among the script's sections, from 1.
	TOC int
	// Element is the paragraph type another program gave an action line
	// that has no Fountain element of its own (Final Draft's Shot, New
	// Act, Cast List, ...), for writers of that program's formats to write
	// it back as that type; "" for none. Fountain has no place for it.
	Element string
	// Continued are the rows printed on this row's line, after its
	// text or at its right (a format's Join: rules.Set.Arrange), each of
	// its own type, in its own format, as Continue writes them (a string,
	// so that a Line stays comparable): read them with Joined. "" for
	// most rows.
	Continued string
	// Doubts are a reader's doubts about the row while it reads (pdfin):
	// their notes' insides (Doubt.Note), one a line, put in Contents
	// when the reading is done (or dropped). "" everywhere else.
	Doubts string
}

// IsDialogueElement returns true if the line is part of dialogue
func (l Line) IsDialogueElement() bool {
	return l.Type == TypeSpeaker || l.Type == TypeDialog || l.Type == TypeParen
}

// IsDualDialogueMarker returns true if the line is a dual dialogue marker
func (l Line) IsDualDialogueMarker() bool {
	return l.Type == TypeDualOpen || l.Type == TypeDualNext || l.Type == TypeDualClose
}

// IsEmpty returns true if the line has no content or is an empty type
func (l Line) IsEmpty() bool {
	return l.Type == TypeEmpty || l.Contents == ""
}

var sceneNumber = regexp.MustCompile(`\s*#([^#\s]+)#\s*$`)

// SceneNumber splits Fountain's scene number off a scene heading:
// "INT. HOUSE - DAY #1A#" is "INT. HOUSE - DAY" and "1A". Notes are left
// out (StripNotes), wherever they are: "INT. HOUSE - DAY #1A# [[red]]" is
// the same.
func SceneNumber(heading string) (string, string) {
	heading = StripNotes(heading)
	if m := sceneNumber.FindStringSubmatchIndex(heading); m != nil {
		return heading[:m[0]], heading[m[2]:m[3]]
	}
	return heading, ""
}

// SectionText is a section's title, without the #s of its level or its
// notes.
func SectionText(section string) string {
	return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(StripNotes(section)), "#"))
}

// bodyTypes are the elements of a script's body (and the title page's
// marker): a title page row is any other, its key's.
var bodyTypes = map[ElementType]bool{
	TypeScene: true, TypeAction: true, TypeSpeaker: true, TypeDialog: true, TypeParen: true,
	TypeTrans: true, TypeCenter: true, TypeLyrics: true, TypeSection: true, TypeSynopsis: true,
	TypeDualOpen: true, TypeDualNext: true, TypeDualClose: true, TypeTitlePage: true,
	TypePicture: true, "general": true, "allcaps": true,
}

// IsBodyType tells whether t is an element of a script's body, not a
// title page key. A title page key spelled as one ("picture:",
// "action:") is read with a capital (Picture) so it is not.
func IsBodyType(t ElementType) bool { return bodyTypes[t] }

// The marks between a Line's Continued rows and between a row's type and
// text: ASCII's record and unit separators, which no script has.
const continuedRow, continuedType = "\x1e", "\x1f"

// Continue adds a row to the line's Continued: printed on its line,
// after the ones before (rules.Set.Arrange).
func (l *Line) Continue(t ElementType, contents string) {
	clean := func(s string) string { return strings.NewReplacer(continuedRow, "", continuedType, "").Replace(s) }
	if l.Continued != "" {
		l.Continued += continuedRow
	}
	l.Continued += clean(t) + continuedType + clean(contents)
}

// Joined are the rows printed on the line's line (Continued), in order:
// each its Type and Contents.
func (l Line) Joined() Screenplay {
	if l.Continued == "" {
		return nil
	}
	var out Screenplay
	for _, r := range strings.Split(l.Continued, continuedRow) {
		t, c, _ := strings.Cut(r, continuedType)
		out = append(out, Line{Type: t, Contents: c})
	}
	return out
}

// Continues reports whether a row of a type is among the ones printed on
// the line's line (Continued).
func (l Line) Continues(t ElementType) bool {
	for _, r := range l.Joined() {
		if r.Type == t {
			return true
		}
	}
	return false
}
