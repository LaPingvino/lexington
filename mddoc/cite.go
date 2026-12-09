// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package mddoc

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/LaPingvino/lexington/cite"
	"github.com/LaPingvino/lexington/msgs"
	"github.com/LaPingvino/lexington/syntax"
)

// T is a message, through msgs.Translate (Accolade's translates it).
func T(format string, args ...any) string { return msgs.Translate(format, args...) }

// Inputs is what finding a document's library needs: where it is (its
// folder, its bundle), its front matter's bibliography and csl:.
type Inputs struct {
	Place cite.Place
	CSL   string // the front matter's csl:
	// Bundle reads the document's bundle's entries (nil: no bundle);
	// Entries lists them
	Bundle  func(name string) ([]byte, error)
	Entries func() []string
	// NoFiles: no file on disk is read (the browser)
	NoFiles bool
}

// InputsFor is the inputs of text, the document at file ("" not saved;
// a bundle's: the bundle's path), main the main library ("" none).
func InputsFor(text, file, main string) Inputs {
	front := cite.FrontOf(text)
	in := Inputs{Place: cite.Place{Front: front.Bibliography, Main: strings.TrimSpace(main)}, CSL: front.CSL}
	if home, err := os.UserHomeDir(); err == nil {
		in.Place.Home = home
	}
	if file != "" {
		in.Place.Dir = filepath.Dir(file)
		in.Place.Stem = strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	}
	return in
}

// Read gives a source's bytes: the bundle's entry, or the file.
func (in Inputs) Read(s cite.Source) ([]byte, error) {
	if s.Bundle {
		if in.Bundle == nil {
			return nil, os.ErrNotExist
		}
		return in.Bundle(s.Name)
	}
	if in.NoFiles || !filepath.IsAbs(s.Name) {
		return nil, errors.New(T("%s: not found (the document is not saved yet)", s.Name))
	}
	return os.ReadFile(s.Name)
}

// Listed fills the place's files: the folder's, the bundle's entries.
func (in *Inputs) Listed() {
	if d := in.Place.Dir; d != "" {
		if es, err := os.ReadDir(d); err == nil {
			for _, e := range es {
				if !e.IsDir() {
					in.Place.DirFiles = append(in.Place.DirFiles, e.Name())
				}
			}
		}
	}
	if in.Entries != nil {
		in.Place.Bundle = append([]string{}, in.Entries()...)
	}
}

// CSLSources are where the front matter's csl: file may be: the
// bundle's, beside the document, under the home folder, as written.
func (in Inputs) CSLSources(name string) []cite.Source {
	var tries []cite.Source
	if in.Bundle != nil {
		tries = append(tries, cite.Source{Bundle: true, Name: name}, cite.Source{Bundle: true, Name: "assets/" + name})
	}
	if in.Place.Dir != "" && !filepath.IsAbs(name) {
		tries = append(tries, cite.Source{Name: filepath.Join(in.Place.Dir, filepath.FromSlash(name))})
	}
	if strings.HasPrefix(name, "~/") && in.Place.Home != "" {
		tries = append(tries, cite.Source{Name: filepath.Join(in.Place.Home, name[2:])})
	}
	if filepath.IsAbs(name) {
		tries = append(tries, cite.Source{Name: name})
	}
	return tries
}

// CSLFile is the csl: file's bytes, nil when there is none.
func (in Inputs) CSLFile(name string) []byte {
	for _, s := range in.CSLSources(name) {
		if d, err := in.Read(s); err == nil {
			return d
		}
	}
	return nil
}

// ReadStyle reads the document's csl: file into lib (the built-in styles
// by name need none; one that cannot be read is left out: the own style
// cites, cite.StyleOf).
func (in Inputs) ReadStyle(lib *cite.Library) {
	if lib == nil || in.CSL == "" {
		return
	}
	data := in.CSLFile(in.CSL)
	switch {
	case data != nil:
		st, err := cite.ParseStyle(data)
		if err != nil {
			lib.StyleNote = T("The style %s cannot be used (%v): cited in Accolade's own.", in.CSL, err)
			return
		}
		lib.Style, lib.StyleFor = st, in.CSL
	case cite.BuiltinCSL(in.CSL) == nil:
		lib.StyleNote = T("No style %s here: cited in Accolade's own (Pandoc's export looks for it itself).", in.CSL)
	}
}

// Library is the document's library, found and read at once (nil: it
// cites nothing, or there is none).
func (in Inputs) Library(text string) *cite.Library {
	if !strings.ContainsRune(text, '@') {
		return nil
	}
	in.Listed()
	_, lib, _ := cite.Resolve(in.Place, in.Read) //nolint:errcheck // a library that cannot be read is nil: none
	in.ReadStyle(lib)
	return lib
}

