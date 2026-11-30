package celtx

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
)

// sentScript is a script's HTML as Celtx sends it to be printed: its
// head's CX.* metas, its paragraphs.
const sentScript = `<!DOCTYPE HTML PUBLIC "-//W3C//DTD HTML 4.01//EN" "http://www.w3.org/TR/html4/strict.dtd">
<html>
<head>
  <title>THE TIN</title>
  <meta http-equiv="Content-Type" content="text/html; charset=UTF-8">
  <meta name="CX.script.format" content="radioplay">
  <meta name="CX.page.size" content="A4">
  <meta name="CX.byline" content="Written by">
  <meta name="Author" content="Anna Bakker">
</head>
<body>
<p id="s1" class="sceneheading">INT. KITCHEN - DAY</p>
<p class="sound">The kettle.</p>
<p class="character">ANNA</p>
<p class="dialog">Just one left.</p>
</body>
</html>
`

// A script's HTML alone is a project of that script, of the kind its
// head names, with its title page.
func TestReadScriptHTML(t *testing.T) {
	if !IsScriptHTML([]byte(sentScript)) {
		t.Fatal("the script's HTML is not taken for Celtx's")
	}
	p, err := Open([]byte(sentScript))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Scripts) != 1 || p.Scripts[0].Kind != KindRadio || p.Scripts[0].Format != "radio" || p.Title != "THE TIN" {
		t.Fatalf("read as %+v", p)
	}
	meta, err := p.Meta(p.Scripts[0])
	if err != nil || meta["CX.page.size"] != "A4" {
		t.Errorf("the metas: %v, %v", meta, err)
	}
	s, _, _, err := p.Read(p.Scripts[0])
	if err != nil {
		t.Fatal(err)
	}
	text := dump(s)
	for _, want := range []string{"Credit: Written by", "Author: Anna Bakker", "scene: INT. KITCHEN - DAY",
		"speaker: ANNA\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in:\n%s", want, text)
		}
	}
}

// XHTML as Mozilla serialises it (a BOM, xmlns, empty elements closed)
// is read too; other HTML is not Celtx's.
func TestScriptHTMLForms(t *testing.T) {
	xhtml := "\ufeff<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n" +
		`<html xmlns="http://www.w3.org/1999/xhtml"><head><title>X</title>` +
		`<meta name="CX.script.format" content="stageplay"/></head>` +
		`<body><p class="sceneheading">ACT ONE</p><p class="character">BOB</p>` +
		`<p class="dialog">Hi.<br/>There.</p></body></html>`
	p, err := Open([]byte(xhtml))
	if err != nil {
		t.Fatal(err)
	}
	if p.Scripts[0].Kind != KindTheatre {
		t.Errorf("kind %q", p.Scripts[0].Kind)
	}
	if s, _, _, err := p.Read(p.Scripts[0]); err != nil || !strings.Contains(dump(s), "BOB") {
		t.Errorf("read as %v, %v", s, err)
	}
	for _, other := range []string{
		`<html><body><p class="page">x</p></body></html>`,
		`<html><head><title>x</title></head><body><div class="action">Lexington's</div></body></html>`,
		"INT. HOUSE - DAY\n\nRain.",
	} {
		if IsScriptHTML([]byte(other)) {
			t.Errorf("taken for Celtx's: %s", other)
		}
	}
}

// A zip with a script and no project.rdf is a project of that script.
func TestZipWithoutCatalogue(t *testing.T) {
	buf := zipOf(t, "script-1.html", sentScript)
	if !IsProject(buf.Bytes()) {
		t.Fatal("not taken for a project")
	}
	p, err := Open(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Scripts) != 1 || p.Scripts[0].Kind != KindRadio || p.Scripts[0].Title != "THE TIN" {
		t.Errorf("read as %+v", p.Scripts)
	}
	empty := zipOf(t, "notes.txt", "x")
	if _, err := Open(empty.Bytes()); err == nil || !strings.Contains(err.Error(), "no project.rdf and no script") {
		t.Errorf("a zip of no script: %v", err)
	}
}

// The cursor is found where the script's <span id="cursor"> is: in a
// paragraph, at its end, in an empty one (the next one's start); its
// text is read as without it.
func TestReadCursor(t *testing.T) {
	body := func(s string) []byte {
		return []byte(`<html><head><title></title></head><body>` + s + `</body></html>`)
	}
	const head = `<p class="sceneheading">INT. HOUSE</p>`
	plain := body(head + `<p class="action">The tin is full.</p><p class="action"></p><p class="action">Rain.</p>`)
	read := func(data []byte) (lex.Screenplay, Cursor) {
		t.Helper()
		p, err := Open(data)
		if err != nil {
			t.Fatal(err)
		}
		s, c, err := p.ReadCursor(p.Scripts[0])
		if err != nil {
			t.Fatal(err)
		}
		return s, c
	}
	want, none := read(plain)
	if none.Row != -1 {
		t.Errorf("a script with no cursor has one: %+v", none)
	}
	for _, c := range []struct {
		html    string
		row     string // the row's text
		letters int
	}{
		{head + `<p class="action">The tin <span id="cursor"></span>is full.</p>` +
			`<p class="action"></p><p class="action">Rain.</p>`,
			"The tin is full.", 6},
		{head + `<p class="action">The tin is full.<span id="cursor"/></p>` +
			`<p class="action"></p><p class="action">Rain.</p>`,
			"The tin is full.", 13},
		{head + `<p class="action">The tin is full.</p>` +
			`<p class="action"><span id="cursor"></span></p><p class="action">Rain.</p>`,
			"Rain.", 0},
	} {
		s, cur := read(body(c.html))
		if dump(s) != dump(want) {
			t.Errorf("with the cursor read otherwise:\n%s", dump(s))
		}
		if cur.Row < 0 || cur.Row >= len(s) || s[cur.Row].Contents != c.row || cur.Letters != c.letters {
			t.Errorf("%s: the cursor at %+v", c.html, cur)
		}
	}
}

// dump is a screenplay as lex writes it.
func dump(s lex.Screenplay) string {
	var b strings.Builder
	if err := (&lex.LexWriter{}).Write(&b, s); err != nil {
		return err.Error()
	}
	return b.String()
}

// zipOf is a zip of one file.
func zipOf(t *testing.T, name, data string) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, err := z.Create(name)
	if err == nil {
		_, err = w.Write([]byte(data))
	}
	if err = errors.Join(err, z.Close()); err != nil {
		t.Fatal(err)
	}
	return &buf
}
