// Package celtx reads and writes Celtx's projects (.celtx), as the
// desktop Celtx (2.x, on Mozilla's XUL, given up around 2012) saves
// them: a zip with project.rdf, an RDF/XML catalogue of the project's
// documents and breakdown, and each script as HTML (script-*.html), a
// paragraph a <p> whose class is its element. The format is as a project
// Celtx saved shows it; no code of Celtx's (CePL) or of Trelby's Celtx
// import (GPL) is in this package.
//
// The script's paragraphs are sceneheading, action, character, dialog,
// parenthetical, transition, shot (read as action, in capitals) and act
// (a stage play's act break, read as a first-level section); a class of
// another kind ("text", "") is action. Bold, italics and underline are
// <b>, <i> and <u> (or a span's style); a line break in a paragraph is
// <br>, and the HTML's own line breaks are spaces. A note is an empty
// <span class="note" text="…">, read at the end of its paragraph's line
// (a paragraph of notes alone is a line of notes); an attachment
// (<span class="media">) is passed over. The title page is the head's:
// <title>, the Author meta, CX.byline (the credit), DC.source, DC.rights
// (the copyright) and CX.contact. A scene's index card text (the
// scene's dc:description in project.rdf, matched by the heading's id) is
// its synopsis. Celtx numbers the scenes itself (scenenumber), so the
// numbers it writes are not read, and none are written.
//
// Breakdown tags are the script's <span ref="…" class="cast">: words
// tagged as the catalogue's item the ref names, of the department the
// item's type is (cx:Cast, cx:Props, cx:Sound…). They are read as
// Lexington's breakdown (lex.TagSet, ParseTags), as Final Draft's are.
// The writer writes the elements of the three departments a project
// Celtx saved shows, Cast, Props and Sound, and leaves the words of the
// other categories plain: their departments' names in Celtx are not
// known here.
//
// Celtx has no dual dialogue, no centred line, no lyrics and no outline,
// so they are kept as Trelby's are (package trelby): the second speaker
// of dual dialogue with a caret ("BOB ^"), a centred line as action with
// Fountain's markers ("> THE END <"), lyrics as dialogue. A section is a
// note of its #s ("# Act One"), a synopsis not on a scene heading a note
// "= …"; both read back as what they were. A scene's number is Fountain's
// marker on its heading (INT. HALL #1#), as Celtx numbers scenes itself;
// a boneyard is a note, /* … */ and all, which reads back as the
// boneyard (lex.NoteBlocks); the title page's fields Celtx has no place
// for (Draft date, Notes) are lines "Draft date: …" at the head of its
// contact, which read back as those fields. Clean, the numbers and those
// fields are left out. Page breaks and revisions have no place in Celtx
// and are left out.
//
// A project holds several documents, a script among them or more than
// one (a screenplay and its stage adaptation), and text documents (a
// novel's chapters, notes): the reader reads the first script in the
// project's tree, or the one asked for (Project.Script), the text
// documents numbered after the scripts.
//
// Each kind of document is read as Lexington has that kind, and named by
// the preset that lays it out (Script.Format; kinds.go):
//
//   - a screenplay (ScriptDocument) as above;
//   - a stage play (TheatreDocument, stageplay): its act a section;
//   - an audio play (RadioDocument, radio): its sound, music and voice
//     cues action, as typed;
//   - an AV script (AVDocument, av): its shots, the picture column,
//     action as typed, its speeches the sound column, which the av
//     preset prints side by side;
//   - a comic (ComicDocument, comic): a page a heading "PAGE 1" (the
//     page's own text after it) with a page break before it, a panel
//     action "Panel 1. …", a caption a speech of CAPTION, a balloon the
//     speech it is; the numbers and words are Lexington's, as Celtx shows
//     its own;
//   - a text document (TextDocument): prose, its headings sections (a
//     chapter's index card its synopsis), its paragraphs action; as
//     Markdown, Project.Markdown.
//
// The writer writes a project of one screenplay, or of one stage play
// (CeltxWriter.Kind: its first-level sections act breaks), its catalogue
// and its scenes; the other kinds are read only, as what they read as
// does not tell their cues apart. Whether desktop Celtx opens what it
// writes is *unverified*: it follows what Celtx itself writes, but no
// Celtx has opened it yet.
package celtx

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// The namespaces of project.rdf.
const (
	nsRDF = "http://www.w3.org/1999/02/22-rdf-syntax-ns#"
	nsCX  = "http://celtx.com/NS/v1/"
	nsDC  = "http://purl.org/dc/elements/1.1/"
)

