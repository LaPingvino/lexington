package celtx

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/internal/formattest"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/writer"
)

// The kinds' test project is hand-made after what Celtx's projects of
// each kind show: an audio play, an AV script, a comic and a novel's
// text document (with its chapters' index cards), in a tree whose text
// document comes first.
const kindsRDF = `<?xml version="1.0"?>
<RDF:RDF xmlns:dc="http://purl.org/dc/elements/1.1/"
         xmlns:cx="http://celtx.com/NS/v1/"
         xmlns:RDF="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
  <cx:Project RDF:about="http://celtx.com/project/k" cx:fileVersion="1.4" dc:title="Kinds">
    <cx:components RDF:resource="http://celtx.com/res/comp"/>
  </cx:Project>
  <RDF:Seq RDF:about="http://celtx.com/res/comp">
    <RDF:li RDF:resource="http://celtx.com/res/root"/>
  </RDF:Seq>
  <RDF:Seq RDF:about="http://celtx.com/res/root">
    <RDF:li RDF:resource="http://celtx.com/res/novel"/>
    <RDF:li RDF:resource="http://celtx.com/res/radio"/>
    <RDF:li RDF:resource="http://celtx.com/res/av"/>
    <RDF:li RDF:resource="http://celtx.com/res/comic"/>
    <RDF:li RDF:resource="http://celtx.com/res/sketch"/>
  </RDF:Seq>
  <cx:Document RDF:about="http://celtx.com/res/novel" dc:title="The Tin" cx:localFile="outline-n.html">
    <cx:doctype RDF:resource="http://celtx.com/NS/v1/TextDocument"/>
    <cx:chapters RDF:resource="rdf:#$ch"/>
  </cx:Document>
  <RDF:Seq RDF:about="rdf:#$ch">
    <RDF:li RDF:resource="http://celtx.com/res/novel/c1"/>
    <RDF:li RDF:resource="http://celtx.com/res/novel/c2"/>
  </RDF:Seq>
  <RDF:Description RDF:about="http://celtx.com/res/novel/c1" dc:title="The Kitchen"
                   dc:description="Anna finds the tin." cx:ordinal="1"/>
  <RDF:Description RDF:about="http://celtx.com/res/novel/c2" dc:title="The Garden" cx:ordinal="2"/>
  <cx:Document RDF:about="http://celtx.com/res/radio" dc:title="Audio Play" cx:localFile="script-r.html">
    <cx:doctype RDF:resource="http://celtx.com/NS/v1/RadioDocument"/>
  </cx:Document>
  <cx:Document RDF:about="http://celtx.com/res/av" dc:title="AV" cx:localFile="script-v.html">
    <cx:doctype RDF:resource="http://celtx.com/NS/v1/AVDocument"/>
  </cx:Document>
  <cx:Document RDF:about="http://celtx.com/res/comic" dc:title="Comic Book" cx:localFile="script-c.html">
    <cx:doctype RDF:resource="http://celtx.com/NS/v1/ComicDocument"/>
  </cx:Document>
  <cx:Document RDF:about="http://celtx.com/res/sketch" dc:title="Sketch">
    <cx:doctype RDF:resource="http://celtx.com/NS/v1/SingleShotDocument"/>
  </cx:Document>
  <cx:Cast RDF:about="http://celtx.com/res/anna" dc:title="Anna"/>
</RDF:RDF>
`

func kindHead(title string) string {
	return `<!DOCTYPE HTML PUBLIC "-//W3C//DTD HTML 4.01//EN" "http://www.w3.org/TR/html4/strict.dtd">
<html>
<head>
  <title>` + title + `</title>
  <meta http-equiv="Content-Type" content="text/html; charset=UTF-8">
  <meta content="Ann Writer" name="Author">
  <meta description="Anna" content="Jo" row="1" name="CX.castItem">
</head>
<body>
`
}

const kindsRadio = `<p scenestr="1" scenenumber="1" id="r1" class="sceneheading">Kitchen<br>
</p>
<p class="sound">SOUND: a clock ticks<br>
</p>
<p class="character"><span ref="http://celtx.com/res/anna" class="cast">Anna</span><br>
</p>
<p class="dialog">One left.</p>
<p class="music">MUSIC: a slow waltz, then under</p>
<p class="voice">VOICE: a crowd, far off</p>
</body>
</html>
`

