package cli

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/LaPingvino/lexington/celtx"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// readCeltx reads a Celtx project's document, o.Script's (else the first
// script: the others are named, for -script), or a Celtx script's HTML
// alone.
func readCeltx(o Options, input io.Reader) (lex.Screenplay, error) {
	data, err := io.ReadAll(input) // a zip is read at random places
	if err != nil {
		return nil, fmt.Errorf("could not read the Celtx project: %w", err)
	}
	p, err := celtx.Open(data)
	if err != nil {
		return nil, err
	}
	sc, err := p.Script(o.Script)
	if err != nil {
		return nil, err
	}
	if docs := p.Documents(); len(docs) > 1 && o.Script == "" {
		log.Printf("The Celtx project holds %d documents: read the first script, %q "+
			"(-script picks another, -scripts lists them)", len(docs), sc.Title)
	}
	if sc.IsText() {
		log.Printf("%q is Celtx's text document: read as prose, its headings sections, its paragraphs action", sc.Title)
	}
	s, _, _, err := p.Read(sc)
	if err != nil {
		return nil, fmt.Errorf("could not read the Celtx script: %w", err)
	}
	return s, nil
}

// celtxDefaults takes what the Celtx document read says of its printing
// as the options not given: its kind's format as -e (a stage play's, an
// audio play's, an AV script's, a comic's: Script.Format), and its head's
// CX.* metas (celtxMeta). Standard input is read for it (into o.in).
func celtxDefaults(o *Options) error {
	if o.From != formatCeltx {
		return nil
	}
	data := o.in
	if data == nil {
		var err error
		if o.Input == "" || o.Input == "-" {
			if data, err = io.ReadAll(os.Stdin); err != nil {
				return err
			}
			o.in = data
		} else if data, err = os.ReadFile(o.Input); err != nil {
			return nil // said when it is read
		}
	}
	p, err := celtx.Open(data)
	if err != nil {
		return nil // said when it is read
	}
	sc, err := p.Script(o.Script)
	if err != nil {
		return nil
	}
	if o.Elements == "" && sc.Format != "" {
		if _, ok := rules.GetPreset(sc.Format); ok {
			o.Elements = sc.Format
			log.Printf("%q is Celtx's %s: laid out as -e %s (-e picks another)", sc.Title, sc.KindName(), sc.Format)
		}
	}
	if meta, err := p.Meta(sc); err == nil {
		celtxMeta(o, meta)
	}
	return nil
}

// CeltxMetas are the CX.* metas of a Celtx script's head Lexington
// prints by (the options they set, unless given), with what each does;
// CeltxUnsupported those it does not, for want of the like.
var (
	CeltxMetas = [][2]string{
		{"CX.script.format", "the format: screenplay, stageplay, radioplay (-e radio), columns (-e av), comic"},
		{"CX.page.size", "the paper: USLetter or A4 (-page)"},
		{"CX.sceneNumbering", "scene numbers: none, left, right or both (-scenenumbers; the scenes numbered)"},
		{"CX.dialog.breaks.enabled", "false: speeches never broken over a page (-pagination keep+widows)"},
		{"CX.dialog.breakbottom.text", "below a broken speech: (MORE) (-more)"},
		{"CX.dialog.breaktop.text", "after the name above its rest: (CONT'D) (-contd)"},
		{"CX.scene.breaks.enabled", "true: the scenes' CONTINUEDs (-continueds)"},
		{"CX.omitTitlePage", "true: no title page (-notitlepage)"},
		{"CX.byline, Author, DC.source, DC.rights, CX.contact",
			"the title page: Credit, Author, Source, Copyright, Contact"},
	}
	CeltxUnsupported = []string{
		"CX.dialog.autocharcontinueds", "CX.sceneLinesBetween", "CX.showSceneHeading", "CX.scenePageBreaks",
		"CX.scene.breakbottom.text", "CX.scene.breaktop.text", "CX.scene.continuedsnumbered",
		"CX.soundCueNumbering", "CX.audioFormat", "CX.bbcShowName", "CX.bbcSketchName", "CX.bbcContact",
	}
)

// celtxMeta takes a Celtx script head's metas as the options not given
// (CeltxMetas).
func celtxMeta(o *Options, meta map[string]string) {
	get := func(k string) string { return strings.TrimSpace(meta[k]) }
	yes := func(k string) bool { return strings.EqualFold(get(k), "true") }
	if o.Page == "" {
		switch strings.ToLower(get("CX.page.size")) {
		case "usletter", "letter":
			o.Page = "letter"
		case paperA4:
			o.Page = paperA4
		}
	}
	if o.SceneNumbers == "" {
		switch v := strings.ToLower(get("CX.sceneNumbering")); v {
		case "left", "right", "both":
			o.SceneNumbers = v
		}
	}
	if o.Pagination == "" && strings.EqualFold(get("CX.dialog.breaks.enabled"), "false") {
		o.Pagination = "keep+widows"
	}
	if o.More == "" {
		o.More = get("CX.dialog.breakbottom.text")
	}
	if o.Contd == "" {
		o.Contd = get("CX.dialog.breaktop.text")
	}
	if yes("CX.scene.breaks.enabled") {
		o.Continueds = true
	}
	if yes("CX.omitTitlePage") {
		o.NoTitlePage = true
	}
}

const paperA4 = "a4"

// withoutTitlePage is the screenplay with its title page left out.
func withoutTitlePage(s lex.Screenplay) lex.Screenplay {
	if len(s) == 0 || s[0].Type != lex.TypeTitlePage {
		return s
	}
	for i, l := range s {
		if l.Type == lex.TypeNewPage {
			return s[i+1:]
		}
	}
	return s
}

// listScripts prints the scripts of a Celtx project, for -script.
func listScripts(name string) error {
	if name == "" || name == "-" {
		return errors.New("-scripts lists the scripts of a Celtx project: give its file")
	}
	data, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	p, err := celtx.Open(data)
	if err != nil {
		return err
	}
	for i, s := range p.Documents() {
		what := s.Kind
		switch {
		case s.Format != "":
			what += ", -e " + s.Format
		case s.IsText():
			what += ", prose"
		}
		fmt.Printf("%d  %s (%s, %s)\n", i+1, s.Title, what, s.File)
	}
	return nil
}