// ManifestName is the name of the project's catalogue in the zip.
const ManifestName = "project.rdf"

// node is a subject of project.rdf: its types (cx:Document, RDF:Seq;
// the namespace and the name), its properties by "namespace name" (a
// resource's URI or a literal), and a sequence's items, in order. One
// subject can be in several elements (a Seq and the Folder it is): they
// are one node.
type node struct {
	types []string
	props map[string][]string
	items []string
	order int
}

func (n *node) prop(ns, name string) string {
	if v := n.props[ns+" "+name]; len(v) > 0 {
		return v[0]
	}
	return ""
}

func (n *node) is(ns, name string) bool {
	for _, t := range n.types {
		if t == ns+" "+name {
			return true
		}
	}
	return false
}

// typeIn is the node's type's name in namespace ns ("" for none).
func (n *node) typeIn(ns string) string {
	for _, t := range n.types {
		if name, ok := strings.CutPrefix(t, ns+" "); ok {
			return name
		}
	}
	return ""
}

// graph is project.rdf's subjects by their URI (RDF:about).
type graph map[string]*node

func (g graph) get(about string) *node {
	n := g[about]
	if n == nil {
		n = &node{props: map[string][]string{}, order: len(g)}
		g[about] = n
	}
	return n
}

// parseRDF reads RDF/XML as Celtx writes it: the subjects at the top,
// their literals as attributes or elements, their resources as elements
// with RDF:resource, a sequence's items as RDF:li. A template's
// catalogue names its titles by the entities of Celtx's own DTD
// (&project.comic.label;), which are not in the file: they are read as
// written.
func parseRDF(data []byte) (graph, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	g := graph{}
	depth := 0
	var subject *node
	var prop *xml.StartElement
	var text strings.Builder
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch depth {
			case 1:
				if t.Name.Space != nsRDF || t.Name.Local != "RDF" {
					return nil, errors.New("not RDF: no RDF:RDF")
				}
			case 2:
				about := attr(t, nsRDF, "about")
				if about == "" {
					about = "#" + attr(t, nsRDF, "ID")
				}
				subject = g.get(about)
				if !(t.Name.Space == nsRDF && t.Name.Local == "Description") {
					subject.types = append(subject.types, t.Name.Space+" "+t.Name.Local)
				}
				for _, a := range t.Attr {
					if a.Name.Space != nsRDF && a.Name.Space != "xmlns" && a.Name.Space != "" {
						k := a.Name.Space + " " + a.Name.Local
						subject.props[k] = append(subject.props[k], a.Value)
					}
				}
			case 3:
				p := t.Copy()
				prop = &p
				text.Reset()
			}
		case xml.CharData:
			if depth == 3 {
				text.Write(t)
			}
		case xml.EndElement:
			if depth == 3 && prop != nil && subject != nil {
				v := attr(*prop, nsRDF, "resource")
				if v == "" {
					v = text.String()
				}
				if prop.Name.Space == nsRDF && prop.Name.Local == "li" {
					subject.items = append(subject.items, v)
				} else {
					k := prop.Name.Space + " " + prop.Name.Local
					subject.props[k] = append(subject.props[k], v)
				}
				prop = nil
			}
			depth--
		}
	}
	return g, nil
}

func attr(t xml.StartElement, ns, name string) string {
	for _, a := range t.Attr {
		if a.Name.Local == name && (a.Name.Space == ns || ns == "") {
			return a.Value
		}
	}
	return ""
}

