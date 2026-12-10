// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package mddoc

import (
	"bytes"
	"cmp"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/cite"
	"github.com/LaPingvino/inquire/formats"
	"github.com/LaPingvino/inquire/images"
	"github.com/LaPingvino/inquire/markdown"
	"github.com/LaPingvino/inquire/model"
)

// Documents in and out through InQuire's format registry (package
// formats): Word, OpenDocument, RTF, Word 97–2003, EPUB, FictionBook and
// web pages read as Markdown; a Markdown document written as EPUB, RTF,
// FictionBook or LaTeX. No pandoc, no Calibre.

// Reads are the extensions ReadFile reads (a PDF is read as prose by
// pdfin.ReadProseFile; Markdown and text are themselves).
var Reads = []string{".docx", ".odt", ".rtf", ".doc", ".epub", ".fb2", ".html", ".htm", ".xhtml"}

// Exports are the formats Write writes through InQuire (by InQuire's
// names, which are Lexington's -to keys too).
var Exports = []string{"epub", "rtf", "fb2", "latex"}

// LeftOut says what InQuire does not read from a file of path's kind
// ("" when it keeps all a document needs, or it is no kind it reads):
// Word 97–2003's pictures, for one, leave no trace to count.
func LeftOut(path string) string {
	f, ok := formats.ForPath(path)
	if !ok || f.Name != "doc" {
		return ""
	}
	return strings.Join(f.Lossy, ", ")
}

// ReadFile reads the document at path (Reads) as Markdown, keeping its
// pictures: save (nil: none saved, the Markdown names files not there)
// puts each where the Markdown links it from. A web page's pictures
// beside it are copied too; one on the web stays a link, never fetched.
// dropped counts the images and objects left out, each marked in the
// text (<!-- image left out: … -->).
//
// The Markdown is the plain kind Accolade and Lexington print: no
// front matter (an office file's author is often its program), no
// styles, ids, sizes or divs, superscripts as their text.
func ReadFile(path string, save func(name string, data []byte) (string, error)) (md string, dropped int, err error) {
	ext := strings.ToLower(filepath.Ext(path))
	f, ok := formats.ForPath(path)
	if !ok || !f.CanRead() || !slices.Contains(Reads, ext) {
		return "", 0, fmt.Errorf("%w: %s", ErrFormat, ext)
	}
	b, err := formats.ReadFile(path, formats.Options{})
	if err != nil {
		return "", 0, err
	}
	b.Meta = bundle.Meta{Kind: b.Meta.Kind}
	if b.Meta.Kind == "slides" {
		b.Meta.Kind = "document"
	}
	dropped = plain(b)
	refs := map[string]string{}
	if save != nil {
		dropped += savePictures(b, save, refs)
	}
	mdf, _ := formats.Lookup("markdown")
	var out bytes.Buffer
	err = mdf.Write(b, &out, formats.Options{WriteAsset: func(name string, _ []byte) (string, error) {
		return refs[name], nil // saved above ("": as it is)
	}})
	return out.String(), dropped, err
}

// leftOut is the mark of a picture or object left out.
func leftOut(what string) model.Inline {
	what = strings.NewReplacer("--", "- -", "\n", " ").Replace(strings.TrimSpace(what))
	return model.Inline{Kind: model.RawInline, URL: formatHTML, Text: "<!-- " + what + " -->"}
}

// imageLeftOut is the mark of a picture left out, by its alt text.
func imageLeftOut(in model.Inline) model.Inline {
	alt := strings.TrimSpace(model.PlainText(in.Children))
	if alt == "" {
		alt = strings.TrimSpace(in.Text)
	}
	if alt == "" {
		alt = path.Base(in.URL)
	}
	return leftOut("image left out: " + alt)
}

