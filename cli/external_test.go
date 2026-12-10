package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/formats"
)

// fakePrograms puts stand-ins for wkhtmltopdf, pdflatex and ebook-convert
// first on the PATH: each copies the HTML or LaTeX it is given to its
// output, so a test reads what Lexington handed it.
func fakePrograms(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-ins are shell scripts")
	}
	bin := t.TempDir()
	scripts := map[string]string{
		// wkhtmltopdf [options] in.html out.pdf
		"wkhtmltopdf": `for a; do in=$out; out=$a; done; cp "$in" "$out"`,
		// pdflatex -interaction=nonstopmode -output-directory dir file.tex
		"pdflatex": `cp "$4" "$3/script.pdf"`,
		// ebook-convert in.html out.ext [options]
		"ebook-convert": `cp "$1" "$2"`,
	}
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// The formats made with other programs print the title page with the
// chosen template, as Lexington's own writers do: the HTML and LaTeX
// handed to wkhtmltopdf, LaTeX and Calibre have it.
func TestExternalFormatsTitlePage(t *testing.T) {
	fakePrograms(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "barn.fountain")
	const titled = "Title: The Barn\nAuthor: Joop\nLogline: A storm comes.\n\nINT. BARN - DAY\n\nRain.\n"
	writeFile(t, in, []byte(titled))
	conf := filepath.Join(dir, "lexington.toml")
	writeFile(t, conf, []byte("[TitlePages.loud]\n[[TitlePages.loud.Keys]]\nKey = \"Logline\"\nPlace = \"top\"\n"+
		"[[TitlePages.loud.Keys]]\nKey = \"Title\"\nPlace = \"centre\"\n"))
	for _, to := range []string{"htmlpdf", "latexpdf", "azw3"} {
		f, ok := FormatFor(to)
		if !ok || f.Needs == "pandoc" {
			continue
		}
		out := func(tpl string) string {
			p := filepath.Join(dir, to+"-"+tpl+"."+f.Extension())
			o := Options{Input: in, Output: p, To: to, ConfigFile: conf, TitlePage: tpl}
			if err := Convert(t.Context(), o); err != nil {
				t.Fatalf("%s: %v", to, err)
			}
			return readFile(t, p)
		}
		loud, plain := out("loud"), out("standard")
		if loud == plain {
			t.Errorf("%s: the template made no difference", to)
		}
		if i, j := strings.Index(loud, "A storm comes."), strings.LastIndex(loud, "The Barn"); i < 0 || j < 0 || i > j {
			t.Errorf("%s: the Logline is not above the title:\n%s", to, loud)
		}
	}
}

// EPUB, RTF, FictionBook, Word 97–2003 and Markdown are InQuire's, without pandoc or
// Calibre: titled and authored as the title page is, the script's text
// in them, and read back by InQuire.
func TestInQuireFormats(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // no pandoc, no ebook-convert
	dir := t.TempDir()
	in := filepath.Join(dir, "barn.fountain")
	writeFile(t, in, []byte("Title: The Barn\nAuthor: Joop\n\nINT. BARN - DAY\n\nRain on the *roof*.\n\nANNA\nWe stay.\n"))
	for _, to := range []string{"epub", "rtf", "fb2", "doc", "markdown"} {
		f, ok := FormatFor(to)
		if !ok || f.Needs != "" || !f.Available() {
			t.Fatalf("%s: needs %q", to, f.Needs)
		}
		out := filepath.Join(dir, "barn."+f.Extension())
		if err := Convert(t.Context(), Options{Input: in, Output: out, To: to}); err != nil {
			t.Fatalf("%s: %v", to, err)
		}
		b, err := formats.ReadFile(out, formats.Options{})
		if err != nil {
			t.Fatalf("%s: read back: %v", to, err)
		}
		text := b.Content
		if b.Meta.Title != "The Barn" || b.Meta.Author != "Joop" {
			t.Errorf("%s: title %q, author %q", to, b.Meta.Title, b.Meta.Author)
		}
		for _, want := range []string{"INT. BARN - DAY", "roof", "ANNA", "We stay."} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: no %q in\n%s", to, want, text)
			}
		}
		if strings.Contains(text, "newpage") {
			t.Errorf("%s: LaTeX's \\newpage as text", to)
		}
	}
	// what InQuire does not write still needs pandoc, and says so
	err := Convert(t.Context(), Options{Input: in, Output: filepath.Join(dir, "barn.rst"), To: "rst"})
	if err == nil || !strings.Contains(err.Error(), "pandoc") {
		t.Errorf("rst without pandoc: %v", err)
	}
}

// An old Final Draft script as a .doc: its title page and elements in
// their styles, on Letter.
func TestFDRToDOC(t *testing.T) {
	out := filepath.Join(t.TempDir(), "lamp.doc")
	in := "../fdr/testdata/lighthouse.fdr"
	if err := Convert(t.Context(), Options{Input: in, Output: out, To: formatDOC}); err != nil {
		t.Fatal(err)
	}
	b, err := formats.ReadFile(out, formats.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"THE LAMP", "{.SceneHeading}\nINT. LIGHTHOUSE - NIGHT", "{.Character}\nKEEPER",
		"{.Dialogue}\nNot tonight", "{.Transition}\nCUT TO:"} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("no %q in\n%s", want, b.Content)
		}
	}
	if b.Styles.Page["paper"] != "letter" {
		t.Errorf("page %v", b.Styles.Page)
	}
}
