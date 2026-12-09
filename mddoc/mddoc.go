// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

// Package mddoc writes a Markdown document — prose, not a screenplay —
// as a web page, Word, OpenDocument, a PDF or plain text, with its page
// setup (the paper, a title page, where the notes print), its pictures
// and its citations (cite: in the front matter's csl: style, from its
// library), and reads Word, OpenDocument and web pages back as Markdown.
// It puts prose and cite together as Accolade's Export and Live Preview
// use them; lexington notes.md notes.pdf (cli) is the same.
package mddoc

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"

	"github.com/LaPingvino/lexington/cite"
	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/images"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/prose"
	"github.com/LaPingvino/lexington/syntax"
)

// Setup is a Markdown document's page setup, and what printing it needs
// besides its text.
type Setup struct {
	Paper           string // "", letter, a4, a5
	TitlePage       bool
	NotesAt         prose.NotesPlace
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

// NotesPlaces are the notes' places as kept (a setting's value), in
// prose.NotesPlace's order.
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

// Title is a document's title: its body's first heading, else name's
// base without its extension.
func Title(body, name string) string {
	if t := prose.FromMarkdown(body).Title; t != "" {
		return t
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

// Doc is the document to print: its body, title, paper and title page.
func (p Setup) Doc(text, title string, titlePage []string) *prose.Doc {
	d := prose.FromMarkdown(p.CitedBody(text))
	d.Title = cmp.Or(d.Title, title)
	d.Paper, d.TitlePage = p.Paper, titlePage
	d.NotesAt, d.NotesPerChapter = p.NotesAt, p.NotesPerChapter
	d.Images, d.AltCaptions = p.Pics, p.AltCaptions
	return d
}

// HTML is the document as a web page, titlePage its title page's lines.
func (p Setup) HTML(text, title string, titlePage []string) ([]byte, error) {
	var body bytes.Buffer
	if err := prose.MarkdownHTML([]byte(p.CitedBody(text)), &body); err != nil {
		return nil, err
	}
	// the bibliography's entries, with a hanging indent
	page := strings.ReplaceAll(body.String(), "<p>"+cite.EntryMark, `<p class="csl-entry">`)
	var out bytes.Buffer
	fmt.Fprintf(&out, `<!doctype html><html><head><meta charset="utf-8"><title>%s</title>`+
		`<style>body{font:12pt/1.5 Georgia,serif;max-width:40em;margin:2em auto;padding:0 1em}`+
		`img{max-width:100%%}pre,code{font-family:monospace}blockquote{margin-left:1.5em;font-style:italic}`+
		`.csl-entry{padding-left:2em;text-indent:-2em}%s</style></head><body>`,
		strings.NewReplacer("&", "&amp;", "<", "&lt;").Replace(title), p.PageCSS())
	out.WriteString(TitlePageHTML(titlePage))
	out.WriteString(strings.ReplaceAll(page, cite.EntryMark, ""))
	out.WriteString("</body></html>\n")
	return out.Bytes(), nil
}

// PDFMissing says what of the document its PDF cannot print as written
// in fonts ("" if it prints all of it).
func (p Setup) PDFMissing(text string, fonts prose.PDFFonts) string {
	return prose.FromMarkdown(p.CitedBody(text)).PDFMissing(fonts)
}

// PDF is the document's PDF, and its pages.
func (p Setup) PDF(text, title string, titlePage []string, fonts prose.PDFFonts) ([]byte, pdf.Drawing, error) {
	var b bytes.Buffer
	d, err := p.Doc(text, title, titlePage).WritePDF(&b, fonts)
	return b.Bytes(), d, err
}

// Formats are the formats Write writes, by their extensions.
var Formats = []string{"html", "docx", "odt", "pdf", "md", "txt"}

// formatDOCX is Word's format, by its extension.
const formatDOCX = "docx"

// ErrFormat: a format Write does not write.
var ErrFormat = errors.New("not a format a Markdown document is written as")

// Write is the document text as format (Formats: html, docx, odt, pdf,
// md, txt): the front matter and the notes left out (as a preview shows
// it), except in the Markdown as written. A PDF is written in fonts; one
// that cannot print all of the document (letters its fonts have not
// got) is an error naming what (PDFMissing): a browser prints those.
func (p Setup) Write(format, text, title string, titlePage []string, fonts prose.PDFFonts) ([]byte, error) {
	switch format {
	case "md":
		return []byte(text), nil
	case "txt":
		return []byte(prose.FromMarkdown(p.CitedBody(text)).Plain()), nil
	case "html":
		return p.HTML(text, title, titlePage)
	case formatDOCX, "odt":
		d := p.Doc(text, title, titlePage)
		var b bytes.Buffer
		var err error
		if format == formatDOCX {
			err = d.WriteDOCX(&b)
		} else {
			err = d.WriteODT(&b)
		}
		return b.Bytes(), err
	case "pdf":
		if missing := p.PDFMissing(text, fonts); missing != "" {
			return nil, fmt.Errorf("the PDF cannot print the document as written (%s)", missing)
		}
		data, _, err := p.PDF(text, title, titlePage, fonts)
		return data, err
	}
	return nil, fmt.Errorf("%w: %s", ErrFormat, format)
}

// Reads are the extensions Read reads (a PDF is read as prose by
// pdfin.ReadProseFile; Markdown and text are themselves).
var Reads = []string{".docx", ".odt", ".html", ".htm", ".xhtml"}

// Read reads a Word document, an OpenDocument text or a web page (by its
// extension, ext) as a prose document.
func Read(data []byte, ext string) (*prose.Doc, error) {
	switch strings.ToLower(ext) {
	case ".docx":
		return prose.ReadDOCX(bytes.NewReader(data), int64(len(data)))
	case ".odt":
		return prose.ReadODT(bytes.NewReader(data), int64(len(data)))
	case ".html", ".htm", ".xhtml":
		return prose.ReadHTML(bytes.NewReader(data))
	}
	return nil, fmt.Errorf("%w: %s", ErrFormat, ext)
}

// ReadFile reads the document at path (Read) as Markdown, keeping its
// pictures: save (nil: none saved, the Markdown names files not there)
// puts each where the Markdown links it from. A web page's pictures
// beside it are copied too; one on the web stays a link, never fetched.
// dropped counts the images and objects left out.
func ReadFile(path string, save func(name string, data []byte) (string, error)) (md string, dropped int, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", 0, err
	}
	d, err := Read(data, filepath.Ext(path))
	if err != nil {
		return "", 0, err
	}
	if save != nil {
		dir := images.Dir(filepath.Dir(path))
		d.EachImage(func(img *prose.Image) {
			if img.Data == nil && !images.IsRemote(img.Src) && !strings.HasPrefix(strings.ToLower(img.Src), "data:") {
				if p := images.New(dir).Load(img.Src); p.Data != nil {
					img.Data, img.Src = p.Orig, filepath.Base(filepath.FromSlash(img.Src))
				}
			}
		})
		_ = d.SaveImages(save) //nolint:errcheck // one that could not be saved is left out (a comment), as before
	}
	return d.Markdown(), d.Dropped + d.Unsaved(), nil
}