// Script is one of a project's documents: a script, or a text document
// (Kind Text).
type Script struct {
	// Title is its name in the project ("Screenplay").
	Title string
	// File is its HTML's name in the zip.
	File string
	// Kind is its document's type in Celtx, without "Document": Script
	// (a screenplay), Theatre (a stage play), Radio (an audio play), AV
	// (an audio-visual script), Comic, Text (a text document: a novel's
	// chapters, notes), or another of Celtx's.
	Kind string
	// Format is the preset of Lexington's that lays its kind out (-e,
	// rules.GetPreset): stageplay, radio, comic, av; "" for the
	// screenplay and a text document.
	Format string
	res    string // its URI in project.rdf
}

// Kinds Celtx's documents are of, as Script.Kind has them.
const (
	KindScript  = "Script"
	KindTheatre = "Theatre"
	KindRadio   = "Radio"
	KindAV      = "AV"
	KindComic   = "Comic"
	KindText    = "Text"
)

// formats are the presets that lay the kinds out (Script.Format).
var formats = map[string]string{KindTheatre: "stageplay", KindRadio: "radio", KindComic: "comic", KindAV: "av"}

// KindName is the kind's name in words: "stage play", "audio play".
func (s Script) KindName() string {
	switch s.Kind {
	case KindScript:
		return "screenplay"
	case KindTheatre:
		return "stage play"
	case KindRadio:
		return "audio play"
	case KindAV:
		return "AV script"
	case KindComic:
		return "comic"
	case KindText:
		return "text document"
	}
	return s.Kind + " document"
}

// KindFormat is the preset that lays a kind out ("" the screenplay's).
func KindFormat(kind string) string { return formats[kind] }

// IsText tells whether the document is a text document (prose), read
// as Markdown (Project.Markdown) or as a screenplay of sections and
// action.
func (s Script) IsText() bool { return s.Kind == KindText }

// Project is a Celtx project as read: its title, its scripts and its
// text documents.
type Project struct {
	Title   string
	Scripts []Script
	// Texts are its text documents, in the order of the project's tree:
	// numbered after the scripts (Project.Script).
	Texts []Script
	files map[string]func() ([]byte, error) // the zip's files, by name
	g     graph
}

// Documents are the project's scripts, then its text documents, as
// Project.Script numbers them.
func (p *Project) Documents() []Script {
	return append(append([]Script(nil), p.Scripts...), p.Texts...)
}

// file is a document's HTML.
func (p *Project) file(sc Script) ([]byte, error) {
	f, ok := p.files[sc.File]
	if !ok {
		return nil, fmt.Errorf("no %s in the project", sc.File)
	}
	return f()
}

// IsProject tells whether a file's bytes are a Celtx project: a zip with
// a project.rdf, or with a script's HTML (script*.html) and no
// catalogue, as a script sent alone in a zip is.
func IsProject(data []byte) bool {
	if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return false
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false
	}
	for _, f := range z.File {
		if f.Name == ManifestName || isScriptFile(f.Name) {
			return true
		}
	}
	return false
}

// Open reads what Celtx keeps a script in: a project's zip (ReadProject),
// or a script's HTML alone (ReadScriptHTML), as Celtx sends one to be
// printed: any markup is read as that, as one told it is Celtx's.
func Open(data []byte) (*Project, error) {
	if isMarkup(data) {
		return ReadScriptHTML(data)
	}
	return ReadProject(data)
}

// isMarkup tells whether data starts as HTML or XML does.
func isMarkup(data []byte) bool {
	return bytes.HasPrefix(bytes.TrimLeft(bytes.TrimPrefix(data, []byte("\ufeff")), " \t\r\n"), []byte("<"))
}

// ScriptHTMLName is the name a script's HTML read alone has in its
// project (ReadScriptHTML): Script.File.
const ScriptHTMLName = "script.html"

