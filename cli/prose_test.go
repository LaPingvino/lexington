package cli

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/bundle"
)

const notesMD = `---
title: My Notes
author: Ann Writer
bibliography: refs.bib
---

# Chapter one

Some *text* with a note.[^1] And a citation [@doe2020, p. 3].

[^1]: The note.
`

const refsBib = "@book{doe2020, author = {Doe, Jane}, title = {A Book}, year = {2020}, publisher = {Pub}}\n"

// writeNotes writes notes.md and its library into a folder.
func writeNotes(t *testing.T) (dir, md string) {
	t.Helper()
	dir = t.TempDir()
	md = filepath.Join(dir, "notes.md")
	if err := os.WriteFile(md, []byte(notesMD), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "refs.bib"), []byte(refsBib), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, md
}

// mustRead is a file's text.
func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// docxText is a Word file's document.xml.
func docxText(t *testing.T, path string) string {
	t.Helper()
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, f := range z.File {
		if f.Name == "word/document.xml" {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			var b bytes.Buffer
			if _, err := b.ReadFrom(r); err != nil {
				t.Fatal(err)
			}
			return b.String()
		}
	}
	t.Fatal("no word/document.xml")
	return ""
}

// A Markdown document is written as each of mddoc's formats, its
// citations taken from the library its front matter names; EPUB, RTF,
// FictionBook and LaTeX by InQuire, without pandoc.
func TestMarkdownOut(t *testing.T) {
	dir, md := writeNotes(t)
	t.Setenv("PATH", t.TempDir()) // no pandoc
	for _, ext := range []string{"pdf", "docx", "odt", "html", "txt", "epub", "rtf", "fb2", "tex"} {
		out := filepath.Join(dir, "notes."+ext)
		run(t, Options{Input: md, Output: out})
		data, err := os.ReadFile(out)
		if err != nil || len(data) == 0 {
			t.Fatalf("%s: %v", ext, err)
		}
		switch ext {
		case "pdf":
			if !bytes.HasPrefix(data, []byte("%PDF")) {
				t.Errorf("pdf: %q", data[:8])
			}
		case "txt", "html":
			s := string(data)
			if !strings.Contains(s, "Chapter one") || !strings.Contains(s, "(Doe 2020, 3)") || !strings.Contains(s, "A Book") {
				t.Errorf("%s: no heading or citation:\n%s", ext, s)
			}
		case "docx":
			if x := docxText(t, out); !strings.Contains(x, "Doe 2020") {
				t.Errorf("docx: no citation")
			}
		case "epub":
			if !bytes.HasPrefix(data, []byte("PK")) || !bytes.Contains(data, []byte("application/epub+zip")) {
				t.Errorf("epub: %q", data[:min(60, len(data))])
			}
		case "rtf", "fb2", "tex":
			s := string(data)
			if !strings.Contains(s, "Chapter one") || !strings.Contains(s, "Doe") || !strings.Contains(s, "My Notes") {
				t.Errorf("%s: no heading, title or citation:\n%s", ext, s)
			}
		}
	}
}

// -doctitlepage and -docnotes are the page setup's; a wrong value is
// refused.
func TestMarkdownSetup(t *testing.T) {
	dir, md := writeNotes(t)
	out := filepath.Join(dir, "notes.html")
	run(t, Options{Input: md, Output: out, DocTitlePage: true, Notes: "end", Page: "a4"})
	html, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), "Ann Writer") {
		t.Errorf("no title page:\n%s", html)
	}
	for _, o := range []Options{{Notes: "nowhere"}, {Page: "legal"}} {
		o.Input, o.Output, o.ConfigFile = md, out, "none.toml"
		if err := Convert(context.Background(), o); err == nil {
			t.Errorf("%+v: no error", o)
		}
	}
}

