// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

// Package mddoc writes a Markdown document — prose, not a screenplay —
// as a web page, Word, OpenDocument, a PDF, plain text, EPUB, RTF,
// FictionBook or LaTeX, with its page setup (the paper, a title page,
// where the notes print), its pictures and its citations (cite: in the
// front matter's csl: style, from its library), and reads Word,
// OpenDocument, RTF, EPUB, FictionBook and web pages back as Markdown.
// All of it goes through InQuire's one model of a document (Bundle):
// its format registry reads and writes, its typesetter (render) lays the
// PDF out, in the looks of manuscript.toml (the PDF) and office.toml
// (Word, OpenDocument, RTF).
// It is InQuire and cite together as Accolade's Export and Live Preview
// use them; lexington notes.md notes.pdf (cli) is the same.
package mddoc

import (
	"bytes"
	"cmp"
	_ "embed" // the style sheets
	"errors"
	"fmt"
	"html"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/cite"
	"github.com/LaPingvino/inquire/formats"
	inqhtml "github.com/LaPingvino/inquire/html"
	"github.com/LaPingvino/inquire/images"
	"github.com/LaPingvino/inquire/markdown"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/plaintext"
	"github.com/LaPingvino/inquire/render"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/syntax"
	"github.com/LaPingvino/inquire/typeset"
	"github.com/LaPingvino/lexington/fountain"
)

// Setup is a Markdown document's page setup, and what printing it needs
// besides its text.
type Setup struct {
	Paper           string // "", letter, a4, a5
	TitlePage       bool
	NotesAt         string // where a PDF's notes print: one of NotesPlaces ("": at the page's foot)
	NotesPerChapter bool
	AltCaptions     bool           // a picture without a title has its alt text as caption
	Pics            *images.Loader // the document's pictures (nil: none read)
	Lib             *cite.Library  // the library its citations cite from (nil: as written)
	Cite            CiteExport     // pandoc's export: the library and style it cites with
}

// Papers are the papers a document can be printed on, besides the
// default ("": A4 in Word, ODT and PDF, the printer's for a web page).
var Papers = []string{"letter", "a4", "a5"}

// paperLetter is US Letter, as a paper is named.
const paperLetter = "letter"

// NotesPlaces are the notes' places (Setup.NotesAt, a setting's value):
// at the foot of the page, after each chapter, after the text
// (layout.toml's notes).
var NotesPlaces = []string{"", "chapter", "end"}

// Accolade's end blocks of a Markdown document: its character list,
// then its notes, HTML comments at its end.
var (
	notesBlock      = fountain.BlockMarks{Open: "<!-- Notes", Close: "-->", Escaped: "-- >"}
	charactersBlock = fountain.BlockMarks{Open: "<!-- Characters", Close: "-->", Escaped: "-- >"}
)

// EndByte is where a Markdown document's own text ends: before
// Accolade's end blocks (its character list, its notes).
func EndByte(text string) int {
	end := len(text)
	if i, _ := notesBlock.At(text); i >= 0 {
		end = i
	}
	if i, _ := charactersBlock.At(text[:end]); i >= 0 {
		end = i
	}
	return end
}

// BodyOf is text without its front matter and Accolade's end blocks.
func BodyOf(text string) string {
	text = text[:EndByte(text)]
	lines := strings.Split(text, "\n")
	kinds := syntax.ClassifyMarkdown(lines)
	i := 0
	for i < len(kinds) && kinds[i] == syntax.MdFrontMatter {
		i++
	}
	return strings.Join(lines[i:], "\n")
}

// Title is a document's title: its body's first heading of level 1,
// else name's base without its extension.
func Title(body, name string) string {
	for _, b := range markdown.Blocks(body, false) {
		if b.Kind == model.Heading && b.Level == 1 {
			if t := strings.Join(strings.Fields(model.PlainText(b.Inlines)), " "); t != "" {
				return t
			}
			break
		}
	}
	return strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
}

