package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/formats"
	"github.com/LaPingvino/inquire/images"
	"github.com/LaPingvino/inquire/pdfread"
	"github.com/LaPingvino/inquire/typeset/notosans"

	"github.com/LaPingvino/lexington/bundle"
	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/mddoc"
)

// Lexington names itself the maker of the DOCX and ODT files it writes.
func init() { formats.SetGenerator("Lexington") }

// Markdown documents (prose, not a screenplay): a .md file, or a bundle
// holding Markdown (a .textbundle's, an .accolade of Accolade's Markdown
// documents, a version of a document beside a script), written as a web
// page, Word, OpenDocument, a PDF or plain text by mddoc, with its page
// setup (-page, -doctitlepage, -notes, -notesperchapter, -altcaptions)
// and its citations (its front matter's bibliography:, else a library
// beside it or in its bundle, else -library; in its csl: style); as
// EPUB, RTF, FictionBook and LaTeX through InQuire, as the rest pandoc
// writes with pandoc. And the other way: Word (DOCX and 97–2003 .doc),
// OpenDocument, RTF, EPUB, FictionBook, a web page or a PDF read as
// prose, into Markdown (notes.docx notes.md), the pictures kept beside it.

// formatMarkdown is a Markdown document's own key, as its extension
// says it (-to md); -to markdown is the screenplay's, through InQuire.
const formatMarkdown = "md"

// formatPandocMarkdown is the screenplay's Markdown, written through
// InQuire's Markdown writer (once pandoc's); formatDOC Word 97–2003's;
// ocrRedo is -ocr's choice to read a scan's text layer again.
const (
	formatPandocMarkdown = "markdown"
	formatDOC            = "doc"
	ocrRedo              = "redo"
)

// isMarkdownName tells whether a file's name is a Markdown document's.
func isMarkdownName(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown", ".mdown", ".mkd":
		return true
	}
	return false
}

// proseIn tells whether o's input is read as prose: a Markdown document
// (by its name, -from md, or a bundle holding Markdown), or a document
// that is read into Markdown (Word, OpenDocument, a web page or a PDF
// with a .md output).
func proseIn(o Options, src *bundle.Bundle) bool {
	switch {
	case src != nil:
		return src.Kind() == bundle.Markdown
	case o.in != nil:
		return o.From == formatMarkdown
	case o.From == formatMarkdown || o.From == formatPandocMarkdown:
		return true
	case o.From == "" && isMarkdownName(o.Input):
		return true
	}
	return proseOut(o) && proseReads(o.Input)
}

// proseOut tells whether o writes a Markdown document (-to md, a .md
// output).
func proseOut(o Options) bool {
	return o.To == formatMarkdown || o.To == "" && isMarkdownName(o.Output)
}

// proseReads tells whether a file is one prose reads into Markdown.
func proseReads(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return slices.Contains(mddoc.Reads, ext) || ext == ".pdf"
}

// proseConvert converts a Markdown document (or a document into one).
func proseConvert(ctx context.Context, o Options, src *bundle.Bundle) error {
	text, err := proseText(ctx, o)
	if err != nil {
		return err
	}
	to := o.To
	if to == "" {
		to = strings.TrimPrefix(strings.ToLower(filepath.Ext(o.Output)), ".")
	}
	switch to {
	case "", formatPandocMarkdown, "mdown", "mkd":
		to = formatMarkdown
	case "text":
		to = "txt"
	case "htm":
		to = internal.FormatHTML
	case "tex":
		to = internal.FormatLaTeX
	}
	setup, err := proseSetup(o, src, text)
	if err != nil {
		return err
	}
	name := o.Input
	if src != nil {
		name = src.Path
	}
	title := setup.TitleOf(text, name)
	titlePage := setup.TitlePageOf(text, name)
	var data []byte
	if slices.Contains(mddoc.Formats, to) {
		data, err = setup.Write(to, text, title, titlePage, notosans.Fonts())
	} else {
		data, err = pandocProse(o, to, text, title, src)
	}
	if err != nil {
		return err
	}
	return writeProse(o, data)
}

