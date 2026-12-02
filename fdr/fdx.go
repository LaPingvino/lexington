package fdr

import (
	"encoding/xml"
	"fmt"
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
	if len(f.Revisions) > 0 {
		b.WriteString("<Revisions>\n")
		for _, r := range f.Revisions {
			fmt.Fprintf(&b, `<Revision ID="%d" Name="%s" Mark="%s"/>`+"\n", r.Number, escape(r.Name), escape(r.Mark))
		}
		b.WriteString("</Revisions>\n")
	}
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
// element types (a title page's have none).
func (f *File) writeParagraphs(b *strings.Builder, d *Doc, typed bool) {
	for _, p := range d.Paragraphs {
		var duals []*Object
		var body []Run
		for _, r := range p.Runs {
			if r.Object != nil && len(r.Object.Docs) >= 2 {
				duals = append(duals, r.Object)
				continue
			}
			body = append(body, r)
		}
		if len(body) > 0 || len(duals) == 0 {
			f.writeParagraph(b, p, body, typed)
		}
		for _, o := range duals {
			b.WriteString("<Paragraph>\n<DualDialogue>\n")
			for _, col := range o.Docs[:2] {
				f.writeParagraphs(b, col, true)
			}
			b.WriteString("</DualDialogue>\n</Paragraph>\n")
		}
	}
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
