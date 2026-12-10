package cli

import (
	"bytes"
	"cmp"
	"fmt"
	"io"
	"strings"

	"github.com/LaPingvino/inquire/formats"
	inqmd "github.com/LaPingvino/inquire/markdown"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/markdown"
	"github.com/LaPingvino/lexington/office"
	"github.com/LaPingvino/lexington/titlepage"
)

// inquireWriter writes a screenplay as Markdown through InQuire: its
// Markdown, read by InQuire and written by its Markdown writer, titled
// and authored as its title page is (it was pandoc's before).
type inquireWriter struct {
	format    string // InQuire's name for it (formats.Lookup)
	titlePage *titlepage.Template
}

func (w *inquireWriter) Write(out io.Writer, screenplay lex.Screenplay) error {
	f, ok := formats.Lookup(w.format)
	if !ok || !f.CanWrite() {
		return fmt.Errorf("InQuire writes no %s", w.format)
	}
	var md bytes.Buffer
	if err := (&markdown.MarkdownWriter{TitlePage: w.titlePage}).Write(&md, screenplay); err != nil {
		return fmt.Errorf("converting to Markdown: %w", err)
	}
	// LaTeX's page breaks (pandoc's raw TeX) are no text in these
	text := strings.ReplaceAll(md.String(), "\n\\newpage\n", "\n")
	b, err := inqmd.Import(text)
	if err != nil {
		return err
	}
	b.Meta.Kind = "document" // a title page's rule makes no slides
	title, author := titleAuthor(screenplay)
	b.Meta.Title = cmp.Or(title, b.Meta.Title)
	b.Meta.Author = cmp.Or(author, b.Meta.Author)
	return f.Write(b, out, formats.Options{})
}

// bundleWriter writes a screenplay as one of InQuire's document formats
// (.doc, EPUB, RTF, FictionBook): laid out as a document (office.Bundle:
// a paragraph style an element, the title page, page breaks, dual
// dialogue) and written by InQuire's format registry, titled and
// authored as its title page is.
type bundleWriter struct {
	format string // InQuire's name for it (formats.Lookup)
	opt    office.BundleOptions
}

func (w *bundleWriter) Write(out io.Writer, screenplay lex.Screenplay) error {
	f, ok := formats.Lookup(w.format)
	if !ok || !f.CanWrite() {
		return fmt.Errorf("InQuire writes no %s", w.format)
	}
	b, err := office.Bundle(screenplay, w.opt)
	if err != nil {
		return err
	}
	title, author := titleAuthor(screenplay)
	b.Meta.Title = cmp.Or(title, b.Meta.Title)
	b.Meta.Author = cmp.Or(author, b.Meta.Author)
	return f.Write(b, out, formats.Options{})
}