// ReadScriptHTML reads a script's HTML alone, with no project around it:
// a project of that one script, its kind as its head's CX.script.format
// says (KindOf), its title the head's. Any HTML with paragraphs is read
// so (IsScriptHTML tells Celtx's from other HTML).
func ReadScriptHTML(data []byte) (*Project, error) {
	errNone := errors.New("not a Celtx script: no paragraphs (<p class=\"sceneheading\">, action, …)")
	if !isMarkup(data) {
		return nil, errNone
	}
	p := &Project{files: map[string]func() ([]byte, error){
		ScriptHTMLName: func() ([]byte, error) { return data, nil },
	}}
	doc, err := parseHTML(data)
	if err != nil {
		return nil, fmt.Errorf("could not read the Celtx script: %w", err)
	}
	if len(doc.paras) == 0 {
		return nil, errNone
	}
	kind := KindOf(doc.meta[MetaFormat])
	p.Title = strings.TrimSpace(doc.title)
	p.Scripts = []Script{{Title: cmp.Or(p.Title, "Script"), File: ScriptHTMLName, Kind: kind, Format: formats[kind]}}
	return p, nil
}

// celtxClasses are paragraphs of Celtx's own classes, by which a script's
// HTML is told from other HTML (Lexington's own writes none of them).
var celtxClasses = regexp.MustCompile(
	`(?i)<p\b[^>]*\bclass\s*=\s*["']?(sceneheading|character|dialog|parenthetical|transition|shot)\b`)

// IsScriptHTML tells whether data is a Celtx script's HTML: HTML with
// paragraphs of Celtx's classes, or a head with Celtx's CX.* metas.
func IsScriptHTML(data []byte) bool {
	text := bytes.TrimLeft(bytes.TrimPrefix(data, []byte("\ufeff")), " \t\r\n")
	if !bytes.HasPrefix(text, []byte("<")) {
		return false
	}
	head := text[:min(len(text), 1<<16)]
	lower := bytes.ToLower(head)
	if !bytes.Contains(lower, []byte("<html")) && !bytes.Contains(lower, []byte("<body")) {
		return false
	}
	return celtxClasses.Match(head) || bytes.Contains(head, []byte(`name="CX.`))
}

// MetaFormat is the head's meta that names a script's kind.
const MetaFormat = "CX.script.format"

// KindOf is the kind a script's CX.script.format names: screenplay (or
// none) KindScript, stageplay KindTheatre, radioplay KindRadio, columns
// KindAV, comic KindComic.
func KindOf(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "stageplay", "theatre", "theater":
		return KindTheatre
	case "radioplay", "radio", "audioplay":
		return KindRadio
	case "columns", "av":
		return KindAV
	case "comic":
		return KindComic
	}
	return KindScript
}

// Meta is the head's metas of a document's HTML (CX.page.size: A4), by
// their names.
func (p *Project) Meta(sc Script) (map[string]string, error) {
	data, err := p.file(sc)
	if err != nil {
		return nil, err
	}
	doc, err := parseHTML(data)
	if err != nil {
		return nil, err
	}
	return doc.meta, nil
}

// ReadProject reads a project's zip: its catalogue and the scripts in it,
// in the order of the project's tree (folders in their place), then any
// script the tree does not hold. A zip with no catalogue is its script
// files' (script*.html), each of the kind its head names (KindOf).
func ReadProject(data []byte) (*Project, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("not a Celtx project (a zip): %w", err)
	}
	p := &Project{files: map[string]func() ([]byte, error){}}
	for _, f := range z.File {
		p.files[f.Name] = func() ([]byte, error) { return readFile(f) }
	}
	if mf, ok := p.files[ManifestName]; ok {
		man, err := mf()
		if err != nil {
			return nil, err
		}
		if p.g, err = parseRDF(man); err != nil {
			return nil, fmt.Errorf("could not read %s: %w", ManifestName, err)
		}
	}
	p.catalogued()
	if len(p.Scripts) == 0 { // no catalogue of them: the script files
		if err := p.scriptFiles(); err != nil {
			return nil, err
		}
	}
	if len(p.Scripts) == 0 && len(p.Texts) == 0 {
		if p.g == nil {
			return nil, errors.New("not a Celtx project: no " + ManifestName + " and no script (script*.html)")
		}
		return nil, errors.New("the Celtx project holds no script and no text document (a template holds none)")
	}
	return p, nil
}

