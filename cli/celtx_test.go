package cli

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
)

const flagFrom = "-from"

// celtxSent is a script's HTML as Celtx 2.9 sends it to be printed.
const celtxSent = `<!DOCTYPE HTML PUBLIC "-//W3C//DTD HTML 4.01//EN" "http://www.w3.org/TR/html4/strict.dtd">
<html>
<head>
  <title>THE TIN</title>
  <meta http-equiv="Content-Type" content="text/html; charset=UTF-8">
  <meta name="CX.script.format" content="screenplay">
  <meta name="CX.page.size" content="A4">
  <meta name="CX.sceneNumbering" content="left">
  <meta name="CX.dialog.breaks.enabled" content="true">
  <meta name="CX.dialog.breakbottom.text" content="(MEER)">
  <meta name="CX.dialog.breaktop.text" content="(VERVOLG)">
  <meta name="CX.byline" content="Written by">
  <meta name="Author" content="Anna Bakker">
</head>
<body>
<p id="s1" class="sceneheading">INT. KITCHEN - DAY</p>
<p class="action">A biscuit tin on the <span id="cursor"></span>counter.</p>
<p class="character">ANNA</p>
<p class="dialog">Just one left.</p>
<p id="s2" class="sceneheading">INT. OFFICE - LATER</p>
<p class="action">The tin is full again.</p>
</body>
</html>
`

// A Celtx script's HTML is read alone: by its content, with -from celtx,
// on standard input; a zip of it with no project.rdf too.
func TestCeltxScriptInput(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "export.html")
	if err := os.WriteFile(in, []byte(celtxSent), 0o644); err != nil {
		t.Fatal(err)
	}
	var zbuf bytes.Buffer
	z := zip.NewWriter(&zbuf)
	w, zerr := z.Create("script-1.html")
	if zerr == nil {
		_, zerr = w.Write([]byte(celtxSent))
	}
	if zerr = errors.Join(zerr, z.Close()); zerr != nil {
		t.Fatal(zerr)
	}
	zipped := filepath.Join(dir, "alone.celtx")
	if err := os.WriteFile(zipped, zbuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	check := func(name, out string) {
		t.Helper()
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, want := range []string{"Author: Anna Bakker", "INT. KITCHEN - DAY", "ANNA\nJust one left."} {
			if !strings.Contains(string(data), want) {
				t.Errorf("%s: no %q in\n%s", name, want, data)
			}
		}
	}
	for name, args := range map[string][]string{
		"by content": {in, filepath.Join(dir, "a.fountain")},
		flagFrom:     {flagFrom, formatCeltx, in, filepath.Join(dir, "b.fountain")},
		"a zip":      {zipped, filepath.Join(dir, "c.fountain")},
	} {
		if code := Main(context.Background(), args); code != 0 {
			t.Fatalf("%s: exit %d", name, code)
		}
		check(name, args[len(args)-1])
	}
	f, err := os.Open(in)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	stdin := os.Stdin
	os.Stdin = f
	defer func() { os.Stdin = stdin }()
	out := filepath.Join(dir, "d.fountain")
	if code := Main(context.Background(), []string{flagFrom, formatCeltx, flagIn, "-", flagOut, out}); code != 0 {
		t.Fatalf("stdin: exit %d", code)
	}
	check("stdin", out)
}

// The head's CX.* metas are the defaults of the options they stand for;
// the options given win.
func TestCeltxMetas(t *testing.T) {
	meta := map[string]string{
		"CX.page.size": "A4", "CX.sceneNumbering": "right", "CX.dialog.breaks.enabled": "false",
		"CX.dialog.breakbottom.text": "(MEER)", "CX.dialog.breaktop.text": "(VERVOLG)",
		"CX.scene.breaks.enabled": "true", "CX.omitTitlePage": "true",
	}
	var o Options
	celtxMeta(&o, meta)
	if o.Page != paperA4 || o.SceneNumbers != "right" || o.Pagination != "keep+widows" || o.More != "(MEER)" ||
		o.Contd != "(VERVOLG)" || !o.Continueds || !o.NoTitlePage {
		t.Errorf("the metas set %+v", o)
	}
	given := Options{Page: "a5", SceneNumbers: "both", Pagination: "keep", More: "(M)", Contd: "(C)"}
	o = given
	if celtxMeta(&o, meta); o.Page != given.Page || o.SceneNumbers != given.SceneNumbers ||
		o.Pagination != given.Pagination || o.More != given.More || o.Contd != given.Contd {
		t.Errorf("the options given were changed: %+v", o)
	}
	o = Options{}
	celtxMeta(&o, map[string]string{"CX.page.size": "USLetter", "CX.sceneNumbering": "none"})
	if o.Page != "letter" || o.SceneNumbers != "" {
		t.Errorf("USLetter, none: %+v", o)
	}
}

