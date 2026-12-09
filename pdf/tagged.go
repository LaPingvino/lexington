package pdf

import (
	"strings"

	"github.com/LaPingvino/lexington/pdfw"
)

// Tagged PDF. A Doc made tagged (Tag) writes, beside its pages, the
// structure a screen reader (and a braille display) reads: the writer
// opens an element (OpenStruct: "H1", "P", "L", "LI", "Table", "TD",
// "Figure", …) before it draws what is in it and closes it after
// (CloseStruct), in reading order; the text and pictures drawn while it
// is open are its content. What is drawn with no element open (page
// numbers, rules, a table's lines, a code block's grey) is an artifact,
// left out of the reading. A link drawn in an open Link element is that
// element's, described by its text.
//
// What is laid out now and drawn later (a footnote at the page's foot)
// keeps its element: Struct is the element open, SetStruct opens it
// again for the drawing.

type tagState struct {
	root  *pdfw.StructElem
	cur   *pdfw.StructElem // the element drawn into; root or nil: an artifact
	stack []*pdfw.StructElem
	link  strings.Builder // the text drawn in the Link element open
}

// Tag makes the PDF tagged, its text in language lang (a BCP 47 tag; ""
// unknown).
func (d *Doc) Tag(lang string) {
	if d.tags != nil {
		return
	}
	d.pdf.Lang = lang
	root := d.pdf.Tag()
	d.tags = &tagState{root: root, cur: root}
}

// Tagged reports whether the PDF is tagged.
func (d *Doc) Tagged() bool { return d.tags != nil }

// OpenStruct opens an element of type typ in the one open, and is it;
// nil if the PDF is not tagged.
func (d *Doc) OpenStruct(typ string) *pdfw.StructElem {
	if d == nil {
		return nil
	}
	t := d.tags
	if t == nil {
		return nil
	}
	parent := t.cur
	if parent == nil {
		parent = t.root
	}
	e := parent.Add(typ)
	t.stack = append(t.stack, t.cur)
	t.cur = e
	if typ == "Link" {
		t.link.Reset()
	}
	return e
}

// CloseStruct closes the element opened last.
func (d *Doc) CloseStruct() {
	if d == nil {
		return
	}
	t := d.tags
	if t == nil || len(t.stack) == 0 {
		return
	}
	t.cur = t.stack[len(t.stack)-1]
	t.stack = t.stack[:len(t.stack)-1]
}

// Struct is the element open (nil if the PDF is not tagged).
func (d *Doc) Struct() *pdfw.StructElem {
	if d == nil || d.tags == nil {
		return nil
	}
	return d.tags.cur
}

// SetStruct makes e the element drawn into (nil: what is drawn is an
// artifact), and gives the one it was.
func (d *Doc) SetStruct(e *pdfw.StructElem) *pdfw.StructElem {
	if d == nil || d.tags == nil {
		return nil
	}
	was := d.tags.cur
	d.tags.cur = e
	return was
}

// content marks what draw draws as the open element's content (text and
// pictures: asContent), else as an artifact.
func (d *Doc) content(asContent bool, draw func()) {
	t, p := d.tags, d.cur()
	if t == nil || p == nil {
		draw()
		return
	}
	if asContent && t.cur != nil && t.cur != t.root {
		p.BeginContent(t.cur)
	} else {
		p.BeginArtifact("", "")
	}
	draw()
	p.EndMarked()
}

// linking is the Link element open, if one is.
func (d *Doc) linking() *pdfw.StructElem {
	if t := d.tags; t != nil && t.cur != nil && t.cur.Type == "Link" {
		return t.cur
	}
	return nil
}