const kindsAV = `<p id="v1" class="sceneheading">Scene 1. The Lake</p>
<p id="v2" class="shot">WIDE: A boat on the
lake at dawn.<br>
</p>
<p class="character">Voice:<br>
</p>
<p class="dialog">Every summer the town rows.</p>
<p id="v3" class="shot">CLOSE: Oars.</p>
</body>
</html>
`

const (
	novelFile = "outline-n.html"
	novel     = "The Tin"
	newPage   = "newpage: "
)

const kindsComic = `<p id="c1" class="sceneheading">(2 Panels)<br>
</p>
<p id="c2" class="shot">Wide. A kitchen at night.</p>
<p class="caption">Midnight.</p>
<p id="c3" class="shot">Close on the tin.</p>
<p class="character">ANNA</p>
<p class="parenthetical">(whisper)</p>
<p class="dialog">Mine.</p>
<p id="c4" class="sceneheading"><br>
</p>
<p id="c5" class="shot">The tin, empty.</p>
<p class="character">BRAM</p>
<p class="balloon">Who?</p>
</body>
</html>
`

// kindsNovel is a text document as Celtx keeps one: the body's text,
// paragraphs a blank line (two <br>s) apart, a chapter an <h1> with its
// index card's URI, notes and breakdown spans in the text; and a list and
// a quote as pasted text has them.
const kindsNovel = `<span style="color: rgb(0, 0, 0);"><h1 res="http://celtx.com/res/novel/c1" id="k1">The
Kitchen<span ref="http://celtx.com/res/anna" class="cast"></span></h1>
<br>
<span ref="http://celtx.com/res/anna" class="cast">Anna</span> came
down at <i>midnight</i>.<span date="January 1, 2010" id="n1" text="Check the hour." class="note"></span><br>
<br>
The tin was <b>there</b>, on the shelf.<br>
It was cold.<span mediares="http://celtx.com/res/pic" id="m1" class="media"></span><br>
<br>
# not a heading, * not a list</span>
<h2>On the shelf</h2>
<ul><li>a tin</li><li>a spoon</li></ul>
<blockquote>Leave it.</blockquote>
<h1 res="http://celtx.com/res/novel/c2" id="k2">The Garden</h1>
<br>
Outside, rain.<br>
</body>
</html>
`

func kindsProject(t *testing.T) []byte {
	return project(t, map[string]string{
		ManifestName:    kindsRDF,
		novelFile:       kindHead(novel) + kindsNovel,
		"script-r.html": kindHead("Rain") + kindsRadio,
		"script-v.html": kindHead("The Lake") + kindsAV,
		"script-c.html": kindHead("Midnight") + kindsComic,
	})
}

// TestKindsListed: the scripts in the tree's order, each with its kind
// and the preset it is laid out as, then the text document: "" picks
// the first script, a number counts the text documents after them.
func TestKindsListed(t *testing.T) {
	p, err := ReadProject(kindsProject(t))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range p.Documents() {
		got = append(got, s.Title+" "+s.Kind+" "+s.Format)
	}
	want := []string{"Audio Play Radio radio", "AV AV av", "Comic Book Comic comic", "The Tin Text "}
	formattest.Same(t, "documents", want, got)
	for pick, title := range map[string]string{"": "Audio Play", "4": novel, "the tin": novel, novelFile: novel} {
		if s, perr := p.Script(pick); perr != nil || s.Title != title {
			t.Errorf("Script(%q) = %q, %v; want %q", pick, s.Title, perr, title)
		}
	}
	if _, err = p.Script("5"); err == nil {
		t.Error("Script(5): no error")
	}
	// a project of text documents alone: the first of them
	novel := project(t, map[string]string{ManifestName: kindsRDF, novelFile: kindHead("") + kindsNovel})
	s, err := ParseScript(novel, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rowsOf(s, lex.TypeSection)) == 0 {
		t.Errorf("the novel read no chapters:\n%s", strings.Join(formattest.Rows(s, nil), "\n"))
	}
}