// -library names the library for a document whose front matter names
// none, with none beside it.
func TestMarkdownLibrary(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "a.md")
	if err := os.WriteFile(md, []byte("See [@doe2020].\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(t.TempDir(), "lib.bib")
	if err := os.WriteFile(lib, []byte(refsBib), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "a.txt")
	run(t, Options{Input: md, Output: out, Library: lib})
	if txt := mustRead(t, out); !strings.Contains(txt, "(Doe 2020)") {
		t.Errorf("not cited: %s", txt)
	}
}

// Word, OpenDocument, HTML, RTF, EPUB and FictionBook are read back
// into Markdown, without pandoc.
func TestMarkdownIn(t *testing.T) {
	dir, md := writeNotes(t)
	t.Setenv("PATH", t.TempDir()) // no pandoc
	for _, ext := range []string{"docx", "odt", "html", "rtf", "epub", "fb2"} {
		doc := filepath.Join(dir, "notes."+ext)
		run(t, Options{Input: md, Output: doc})
		back := filepath.Join(dir, "back-"+ext+".md")
		run(t, Options{Input: doc, Output: back})
		got, err := os.ReadFile(back)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(got), "# Chapter one") || !strings.Contains(string(got), "*text*") {
			t.Errorf("%s back: %s", ext, got)
		}
	}
}

// A Markdown file into a new bundle is a Markdown bundle, which prints
// as a document and comes back out as it went in.
func TestMarkdownBundle(t *testing.T) {
	dir, md := writeNotes(t)
	acc := filepath.Join(dir, "notes.accolade")
	run(t, Options{Input: md, Output: acc})
	b, text := read(t, acc)
	if b.Kind() != bundle.Markdown || text != notesMD {
		t.Fatalf("bundle: %v %q", b.Kind(), text)
	}
	out := filepath.Join(dir, "out.txt")
	run(t, Options{Input: acc, Output: out})
	if txt := mustRead(t, out); !strings.Contains(txt, "(Doe 2020, 3)") {
		t.Errorf("printed: %s", txt)
	}
	back := filepath.Join(dir, "back.md")
	run(t, Options{Input: acc, Output: back})
	if got := mustRead(t, back); got != notesMD {
		t.Errorf("back: %q", got)
	}
}

// A PDF is read back as prose, into Markdown.
func TestMarkdownFromPDF(t *testing.T) {
	dir, md := writeNotes(t)
	pdf := filepath.Join(dir, "notes.pdf")
	run(t, Options{Input: md, Output: pdf})
	back := filepath.Join(dir, "back.md")
	run(t, Options{Input: pdf, Output: back, OCR: "off"})
	if got := mustRead(t, back); !strings.Contains(got, "Chapter one") || !strings.Contains(got, "Some text with a note") {
		t.Errorf("back: %s", got)
	}
}

// A document's pictures read into Markdown go beside the output itself,
// not beside the temporary file the output is written as first.
func TestMarkdownPicturesBeside(t *testing.T) {
	dir := t.TempDir()
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde" +
		"\x00\x00\x00\x0cIDATx\x9cc\xf8\xcf\xc0\x00\x00\x03\x01\x01\x00\xc9\xfe\x92\xef\x00\x00\x00\x00IEND\xaeB`\x82")
	if err := os.WriteFile(filepath.Join(dir, "dot.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	md := filepath.Join(dir, "p.md")
	if err := os.WriteFile(md, []byte("# Pic\n\n![a dot](dot.png)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	docx := filepath.Join(dir, "p.docx")
	run(t, Options{Input: md, Output: docx})
	out := filepath.Join(t.TempDir(), "back.md")
	o := Options{Input: docx, Output: out, ConfigFile: "none.toml"}
	if err := convertAtomic(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if got := mustRead(t, out); !strings.Contains(got, "back.assets/") {
		t.Errorf("back: %s", got)
	}
	if es, err := os.ReadDir(filepath.Join(filepath.Dir(out), "back.assets")); err != nil || len(es) != 1 {
		t.Errorf("pictures: %v %v", es, err)
	}
}