// catalogued takes in the documents project.rdf names.
func (p *Project) catalogued() {
	seen := map[string]bool{}
	var walk func(res string, depth int)
	walk = func(res string, depth int) {
		n, ok := p.g[res]
		if !ok || seen[res] || depth > 32 {
			return
		}
		seen[res] = true
		p.add(res, n)
		for _, it := range n.items {
			walk(it, depth+1)
		}
	}
	var subjects []string
	for res := range p.g {
		subjects = append(subjects, res)
	}
	sort.Slice(subjects, func(i, j int) bool { return p.g[subjects[i]].order < p.g[subjects[j]].order })
	for _, res := range subjects {
		n := p.g[res]
		if !n.is(nsCX, "Project") {
			continue
		}
		p.Title = n.prop(nsDC, "title")
		for _, c := range n.props[nsCX+" components"] {
			walk(c, 0)
		}
	}
	for _, res := range subjects { // the scripts outside the tree
		if !seen[res] && p.add(res, p.g[res]) {
			seen[res] = true
		}
	}
}

// scriptFiles takes in the zip's script files, of a project with no
// catalogue of them: each of the kind its head names.
func (p *Project) scriptFiles() error {
	var names []string
	for name := range p.files {
		if isScriptFile(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		sc := Script{Title: strings.TrimSuffix(path.Base(name), ".html"), File: name, Kind: KindScript}
		if p.g == nil { // a script alone: its head says its kind and title
			data, err := p.file(sc)
			if err != nil {
				return err
			}
			if doc, err := parseHTML(data); err == nil {
				sc.Kind = KindOf(doc.meta[MetaFormat])
				sc.Format = formats[sc.Kind]
				sc.Title = cmp.Or(strings.TrimSpace(doc.title), sc.Title)
			}
		}
		p.Scripts = append(p.Scripts, sc)
	}
	return nil
}

// add takes in the node as a script or a text document, if it is one in
// the zip.
func (p *Project) add(res string, n *node) bool {
	s, ok := p.script(res, n)
	switch {
	case !ok:
		return false
	case s.IsText():
		p.Texts = append(p.Texts, s)
	default:
		p.Scripts = append(p.Scripts, s)
	}
	return true
}

// script is the node as a document, if it is one in the zip: a document
// of a script's type or a text document's, or with a script's file.
func (p *Project) script(res string, n *node) (Script, bool) {
	file := n.prop(nsCX, "localFile")
	if _, ok := p.files[file]; !ok {
		return Script{}, false
	}
	kind := strings.TrimSuffix(strings.TrimPrefix(n.prop(nsCX, "doctype"), nsCX), "Document")
	switch kind {
	case KindScript, KindTheatre, KindRadio, KindAV, KindComic, KindText:
	default:
		if !isScriptFile(file) {
			return Script{}, false
		}
	}
	kind = cmp.Or(kind, KindScript)
	return Script{Title: n.prop(nsDC, "title"), File: file, Kind: kind, Format: formats[kind], res: res}, true
}

func isScriptFile(name string) bool {
	base := path.Base(name)
	return strings.HasPrefix(base, "script") && strings.HasSuffix(base, ".html")
}

// Script is the document pick names: its number from 1 (the scripts,
// then the text documents: Documents), or its title or file name (any
// case); "" is the first script, or the first text document of a
// project with no script.
func (p *Project) Script(pick string) (Script, error) {
	docs := p.Documents()
	pick = strings.TrimSpace(pick)
	if pick == "" {
		return docs[0], nil
	}
	if n, err := strconv.Atoi(pick); err == nil {
		if n < 1 || n > len(docs) {
			return Script{}, fmt.Errorf("the project has %d documents, not a document %d", len(docs), n)
		}
		return docs[n-1], nil
	}
	for _, s := range docs {
		if strings.EqualFold(s.Title, pick) || strings.EqualFold(s.File, pick) {
			return s, nil
		}
	}
	var names []string
	for _, s := range docs {
		names = append(names, strconv.Quote(s.Title))
	}
	return Script{}, fmt.Errorf("no document %q in the project: it has %s", pick, strings.Join(names, ", "))
}

func readFile(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}