// TitleOf is Title of text as p prints it.
func (p Setup) TitleOf(text, name string) string { return Title(BodyOf(text), name) }

// TitleLines is the title page's lines for text (named name): its title
// — the front matter's title:, else its first heading, else the name —
// and the front matter's author:, if it has one.
func (p Setup) TitleLines(text, name string) []string {
	lines := []string{p.TitleOf(text, name)}
	if t := FrontMatterValue(text, "title"); t != "" {
		lines[0] = t
	}
	if a := FrontMatterValue(text, "author"); a != "" {
		lines = append(lines, a)
	}
	return lines
}

// TitlePageOf is the title page's lines with the page setup (nil: none).
func (p Setup) TitlePageOf(text, name string) []string {
	if !p.TitlePage {
		return nil
	}
	return p.TitleLines(text, name)
}

// FrontMatterValue is the front matter's value for key ("" without one).
func FrontMatterValue(text, key string) string {
	lines := strings.Split(text, "\n")
	kinds := syntax.ClassifyMarkdown(lines)
	for i := 0; i < len(kinds) && kinds[i] == syntax.MdFrontMatter; i++ {
		if k, v, ok := strings.Cut(lines[i], ":"); ok && strings.EqualFold(strings.TrimSpace(k), key) {
			if v = strings.Trim(strings.TrimSpace(v), `"'`); v != "" {
				return v
			}
		}
	}
	return ""
}

// PageCSS is the web page's paper and title page style: nothing for the
// defaults, so the page is as it was.
func (p Setup) PageCSS() string {
	var css string
	if p.Paper != "" {
		size := map[string]string{paperLetter: paperLetter, "a4": "A4", "a5": "A5"}[strings.ToLower(p.Paper)]
		css += "@page{size:" + size + "}"
	}
	if p.TitlePage {
		css += ".title-page{text-align:center;padding-top:30vh;break-after:page;page-break-after:always}" +
			".title-page .title{font-size:2em;margin-bottom:1em}"
	}
	return css
}