// plain makes b's document plain Markdown (ReadFile), its pictures that
// have no data marked left out; it counts those, and the objects left
// out.
func plain(b *bundle.Bundle) (dropped int) {
	var blocks func(bs []*model.Block) []*model.Block
	var inlines func(ins []model.Inline) []model.Inline
	inlines = func(ins []model.Inline) []model.Inline {
		var out []model.Inline
		for _, in := range ins {
			in.Attr = model.Attr{}
			switch in.Kind {
			case model.Sub, model.Sup, model.Span:
				out = append(out, inlines(in.Children)...)
				continue
			case model.Image:
				if !havePicture(b, in.URL) {
					dropped++
					out = append(out, imageLeftOut(in))
					continue
				}
			case model.RawInline:
				switch in.URL {
				case formatHTML, "markdown":
				case "latex", "tex":
					in = model.Inline{Kind: model.RawInline, URL: "markdown", Text: "$" + in.Text + "$"}
				default:
					dropped++
					out = append(out, leftOut("object left out"))
					continue
				}
			}
			in.Children = inlines(in.Children)
			out = append(out, in)
		}
		return out
	}
	blocks = func(bs []*model.Block) []*model.Block {
		var out []*model.Block
		for _, bl := range bs {
			bl.Attr = model.Attr{}
			switch bl.Kind {
			case model.Div:
				out = append(out, blocks(bl.Children)...)
				continue
			case model.Raw:
				dropped++
				out = append(out, &model.Block{Kind: model.Para, Inlines: []model.Inline{leftOut("object left out")}})
				continue
			}
			bl.Inlines = inlines(bl.Inlines)
			for _, row := range bl.Rows {
				for i := range row {
					row[i] = inlines(row[i])
				}
			}
			bl.Children = blocks(bl.Children)
			out = append(out, bl)
		}
		return out
	}
	b.Doc.Blocks = blocks(b.Doc.Blocks)
	return dropped
}

// havePicture tells whether the picture at url is there: in the bundle,
// on the web, or in the address itself (data:).
func havePicture(b *bundle.Bundle, url string) bool {
	switch {
	case url == "":
		return false
	case images.IsRemote(url), strings.HasPrefix(strings.ToLower(url), "data:"):
		return true
	}
	_, ok := b.Files[url]
	return ok
}

// savePictures saves the pictures b's document shows with save, refs
// their new addresses by their names in b; one that could not be saved
// is marked left out, and counted.
func savePictures(b *bundle.Bundle, save func(name string, data []byte) (string, error),
	refs map[string]string) (dropped int) {
	failed := map[string]bool{}
	model.WalkInlines(b.Doc.Blocks, func(in *model.Inline) {
		if in.Kind != model.Image || refs[in.URL] != "" || failed[in.URL] {
			return
		}
		data, ok := b.Files[in.URL]
		if !ok {
			return // on the web, or data:
		}
		ref, err := save(path.Base(in.URL), data)
		if err != nil || ref == "" {
			failed[in.URL] = true
			return
		}
		refs[in.URL] = ref
	})
	if len(failed) == 0 {
		return 0
	}
	var mark func(ins []model.Inline)
	mark = func(ins []model.Inline) {
		for i := range ins {
			if ins[i].Kind == model.Image && failed[ins[i].URL] {
				dropped++
				ins[i] = imageLeftOut(ins[i])
				continue
			}
			mark(ins[i].Children)
		}
	}
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		mark(bl.Inlines)
		for _, row := range bl.Rows {
			for _, c := range row {
				mark(c)
			}
		}
		return true
	})
	return dropped
}

// export writes the document text as an InQuire format (Exports): its
// body with its citations in its style (CitedBody), its pictures
// (p.Pics), titled title, by its front matter's author.
func (p Setup) export(format, text, title string) ([]byte, error) {
	f, ok := formats.Lookup(format)
	if !ok || !f.CanWrite() {
		return nil, fmt.Errorf("%w: %s", ErrFormat, format)
	}
	body := strings.ReplaceAll(p.CitedBody(text), cite.EntryMark, "")
	var asset func(name string) ([]byte, bool)
	if p.Pics != nil {
		asset = func(name string) ([]byte, bool) {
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
	b, err := markdown.ImportWith(body, asset)
	if err != nil {
		return nil, err
	}
	b.Meta.Kind = "document" // a story's rules and page breaks make no slides
	b.Meta.Title = cmp.Or(FrontMatterValue(text, "title"), title)
	b.Meta.Author = FrontMatterValue(text, "author")
	b.Meta.Date = FrontMatterValue(text, "date")
	b.Meta.Lang = FrontMatterValue(text, "lang")
	if p.Paper != "" {
		b.Meta.Paper = p.Paper
	}
	var out bytes.Buffer
	if err := f.Write(b, &out, formats.Options{}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