// A PDF of a script Celtx sent is printed as its head says: on A4, its
// scenes numbered in the left margin; -page wins.
func TestCeltxMetasPrinted(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "export.html")
	if err := os.WriteFile(in, []byte(celtxSent), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		page  string
		width float64
	}{{"", 595.28}, {"letter", 612}} {
		var d canvas.Drawing
		o := Options{Input: in, Output: filepath.Join(dir, "x.pdf"), Page: c.page, Record: &d}
		if err := Convert(context.Background(), o); err != nil {
			t.Fatal(err)
		}
		if len(d.Pages) != 2 || d.Pages[1].Width < c.width-1 || d.Pages[1].Width > c.width+1 {
			t.Fatalf("-page %q: %d pages, %v wide", c.page, len(d.Pages), d.Pages[len(d.Pages)-1].Width)
		}
		left, right := 0, 0
		for _, m := range d.Pages[1].Marks {
			if tx, ok := m.(canvas.Text); ok && (strings.TrimSpace(tx.Text) == "1" || strings.TrimSpace(tx.Text) == "2") {
				if tx.X < 100 {
					left++
				} else {
					right++
				}
			}
		}
		if left != 2 || right != 0 {
			t.Errorf("-page %q: scene numbers %d left, %d right", c.page, left, right)
		}
	}
}

// Told it is Celtx's, any HTML of paragraphs is read so, actions alone too.
func TestCeltxActionsOnly(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "x.html")
	if err := os.WriteFile(in, []byte(`<html><body><p class="action">Rain.</p></body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "x.fountain")
	if code := Main(context.Background(), []string{flagFrom, formatCeltx, in, out}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if got := fileText(out); !strings.Contains(got, "Rain.") {
		t.Errorf("read as %q", got)
	}
	if rec := post(t, "/as/pdf", `<html><body><p class="action">Rain.</p></body></html>`); rec.Code != 200 {
		t.Errorf("the server: %d %s", rec.Code, rec.Body.String())
	}
}

// CX.omitTitlePage and -notitlepage leave the title page out; the
// format's meta picks the preset.
func TestCeltxTitlePageAndFormat(t *testing.T) {
	dir := t.TempDir()
	pages := func(args ...string) int {
		t.Helper()
		var d canvas.Drawing
		o, ok, err := parseFlags(args)
		if err != nil || !ok {
			t.Fatal(err)
		}
		o.Record = &d
		if err := Convert(context.Background(), o); err != nil {
			t.Fatal(err)
		}
		return len(d.Pages)
	}
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	with := write("with.html", celtxSent)
	without := write("without.html", strings.Replace(celtxSent, "<head>",
		`<head><meta name="CX.omitTitlePage" content="true">`, 1))
	if a, b := pages(with, filepath.Join(dir, "a.pdf")), pages(without, filepath.Join(dir, "b.pdf")); b != a-1 {
		t.Errorf("CX.omitTitlePage: %d pages, with the title page %d", b, a)
	}
	barn := write("barn.fountain", script)
	if a, b := pages(barn, filepath.Join(dir, "c.pdf")),
		pages("-notitlepage", barn, filepath.Join(dir, "d.pdf")); b != a-1 {
		t.Errorf("-notitlepage: %d pages, with the title page %d", b, a)
	}
	const stage = "stageplay" // Celtx's name, and the preset's
	for format, want := range map[string]string{"columns": "av", "comic": "comic", stage: stage,
		"radioplay": "radio", "screenplay": ""} {
		html := strings.Replace(celtxSent, `content="screenplay"`, `content="`+format+`"`, 1)
		o := Options{From: formatCeltx, in: []byte(html)}
		if err := celtxDefaults(&o); err != nil || o.Elements != want {
			t.Errorf("%s: -e %q, %v", format, o.Elements, err)
		}
	}
}