// TitlePageHTML is the title page's lines as the web page's.
func TitlePageHTML(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<section class="title-page">`)
	for i, l := range lines {
		class := "by"
		if i == 0 {
			class = "title"
		}
		b.WriteString(`<p class="` + class + `">` + html.EscapeString(l) + `</p>`)
	}
	b.WriteString("</section>")
	return b.String()
}

// CitedBody is the part of a Markdown document that is shown and
// printed, its citations in its style and its bibliography added when it
// has a library (p.Lib; nil: the citations as written). The style is the
// front matter's csl: (a .csl file, or apa, chicago-author-date, ieee,
// vancouver: cite's built-in ones), else cite's own author-date one.
func (p Setup) CitedBody(text string) string {
	front := cite.FrontOf(text)
	return cite.RenderWith(BodyOf(text), p.Lib, front.Nocite, cite.StyleOf(front.CSL, p.Lib))
}

// The looks of the formats with pages: the PDF's, and Word's,
// OpenDocument's and RTF's (InQuire's style sheets, over its defaults).
var (
	//go:embed manuscript.toml
	manuscriptTOML string
	//go:embed office.toml
	officeTOML string
	sheets     struct {
		once        sync.Once
		pdf, office *style.Sheet
	}
)

// sheet is the look a format is written in: the PDF's, the office
// formats', else InQuire's own (nil).
func sheet(format string) *style.Sheet {
	sheets.once.Do(func() {
		var err error
		if sheets.pdf, err = style.Parse(manuscriptTOML); err != nil {
			panic(err)
		}
		if sheets.office, err = style.Parse(officeTOML); err != nil {
			panic(err)
		}
	})
	switch format {
	case formatPDF:
		return sheets.pdf
	case formatDOCX, formatODT, "rtf", "doc":
		return sheets.office
	}
	return nil
}

// Bundle is the document as InQuire's model, to write as format: its
// body with its citations in its style (CitedBody), titled title (its
// front matter's title: first), by its front matter's author, in its
// language, on the paper, with the title page's lines (none: no title
// page), its notes where p says, its pictures (p.Pics), in the look of
// the format. With AltCaptions a picture on a line of its own without a
// title has its alt text as its title, its caption.
func (p Setup) Bundle(format, text, title string, titlePage []string) (*bundle.Bundle, error) {
	b, err := markdown.ImportDocument(p.CitedBody(text), p.asset())
	if err != nil {
		return nil, err
	}
	b.Meta.Title = cmp.Or(FrontMatterValue(text, "title"), title)
	b.Meta.Author = FrontMatterValue(text, "author")
	b.Meta.Date = FrontMatterValue(text, "date")
	b.Meta.Lang = FrontMatterValue(text, "lang")
	b.Meta.Paper = p.Paper
	if len(titlePage) > 0 {
		b.Layout.Page.TitlePage = true
		b.Meta.Title, b.Meta.Author = titlePage[0], ""
		if len(titlePage) > 1 {
			b.Meta.Author = titlePage[1]
		}
	}
	b.Layout.Page.Notes, b.Layout.Page.NotesPerChapter = p.NotesAt, p.NotesPerChapter
	if sh := sheet(format); sh != nil {
		b.Styles = sh
	}
	if p.AltCaptions {
		altCaptions(b.Doc.Blocks)
	}
	if sheet(format) == sheets.office {
		b.Doc.Blocks = captioned(b.Doc.Blocks)
	}
	return b, nil
}

// asset reads the pictures the text names (nil without p.Pics).
func (p Setup) asset() func(name string) ([]byte, bool) {
	if p.Pics == nil {
		return nil
	}
	return func(name string) ([]byte, bool) {
		pic := p.Pics.Load(name)
		if pic == nil || pic.Err != nil {
			return nil, false
		}
		data := pic.Data
		if data == nil {
			data = pic.Orig
		}
		return data, data != nil
	}
}

// captioned puts each picture on a line of its own that has a title
// (its caption) over a paragraph of its own in the Caption style, as Word
// and OpenDocument keep a caption (a PDF prints the title as one).
func captioned(bs []*model.Block) []*model.Block {
	var out []*model.Block
	for _, b := range bs {
		b.Children = captioned(b.Children)
		out = append(out, b)
		if pic := picture(b); pic != nil && pic.Title != "" {
			out = append(out, &model.Block{Kind: model.Para, Attr: model.Attr{Classes: []string{"Caption"}},
				Inlines: []model.Inline{model.T(pic.Title)}})
			pic.Title = ""
		}
	}
	return out
}

// picture is the picture a paragraph is, when it holds one alone (and
// spaces); nil if it is not one.
func picture(b *model.Block) *model.Inline {
	if b.Kind != model.Para {
		return nil
	}
	var pic *model.Inline
	for i := range b.Inlines {
		switch in := &b.Inlines[i]; {
		case in.Kind == model.Image && pic == nil:
			pic = in
		case in.Kind == model.SoftBreak, in.Kind == model.Text && strings.TrimSpace(in.Text) == "":
		default:
			return nil
		}
	}
	return pic
}

// altCaptions gives each picture on a line of its own without a title
// its alt text as its title, its caption.
func altCaptions(bs []*model.Block) {
	model.Walk(bs, func(b, _ *model.Block) bool {
		if pic := picture(b); pic != nil && pic.Title == "" {
			pic.Title = pic.Text
		}
		return true
	})
}

// HTML is the document as a web page, titlePage its title page's lines.
func (p Setup) HTML(text, title string, titlePage []string) ([]byte, error) {
	b, err := markdown.ImportDocument(p.CitedBody(text), nil) // its pictures as the text names them
	if err != nil {
		return nil, err
	}
	if p.AltCaptions {
		altCaptions(b.Doc.Blocks)
	}
	f := inqhtml.NewFragment(b, inqhtml.Options{})
	var body strings.Builder
	f.Blocks(&body, b.Doc.Blocks)
	f.Notes(&body)
	var out bytes.Buffer
	fmt.Fprintf(&out, `<!doctype html><html><head><meta charset="utf-8"><title>%s</title>`+
		`<style>body{font:12pt/1.5 Georgia,serif;max-width:40em;margin:2em auto;padding:0 1em}`+
		`img{max-width:100%%}pre,code{font-family:monospace}blockquote{margin-left:1.5em;font-style:italic}`+
		`.Bibliography{padding-left:2em;text-indent:-2em}%s</style></head><body>`,
		strings.NewReplacer("&", "&amp;", "<", "&lt;").Replace(title), p.PageCSS())
	out.WriteString(TitlePageHTML(titlePage))
	out.WriteString(body.String())
	out.WriteString("</body></html>\n")
	return out.Bytes(), nil
}

// PDFMissing says what of the document its PDF cannot print as written
// in fonts ("" if it prints all of it).
func (p Setup) PDFMissing(text string, fonts typeset.PDFFonts) string {
	b, err := markdown.ImportDocument(p.CitedBody(text), nil)
	if err != nil {
		return ""
	}
	return typeset.Missing(plaintext.Plain(b.Doc), FrontMatterValue(text, "lang"), fonts)
}

// PDF is the document's PDF, and its pages.
func (p Setup) PDF(text, title string, titlePage []string, fonts typeset.PDFFonts) ([]byte, canvas.Drawing, error) {
	b, err := p.Bundle(formatPDF, text, title, titlePage)
	if err != nil {
		return nil, canvas.Drawing{}, err
	}
	var out bytes.Buffer
	res, err := render.PDF(b, &out, render.Options{Fonts: &fonts})
	if err != nil {
		return nil, canvas.Drawing{}, err
	}
	return out.Bytes(), res.Drawing, nil
}

// Formats are the formats Write writes, by their extensions: a web
// page, Word, OpenDocument, a PDF, the Markdown, plain text, then
// InQuire's e-books and LaTeX (Exports).
var Formats = append([]string{formatHTML, formatDOCX, formatODT, formatPDF, "md", "txt"}, Exports...)

// The formats by their extensions.
const formatDOCX, formatODT, formatPDF, formatHTML = "docx", "odt", "pdf", "html"

// ErrFormat: a format Write does not write.
var ErrFormat = errors.New("not a format a Markdown document is written as")

// Write is the document text as format (Formats): the front matter and
// the notes left out (as a preview shows it), except in the Markdown as
// written. A PDF is written in fonts; one that cannot print all of the
// document (letters its fonts have not got) is an error naming what
// (PDFMissing): a browser prints those. Word and OpenDocument have the
// title page too; an e-book's title is its own.
func (p Setup) Write(format, text, title string, titlePage []string, fonts typeset.PDFFonts) ([]byte, error) {
	switch format {
	case "md":
		return []byte(text), nil
	case formatHTML:
		return p.HTML(text, title, titlePage)
	case formatPDF:
		if missing := p.PDFMissing(text, fonts); missing != "" {
			return nil, fmt.Errorf("the PDF cannot print the document as written (%s)", missing)
		}
		data, _, err := p.PDF(text, title, titlePage, fonts)
		return data, err
	}
	if !slices.Contains(Formats, format) {
		return nil, fmt.Errorf("%w: %s", ErrFormat, format)
	}
	f, ok := formats.Lookup(cmp.Or(map[string]string{"txt": "text"}[format], format))
	if !ok || !f.CanWrite() {
		return nil, fmt.Errorf("%w: %s", ErrFormat, format)
	}
	if format != formatDOCX && format != formatODT {
		titlePage = nil
	}
	b, err := p.Bundle(format, text, title, titlePage)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := f.Write(b, &out, formats.Options{}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