func readKind(t *testing.T, pick string) lex.Screenplay {
	t.Helper()
	s, err := ParseScript(kindsProject(t), pick)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// body is the rows after the title page.
func body(s lex.Screenplay) []string {
	rows := formattest.Rows(s, nil)
	for i, r := range rows {
		if r == newPage {
			return rows[i+1:]
		}
	}
	return rows
}

func TestKindRadio(t *testing.T) {
	formattest.Same(t, "audio play", []string{
		"scene: KITCHEN",
		"action: SOUND: a clock ticks",
		"speaker: ANNA",
		"dialog: One left.",
		"action: MUSIC: a slow waltz, then under",
		"action: VOICE: a crowd, far off",
	}, body(readKind(t, "Audio Play")))
}

// TestKindAV: an AV script's shots are its picture column, as typed;
// the speeches its sound column.
func TestKindAV(t *testing.T) {
	formattest.Same(t, "AV", []string{
		"scene: SCENE 1. THE LAKE",
		"action: WIDE: A boat on the lake at dawn.",
		"speaker: VOICE",
		"dialog: Every summer the town rows.",
		"action: CLOSE: Oars.",
	}, body(readKind(t, "AV")))
}

// TestKindComic: a comic page by page (a page break before each after
// the first) and panel by panel, as Lexington's comic preset writes one.
func TestKindComic(t *testing.T) {
	formattest.Same(t, "comic", []string{
		"scene: PAGE 1 (2 Panels)",
		"action: Panel 1. Wide. A kitchen at night.",
		"speaker: CAPTION",
		"dialog: Midnight.",
		"action: Panel 2. Close on the tin.",
		"speaker: ANNA",
		"paren: (whisper)",
		"dialog: Mine.",
		newPage,
		"scene: PAGE 2",
		"action: Panel 1. The tin, empty.",
		"speaker: BRAM",
		"dialog: Who?",
	}, body(readKind(t, "Comic Book")))
}

// TestKindText: a text document as a script: its chapters sections with
// their index cards, its paragraphs action, its notes and tags kept.
func TestKindText(t *testing.T) {
	s, set, _, err := ParseTags(kindsProject(t), novel)
	if err != nil {
		t.Fatal(err)
	}
	formattest.Same(t, "text", []string{
		"section: # The Kitchen",
		"synopse: Anna finds the tin.",
		"action: Anna came down at *midnight*. [[Check the hour.]]",
		"action: The tin was **there**, on the shelf.", // (a paragraph's lines rows of their own)
		"action: It was cold.",
		"action: # not a heading, * not a list",
		"section: ## On the shelf",
		"action: - a tin",
		"action: - a spoon",
		"action: Leave it.",
		"section: # The Garden",
		"action: Outside, rain.",
	}, body(s))
	if set == nil || len(set.Elements) != 1 || set.Elements[0].Name != "Anna" {
		t.Errorf("tags: %+v", set)
	}
}

// TestKindTextMarkdown: a text document as Markdown, to carry as a
// story's text.
func TestKindTextMarkdown(t *testing.T) {
	p, err := ReadProject(kindsProject(t))
	if err != nil {
		t.Fatal(err)
	}
	md, err := p.Markdown(p.Texts[0])
	if err != nil {
		t.Fatal(err)
	}
	want := `# The Kitchen

Anna came down at *midnight*.

The tin was **there**, on the shelf.\
It was cold.

\# not a heading, \* not a list

## On the shelf

- a tin
- a spoon

> Leave it.

# The Garden

Outside, rain.
`
	formattest.Same(t, "markdown", strings.Split(want, "\n"), strings.Split(md, "\n"))
	if _, err := p.Markdown(p.Scripts[0]); err == nil {
		t.Error("Markdown of a script: no error")
	}
}

// TestKindsThroughFountain: each kind read, written as Fountain and read
// again is what was read (Accolade imports through Fountain's text).
func TestKindsThroughFountain(t *testing.T) {
	for _, pick := range []string{"Audio Play", "AV", "Comic Book", novel} {
		s := readKind(t, pick)
		text := fountainOf(t, s)
		again := fountain.Parse(formattest.Scenes, strings.NewReader(text))
		formattest.Same(t, pick, strings.Split(text, "\n"), strings.Split(fountainOf(t, again), "\n"))
	}
}

// TestTemplate: a template's catalogue (its titles Celtx's DTD entities,
// no files) holds nothing to read, and says so.
func TestTemplate(t *testing.T) {
	rdf := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE RDF [
<!ENTITY % celtxDTD SYSTEM "chrome://celtx/locale/celtx.dtd" >
%celtxDTD;
]>
<RDF:RDF xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:cx="http://celtx.com/NS/v1/"
         xmlns:RDF="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
  <cx:Project RDF:about="http://celtx.com/project/t" dc:title="&project.comic.label;" cx:template="true"/>
  <cx:Document RDF:about="http://celtx.com/res/d" dc:title="&comicBook.label;">
    <cx:doctype RDF:resource="http://celtx.com/NS/v1/ComicDocument"/>
  </cx:Document>
</RDF:RDF>
`
	_, err := ReadProject(project(t, map[string]string{ManifestName: rdf}))
	if err == nil || !strings.Contains(err.Error(), "template") {
		t.Errorf("a template: %v", err)
	}
}

// TestWriteTheatre: a stage play written as Celtx's, its acts Celtx's act
// breaks, reads back as one.
func TestWriteTheatre(t *testing.T) {
	src := "Title: Biscuits\n\n# ACT ONE\n\n.SCENE 1\n\nA kitchen.\n\nANNA\nOne left.\n\n## A beat\n"
	s := formattest.Read(src)
	out := write(t, &CeltxWriter{Kind: KindFor("stageplay")}, s)
	p, err := ReadProject(out)
	if err != nil {
		t.Fatal(err)
	}
	if sc := p.Scripts[0]; sc.Kind != KindTheatre || sc.Format != "stageplay" {
		t.Fatalf("written as %s (%s)", sc.Kind, sc.Format)
	}
	if !strings.Contains(string(scriptHTML(&CeltxWriter{Kind: KindTheatre}, s)), `<p class="act">ACT ONE</p>`) {
		t.Error("no act break written")
	}
	back, _, _, err := p.Read(p.Scripts[0])
	if err != nil {
		t.Fatal(err)
	}
	formattest.Same(t, "stage play", body(s), body(back))
}

// TestFountainTheatre: Fountain in, a stage play of Celtx's out, read
// back, keeps what a screenplay keeps (TestFountain): an act break is
// written only for a section that reads back as it was.
func TestFountainTheatre(t *testing.T) {
	for name, src := range formattest.Inputs(t) {
		t.Run(name, func(t *testing.T) {
			orig := formattest.Read(src)
			back, err := Parse(bytes.NewReader(write(t, &CeltxWriter{Kind: KindTheatre}, orig)))
			if err != nil {
				t.Fatal(err)
			}
			formattest.Same(t, name, celtxRows(orig), celtxRows(back))
		})
	}
	s := formattest.Read("# Act One\n\n.SCENE 1\n\nA room.\n")
	acts := map[writer.Mode]string{writer.Roundtrip: `# Act One`, writer.Clean: `<p class="act">Act One</p>`}
	for mode, want := range acts {
		if got := string(scriptHTML(&CeltxWriter{Kind: KindTheatre, Mode: mode}, s)); !strings.Contains(got, want) {
			t.Errorf("mode %v: no %s in\n%s", mode, want, got)
		}
	}
}

// TestSamples reads Celtx's own sample projects and templates, which may
// not be in the repository (they are Celtx's): CELTX_SAMPLES names a
// folder with CeltxSamples/ and CeltxTemplates/ in it, as Celtx 2.9's
// installation has them. Every document of every sample reads; each
// kind is among them, read as its kind; the templates say they hold
// nothing.
func TestSamples(t *testing.T) {
	dir := os.Getenv("CELTX_SAMPLES")
	if dir == "" {
		t.Skip("CELTX_SAMPLES not set: Celtx's samples are not part of the repository")
	}
	samples, err := filepath.Glob(filepath.Join(dir, "CeltxSamples", "*.celtx"))
	if err != nil {
		t.Fatal(err)
	}
	templates, err := filepath.Glob(filepath.Join(dir, "CeltxTemplates", "*.celtx"))
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) == 0 {
		t.Fatalf("no samples in %s/CeltxSamples", dir)
	}
	kinds := map[string]int{}
	for _, f := range samples {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		p, err := ReadProject(data)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(f), err)
			continue
		}
		for _, sc := range p.Documents() {
			kinds[sc.Kind]++
			s, _, _, err := p.Read(sc)
			if err != nil {
				t.Errorf("%s, document %s: %v", filepath.Base(f), sc.File, err)
				continue
			}
			if len(body(s)) == 0 {
				t.Errorf("%s, document %s: read empty", filepath.Base(f), sc.File)
			}
			checkSample(t, filepath.Base(f)+", "+sc.File, p, sc, s)
		}
	}
	for _, k := range []string{KindScript, KindTheatre, KindRadio, KindAV, KindComic, KindText} {
		if kinds[k] == 0 {
			t.Errorf("no %s document among the samples: %v", k, kinds)
		}
	}
	for _, f := range templates {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ReadProject(data); err == nil || !strings.Contains(err.Error(), "template") {
			t.Errorf("%s: %v", filepath.Base(f), err)
		}
	}
	t.Logf("documents by kind: %v", kinds)
}