// proseText is o's input as a Markdown document's text: a Markdown file
// as it is (without a byte order mark), any other read as prose.
func proseText(ctx context.Context, o Options) (text string, err error) {
	if o.in == nil && o.Input != "-" && !isMarkdownName(o.Input) && o.From != formatMarkdown && proseReads(o.Input) {
		if strings.EqualFold(filepath.Ext(o.Input), ".pdf") {
			return prosePDF(ctx, o)
		}
		var save func(name string, data []byte) (string, error)
		if out := cmpOr(o.final, o.Output); out != "-" && !isBundleOutput(out) {
			save = mddoc.PicturesBeside(out, func(name string, data []byte) error {
				return os.WriteFile(name, data, 0o644)
			})
		}
		var dropped int
		text, dropped, err = mddoc.ReadFile(o.Input, save)
		if dropped > 0 {
			fmt.Fprintf(os.Stderr, "%s: %d pictures or objects left out\n", filepath.Base(o.Input), dropped)
		}
		if lost := mddoc.LeftOut(o.Input); lost != "" && err == nil {
			fmt.Fprintf(os.Stderr, "%s: not read from this kind of file: %s\n", filepath.Base(o.Input), lost)
		}
		return text, err
	}
	in, closeIn, err := openInput(o)
	if err != nil {
		return "", err
	}
	data, err := io.ReadAll(in)
	if err = errors.Join(err, closeIn()); err != nil {
		return "", err
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		return "", fmt.Errorf("%s is not UTF-8 text", o.Input)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n"), nil
}

// prosePDF reads a PDF as prose, as Markdown: its scanned pages with OCR
// as -ocr says, in -scenein's language.
func prosePDF(ctx context.Context, o Options) (string, error) {
	opts := pdfread.Options{Context: ctx, Skipped: func(page int, err error) {
		fmt.Fprintf(os.Stderr, "page %d: %v\n", page, err)
	}}
	if o.OCR != "off" {
		if ocr, done := pdfOCR(o.SceneIn); ocr != nil { //nolint:staticcheck // nil in the browser's build (ocr_js.go)
			defer done()
			opts.OCR, opts.OCRText = ocr, o.OCR == ocrRedo
		}
	}
	p, err := pdfread.ReadProseFile(o.Input, opts)
	if err != nil {
		return "", err
	}
	return p.Markdown(), nil
}

// proseSetup is the document's page setup and what it prints with: its
// pictures (beside it, or in its bundle) and its library.
func proseSetup(o Options, src *bundle.Bundle, text string) (mddoc.Setup, error) {
	s := mddoc.Setup{Paper: strings.ToLower(o.Page), TitlePage: o.DocTitlePage,
		NotesPerChapter: o.NotesPerChapter, AltCaptions: o.AltCaptions}
	if s.Paper != "" && !slices.Contains(mddoc.Papers, s.Paper) {
		return s, fmt.Errorf("-page %s: a document's paper is %s", o.Page, strings.Join(mddoc.Papers, ", "))
	}
	notes := strings.ToLower(o.Notes)
	switch notes {
	case "", "foot", "page":
		notes = ""
	case "chapters":
		notes = "chapter"
	}
	i := slices.Index(mddoc.NotesPlaces, notes)
	if i < 0 {
		return s, fmt.Errorf("-docnotes %s: foot, chapter or end", o.Notes)
	}
	s.NotesAt = mddoc.NotesPlaces[i]
	in, file := proseInputs(o, src, text)
	dir := images.Dir("")
	if file != "" {
		dir = images.Dir(filepath.Dir(file))
	}
	if src != nil {
		s.Pics = images.New(images.FilesFunc(func(rel string) ([]byte, error) {
			if data, err := src.ReadFile(rel); err == nil {
				return data, nil
			}
			return dir.ReadFile(rel)
		}))
	} else {
		s.Pics = images.New(dir)
	}
	s.Lib = in.Library(text)
	if s.Lib != nil && s.Lib.StyleNote != "" {
		fmt.Fprintln(os.Stderr, s.Lib.StyleNote)
	}
	if s.Lib == nil && strings.ContainsRune(text, '@') {
		if cited, _ := mddoc.CitedKeys(text); len(cited) > 0 {
			fmt.Fprintln(os.Stderr, "no library found to cite from (bibliography: in the front matter, "+
				"a .bib or .json beside the document or in its bundle, or -library): the citations stay as written")
		}
	}
	return s, nil
}

// proseInputs are where the document's library is looked for: beside
// it (file, its absolute path; "" for standard input), in its bundle.
func proseInputs(o Options, src *bundle.Bundle, text string) (mddoc.Inputs, string) {
	file := ""
	if o.Input != "-" && o.Input != "" {
		file = o.Input
		if abs, err := filepath.Abs(o.Input); err == nil {
			file = abs
		}
	}
	in := mddoc.InputsFor(text, file, o.Library)
	if src != nil {
		in.Bundle = src.ReadFile
		in.Entries = func() []string { return src.Files }
	}
	return in, file
}

// pandocProse writes the document as one of the formats only pandoc
// writes (Org, reStructuredText, AsciiDoc…; EPUB, RTF, FictionBook and
// LaTeX are InQuire's, in mddoc), citing as mddoc does with --citeproc.
func pandocProse(o Options, to, text, title string, src *bundle.Bundle) ([]byte, error) {
	f, ok := FormatFor(to)
	if !ok || f.Needs != needsPandoc {
		return nil, fmt.Errorf("a Markdown document is written as %s, or with pandoc as org, rst, asciidoc…; not as %s",
			strings.Join(mddoc.Formats, ", "), to)
	}
	if _, err := exec.LookPath(needsPandoc); err != nil {
		return nil, fmt.Errorf("%s needs pandoc, which is not installed (InQuire, Lexington's document engine, "+
			"writes %s without it)", f.Name, strings.Join(mddoc.Formats, ", "))
	}
	in, _ := proseInputs(o, src, text)
	c, err := in.CiteExport(text)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "lexington-pandoc-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	md := filepath.Join(dir, "document.md")
	if err := os.WriteFile(md, []byte(mddoc.BodyOf(text)), 0o644); err != nil {
		return nil, err
	}
	if err := mddoc.PandocFiles(dir, c); err != nil {
		return nil, err
	}
	out := filepath.Join(dir, "out."+f.Extension())
	if err := runProgram(exec.Command(needsPandoc, mddoc.PandocArgs(f.Key, title, md, out, dir, c)...)); err != nil {
		return nil, err
	}
	return os.ReadFile(out)
}

// writeProse writes a document's bytes to o's output.
func writeProse(o Options, data []byte) error {
	if o.Output == "" {
		return errors.New("give an output file: notes.md notes.pdf")
	}
	w, closeOut, err := openOutput(o)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return errors.Join(err, closeOut())
}

// addProseFlags adds a Markdown document's flags.
func addProseFlags(fs *flag.FlagSet, o *Options) {
	fs.BoolVar(&o.DocTitlePage, "doctitlepage", false,
		"A Markdown document's title page, from its front matter's title:, author: and date:, on a page of its own.")
	fs.StringVar(&o.Notes, "docnotes", "",
		"Where a Markdown document's notes go: foot (at the page's foot, the default), "+
			"chapter (at each chapter's end) or end.")
	fs.BoolVar(&o.NotesPerChapter, "notesperchapter", false, "A Markdown document's notes numbered again in each chapter.")
	fs.BoolVar(&o.AltCaptions, "altcaptions", false, "A Markdown document's pictures captioned by their alt text.")
	fs.StringVar(&o.Library, "library", "",
		"The library (.bib, .json, .yaml) a Markdown document's citations ([@key]) are taken from, where its front matter's "+
			"bibliography: names none and none is beside it (or in its bundle); "+
			"its csl: is the style, else Chicago author-date.")
}
