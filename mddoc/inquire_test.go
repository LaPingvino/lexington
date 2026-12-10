// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package mddoc

import (
	"archive/zip"
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/formats"
	"github.com/LaPingvino/inquire/images"
	"github.com/LaPingvino/inquire/typeset"
)

// story is a story draft of our own (testdata/story.doc is it, as Word
// 97–2003, saved by LibreOffice from its DOCX).
const story = "# The Lighthouse Keeper\n\n## One\n\n" +
	"The wind came in from the *west*, and the rain followed it **hard and grey**.[^1]\n\n" +
	"- a brass compass\n- a letter\n\n> The sea gives back what it takes.\n\n[^1]: Not even the fishermen went out.\n"

// noPrograms leaves pandoc and Calibre off the PATH: what InQuire does
// needs neither.
func noPrograms(t *testing.T) {
	t.Helper()
	t.Setenv("PATH", t.TempDir())
}

// Every document InQuire reads comes in as plain Markdown, without
// pandoc: a Word 97–2003 file, RTF, and Markdown's own written out as
// DOCX, ODT, EPUB, FictionBook and RTF and read back.
func TestReadFileFormats(t *testing.T) {
	noPrograms(t)
	md, dropped, err := ReadFile(filepath.Join("testdata", "story.doc"), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# The Lighthouse Keeper", "## One", "*west*", "**hard and grey**", "- a brass compass",
		"The sea gives back", "Not even the fishermen"} {
		if !strings.Contains(md, want) {
			t.Errorf("story.doc: no %q in\n%s", want, md)
		}
	}
	if dropped != 0 || strings.HasPrefix(md, "---") {
		t.Errorf("story.doc: %d dropped, front matter:\n%s", dropped, md)
	}
	if LeftOut("a.doc") == "" || LeftOut("a.docx") != "" {
		t.Error("a .doc's losses not said, or a .docx's said")
	}

	dir := t.TempDir()
	rtf := filepath.Join(dir, "story.rtf")
	write(t, rtf, []byte(`{\rtf1\ansi{\fonttbl{\f0 Times;}}{\pard\b Chapter\b0\par}{\pard It \i rained\i0 .\par}}`))
	md, _, err = ReadFile(rtf, nil)
	if err != nil || !strings.Contains(md, "**Chapter**") || !strings.Contains(md, "It *rained*") {
		t.Errorf("story.rtf: %q, %v", md, err)
	}

	for _, f := range []string{"docx", "odt", "epub", "fb2", "rtf"} {
		data, err := Setup{}.Write(f, story, "The Lighthouse Keeper", nil, typeset.PDFFonts{})
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		p := filepath.Join(dir, "out."+f)
		write(t, p, data)
		md, dropped, err := ReadFile(p, nil)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, want := range []string{"The Lighthouse Keeper", "## One", "*west*", "**hard and grey**", "a brass compass",
			"The sea gives back", "Not even the fishermen"} {
			if !strings.Contains(md, want) {
				t.Errorf("%s: no %q in\n%s", f, want, md)
			}
		}
		if dropped != 0 || strings.HasPrefix(md, "---") || strings.Contains(md, "{.") {
			t.Errorf("%s: %d dropped, front matter or styles:\n%s", f, dropped, md)
		}
	}
}

// A picture without data is marked left out and counted; one that is
// there is saved where save says, and one save refuses is left out too.
func TestReadFilePictures(t *testing.T) {
	dir := t.TempDir()
	png := mustPNG(t)
	write(t, filepath.Join(dir, "dot.png"), png)
	page := filepath.Join(dir, "page.html")
	write(t, page, []byte(`<html><body><h2>Two</h2><p>A <b>bold</b> <img alt="x"> move.</p>`+
		`<p><img src="dot.png" alt="dot"> <img src="https://example.org/a.png" alt="web"></p></body></html>`))
	md, dropped, err := ReadFile(page, nil)
	if err != nil || dropped != 1 || !strings.Contains(md, "A **bold** <!-- image left out: x --> move.") ||
		!strings.Contains(md, "https://example.org/a.png") {
		t.Errorf("%q, %d, %v", md, dropped, err)
	}
	var saved []string
	md, dropped, err = ReadFile(page, func(name string, data []byte) (string, error) {
		saved = append(saved, name)
		return "page.assets/" + name, nil
	})
	if err != nil || dropped != 1 || len(saved) != 1 || !strings.Contains(md, "![dot](page.assets/dot.png)") {
		t.Errorf("saved %v: %q, %d, %v", saved, md, dropped, err)
	}
	md, dropped, err = ReadFile(page, func(string, []byte) (string, error) { return "", os.ErrPermission })
	if err != nil || dropped != 2 || !strings.Contains(md, "<!-- image left out: dot -->") {
		t.Errorf("refused: %q, %d", md, dropped)
	}
}

// A Markdown document goes out as EPUB, RTF, FictionBook and LaTeX by
// InQuire, without pandoc: titled, its pictures in it, its notes block
// left out.
func TestWriteInQuire(t *testing.T) {
	noPrograms(t)
	dir := t.TempDir()
	write(t, filepath.Join(dir, "dot.png"), mustPNG(t))
	text := "---\nauthor: Joop\n---\n" + story + "\n![a dot](dot.png)\n\n<!-- Notes\nthe writer's own\n-->\n"
	p := Setup{Pics: images.New(images.Dir(dir))}
	for _, f := range Exports {
		data, err := p.Write(f, text, "The Lighthouse Keeper", nil, typeset.PDFFonts{})
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		all := string(data)
		if f == "epub" {
			all = unzipped(t, data)
		}
		for _, want := range []string{"Lighthouse Keeper", "Joop", "brass compass"} {
			if !strings.Contains(all, want) {
				t.Errorf("%s: no %q", f, want)
			}
		}
		if strings.Contains(all, "writer's own") {
			t.Errorf("%s: the notes block written", f)
		}
		if fm, _ := formats.Lookup(f); f != "latex" && fm.CanRead() {
			b, err := fm.Read(bytes.NewReader(data), int64(len(data)), formats.Options{})
			if err != nil {
				t.Fatalf("%s read back: %v", f, err)
			}
			pics := 0
			for name := range b.Files {
				if strings.HasPrefix(name, "assets/") {
					pics++
				}
			}
			if pics != 1 {
				t.Errorf("%s: %d pictures", f, pics)
			}
		}
	}
}

func unzipped(t *testing.T, data []byte) string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		_, err = b.ReadFrom(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		all.Write(b.Bytes())
	}
	return all.String()
}

// write writes a file of the test's.
func write(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(name, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// mustPNG is a one-pixel PNG.
func mustPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// A picture linked to a file that isn't there (Word's r:link, a web
// page's img beside it) stays the link it was, not "left out".
func TestReadFileLinkedPictureKept(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "page.html")
	write(t, page, []byte(`<html><body><p>A <img src="lost.png" alt="Lost"> one.</p></body></html>`))
	md, dropped, err := ReadFile(page, nil)
	if err != nil || dropped != 0 || !strings.Contains(md, "![Lost](lost.png)") {
		t.Errorf("%q, %d, %v", md, dropped, err)
	}
}
