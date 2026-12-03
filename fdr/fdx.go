package fdr

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/LaPingvino/lexington/fdx"
)

// FDX is the file as Final Draft's FDX: its script's paragraphs with
// their element types and runs, a script note where its anchor is, dual
// dialogue after the paragraph that anchors it, and the title page.
func (f *File) FDX() []byte {
	var b strings.Builder
	b.WriteString(xml.Header)
	b.WriteString(`<FinalDraft DocumentType="Script" Template="No" Version="1">` + "\n<Content>\n")
	if f.Script != nil {
		f.writeParagraphs(&b, f.Script, true)
	}
	b.WriteString("</Content>\n")
	if f.TitlePage != nil {
		b.WriteString("<TitlePage>\n<Content>\n")
		f.writeParagraphs(&b, f.TitlePage, false)
		b.WriteString("</Content>\n</TitlePage>\n")
	}
	if len(f.Locked) > 0 {
		b.WriteString("<LockedPages>\n")
		for i, at := range f.Locked {
			fmt.Fprintf(&b, `<LockedPage LevelIndex="%d" LockLevel="0" PageNumber="%d" Position="%d"/>`+"\n", i, i+1, at)
		}
		b.WriteString("</LockedPages>\n")
	}
	if len(f.Revisions) > 0 {
		b.WriteString("<Revisions>\n")
		for _, r := range f.Revisions {
			fmt.Fprintf(&b, `<Revision ID="%d" Name="%s" Mark="%s"/>`+"\n", r.Number, escape(r.Name), escape(r.Mark))
		}
		b.WriteString("</Revisions>\n")
	}
	f.writeSettings(&b)
	b.WriteString("</FinalDraft>\n")
	return []byte(b.String())
}

// typeName is an element type's FDX name (General for one not known).
func (f *File) typeName(element int) string {
	if name, ok := f.Elements[element]; ok {
		return name
	}
	return fdx.FDXGeneral
}

var alignments = map[int]string{1: "Center", 2: "Right", 3: "Full"}

// writeParagraphs writes a document's paragraphs; typed, with their
// element types (a title page's have none). A dual dialogue is its two
// speeches (each a Character and the Parentheticals and Dialogue after
// it) in a DualDialogue; an object of two documents anchored in a
// paragraph is one too, after it.
func (f *File) writeParagraphs(b *strings.Builder, d *Doc, typed bool) {
	duals := map[int]bool{}
	for _, i := range d.Duals {
		duals[i] = true
	}
	ps := d.Paragraphs
	for i := 0; i < len(ps); i++ {
		if duals[i] && typed {
			end := speechEnd(ps, speechEnd(ps, i))
			b.WriteString("<Paragraph>\n<DualDialogue>\n")
			f.writeParagraphs(b, &Doc{Paragraphs: ps[i:end]}, true)
			b.WriteString("</DualDialogue>\n</Paragraph>\n")
			i = end - 1
			continue
		}
		p := ps[i]
		var objects []*Object
		var body []Run
		for _, r := range p.Runs {
			if r.Object != nil && len(r.Object.Docs) >= 2 {
				objects = append(objects, r.Object)
				continue
			}
			body = append(body, r)
		}
		if len(body) > 0 || len(objects) == 0 {
			f.writeParagraph(b, p, body, typed)
		}
		for _, o := range objects {
			b.WriteString("<Paragraph>\n<DualDialogue>\n")
			for _, col := range o.Docs[:2] {
				f.writeParagraphs(b, col, true)
			}
			b.WriteString("</DualDialogue>\n</Paragraph>\n")
		}
	}
}

// speechEnd is where the speech at i ends: after its Character, the
// Parentheticals and Dialogue that follow it.
func speechEnd(ps []Paragraph, i int) int {
	if i >= len(ps) {
		return i
	}
	i++
	for i < len(ps) && (ps[i].Element == 5 || ps[i].Element == 6) {
		i++
	}
	return i
}

func (f *File) writeParagraph(b *strings.Builder, p Paragraph, runs []Run, typed bool) {
	b.WriteString("<Paragraph")
	if typed {
		b.WriteString(` Type="` + escape(f.typeName(p.Element)) + `"`)
	}
	if a, ok := alignments[p.Align]; ok {
		b.WriteString(` Alignment="` + a + `"`)
	}
	if p.Number != "" {
		b.WriteString(` Number="` + escape(p.Number) + `"`)
	}
	b.WriteString(">\n")
	wrote := false
	for _, r := range runs {
		if r.Object != nil {
			f.writeNote(b, r.Object)
			continue
		}
		writeText(b, r)
		wrote = true
	}
	if !wrote {
		b.WriteString("<Text></Text>\n")
	}
	b.WriteString("</Paragraph>\n")
}

// writeNote writes a script note: its document's paragraphs, or its text
// a paragraph a line.
func (f *File) writeNote(b *strings.Builder, o *Object) {
	b.WriteString(`<ScriptNote Color="" Name="" Type="ScriptNote">` + "\n")
	if len(o.Docs) > 0 {
		for _, p := range o.Docs[0].Paragraphs {
			f.writeParagraph(b, Paragraph{Element: 1}, plain(p.Runs), true)
		}
	} else {
		for _, line := range strings.Split(o.Text, "\n") {
			f.writeParagraph(b, Paragraph{Element: 1}, []Run{{Text: line}}, true)
		}
	}
	b.WriteString("</ScriptNote>\n")
}

// plain are runs without their objects (a note in a note).
func plain(rs []Run) []Run {
	var out []Run
	for _, r := range rs {
		if r.Object == nil {
			out = append(out, r)
		}
	}
	return out
}

func writeText(b *strings.Builder, r Run) {
	var style []string
	for _, s := range []struct {
		on   bool
		name string
	}{{r.Bold, "Bold"}, {r.Italic, "Italic"}, {r.Underline, "Underline"}, {r.AllCaps, "AllCaps"}} {
		if s.on {
			style = append(style, s.name)
		}
	}
	b.WriteString("<Text")
	if r.Revision > 0 {
		b.WriteString(` RevisionID="` + strconv.Itoa(r.Revision) + `"`)
	}
	if len(style) > 0 {
		b.WriteString(` Style="` + strings.Join(style, "+") + `"`)
	}
	b.WriteString(">" + escape(r.Text) + "</Text>\n")
}

// escape is text as XML text or an attribute's value (its line breaks
// and tabs as character references, which an attribute keeps).
func escape(s string) string {
	var b strings.Builder
	if err := xml.EscapeText(&b, []byte(s)); err != nil { // a Builder takes all
		return ""
	}
	return b.String()
}

// writeSettings writes the element types' definitions as FDX's
// ElementSettings, in the order of their numbers.
func (f *File) writeSettings(b *strings.Builder) {
	ids := make([]int, 0, len(f.Styles))
	general, hasGeneral := f.Styles[1]
	for id := range f.Styles {
		if _, ok := f.Elements[id]; !ok {
			continue
		}
		if _, builtin := builtin[id]; !builtin && hasGeneral && f.Styles[id] == general {
			// a type defined as General is (Lexington's writer makes New
			// Act so): Final Draft's defaults for it, not General's look
			continue
		}
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		var out bytes.Buffer
		if xml.NewEncoder(&out).EncodeElement(f.Styles[id].settings(f.typeName(id)),
			xml.StartElement{Name: xml.Name{Local: "ElementSettings"}}) == nil {
			b.Write(out.Bytes())
			b.WriteString("\n")
		}
	}
}