// CitedKeys are the keys a Markdown text cites, in order, each once;
// with the front matter's nocite after them.
func CitedKeys(text string) (cited, nocite []string) {
	seen := map[string]bool{}
	cite.EachCitation(text, func(_ int, c syntax.Citation) {
		for _, k := range c.Keys {
			if !seen[k.Key] {
				seen[k.Key] = true
				cited = append(cited, k.Key)
			}
		}
	})
	for _, k := range cite.FrontOf(text).Nocite {
		if !seen[k] {
			seen[k] = true
			nocite = append(nocite, k)
		}
	}
	return cited, nocite
}

// CiteExport is what pandoc's export needs to cite: the library's file
// (its bytes, written beside the Markdown it reads), the style's, the
// keys listed without being cited. Empty: the document is exported as
// before.
type CiteExport struct {
	BibName string
	Bib     []byte
	CSLName string // the front matter's csl:, as written when it is no file here (pandoc's data folder has it)
	CSL     []byte
	Nocite  []string
}

// On: the export cites.
func (c CiteExport) On() bool { return len(c.Bib) > 0 }

// CiteExport finds the library and style text's export cites with.
func (in Inputs) CiteExport(text string) (CiteExport, error) {
	var c CiteExport
	cited, nocite := CitedKeys(text)
	if len(cited) == 0 && len(nocite) == 0 {
		return c, nil
	}
	in.Listed()
	src, lib, err := cite.Resolve(in.Place, in.Read)
	if err != nil {
		return c, err
	}
	if lib == nil {
		return c, nil // nothing to cite from: the citations stay as written
	}
	data, err := in.Read(src)
	if err != nil {
		return c, err
	}
	c.BibName, c.Bib, c.Nocite = "library"+filepath.Ext(src.Base()), data, nocite
	if name := cite.FrontOf(text).CSL; name != "" {
		c.CSLName = name
		if d := in.CSLFile(name); d != nil {
			c.CSLName, c.CSL = "style.csl", d
		} else if d := cite.BuiltinCSL(name); d != nil { // a built-in one: pandoc cites with the same file
			c.CSLName, c.CSL = "style.csl", d
		}
	}
	return c, nil
}

// citeReader is the Markdown pandoc reads a citing document as: its own
// Markdown (GitHub's has no citations), made like GitHub's where they
// differ (compared on headings, lists and quotes under a line of text, a
// rule before text, backslashes, dollars, [Heading] references): bare
// addresses are links, lists need no blank line before them nor headings,
// no curly quotes of its own, no figures, ~ ^ \word and $ as written,
// [Heading] no link, no YAML block in the text (its front matter is not
// sent; the nocite list goes in a file). Left: a quote right under a
// list item joins the item.
const citeReader = "markdown+autolink_bare_uris+gfm_auto_identifiers+lists_without_preceding_blankline" +
	"-blank_before_header-smart-implicit_figures-subscript-superscript-implicit_header_references" +
	"-raw_tex-tex_math_dollars-yaml_metadata_block"

// PandocArgs are the arguments of pandoc's export of the Markdown at src
// to format into tmp, dir holding the library and style c names (written
// there by PandocFiles).
func PandocArgs(format, title, src, tmp, dir string, c CiteExport) []string {
	if !c.On() {
		return []string{"-f", "gfm", "-t", format, "--standalone", "--metadata", "title=" + title, "-o", tmp, src}
	}
	args := []string{"-f", citeReader, "-t", format, "--standalone", "--metadata", "title=" + title,
		"--citeproc", "--bibliography", filepath.Join(dir, c.BibName)}
	switch {
	case len(c.CSL) > 0:
		args = append(args, "--csl", filepath.Join(dir, c.CSLName))
	case c.CSLName != "":
		args = append(args, "--csl", c.CSLName)
	}
	if len(c.Nocite) > 0 {
		args = append(args, "--metadata-file", filepath.Join(dir, "nocite.yaml"))
	}
	return append(args, "-o", tmp, src)
}

// PandocFiles writes the library, the style and the nocite list into dir.
func PandocFiles(dir string, c CiteExport) error {
	if !c.On() {
		return nil
	}
	if err := os.WriteFile(filepath.Join(dir, c.BibName), c.Bib, 0o644); err != nil {
		return err
	}
	if len(c.CSL) > 0 {
		if err := os.WriteFile(filepath.Join(dir, c.CSLName), c.CSL, 0o644); err != nil {
			return err
		}
	}
	if len(c.Nocite) > 0 {
		var ks []string
		for _, k := range c.Nocite {
			ks = append(ks, "@"+k)
		}
		meta := "nocite: |\n  " + strings.Join(ks, ", ") + "\n"
		if err := os.WriteFile(filepath.Join(dir, "nocite.yaml"), []byte(meta), 0o644); err != nil {
			return err
		}
	}
	return nil
}