// checkSample checks what a sample's document of its kind should read
// as.
func checkSample(t *testing.T, name string, p *Project, sc Script, s lex.Screenplay) {
	t.Helper()
	switch sc.Kind {
	case KindComic:
		for _, h := range rowsOf(s, lex.TypeScene) {
			if !strings.HasPrefix(h, "PAGE ") {
				t.Errorf("%s: a page heading %q", name, h)
			}
		}
		panels := strings.Join(rowsOf(s, lex.TypeAction), "\n")
		if len(rowsOf(s, lex.TypeScene)) == 0 || !strings.HasPrefix(panels, "Panel 1. ") {
			t.Errorf("%s: no pages and panels", name)
		}
	case KindText:
		md, err := p.Markdown(sc)
		if err != nil || strings.TrimSpace(md) == "" {
			t.Errorf("%s: Markdown %v", name, err)
		}
		if strings.Contains(md, "<span") || strings.Contains(md, "<br") {
			t.Errorf("%s: HTML left in the Markdown", name)
		}
	}
	again := fountain.Parse(formattest.Scenes, strings.NewReader(fountainOf(t, s)))
	formattest.Same(t, name, strings.Split(fountainOf(t, s), "\n"), strings.Split(fountainOf(t, again), "\n"))
}

// TestTextEdges: a heading broken by a blank line, a tag after it, reads
// as one heading with its tag; a line after a break that would start a
// list in Markdown is escaped.
func TestTextEdges(t *testing.T) {
	html := kindHead("") + `<h1 res="http://celtx.com/res/novel/c1">The<br><br><span ref="http://celtx.com/res/anna" ` +
		`class="cast">Anna</span> Chapter</h1>A line<br>- not a list<br>
</body>
</html>
`
	data := project(t, map[string]string{ManifestName: kindsRDF, novelFile: html})
	s, set, _, err := ParseTags(data, "")
	if err != nil {
		t.Fatal(err)
	}
	formattest.Same(t, "edges", []string{"section: # The Anna Chapter", "synopse: Anna finds the tin.",
		"action: A line", "action: - not a list"}, body(s))
	if set == nil || len(set.Elements) != 1 {
		t.Errorf("the heading's tag: %+v", set)
	}
	p, err := ReadProject(data)
	if err != nil {
		t.Fatal(err)
	}
	md, err := p.Markdown(p.Texts[0])
	if err != nil {
		t.Fatal(err)
	}
	if want := "# The Anna Chapter\n\nA line\\\n\\- not a list\n"; md != want {
		t.Errorf("markdown %q, want %q", md, want)
	}
}
