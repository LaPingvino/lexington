package html

import (
	"fmt"
	"html/template"
	"io"
	"strings"

	"github.com/LaPingvino/inquire/direction"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
	"github.com/LaPingvino/lexington/titlepage"
)

// HTMLWriter implements the writer.Writer interface for HTML output.
// It uses a rules.Set for configurable formatting elements.
type HTMLWriter struct {
	Elements rules.Set // Configuration for elements (margins, fonts, etc.)
	Page     string    // the paper to print on: letter (""), a4, a5
	// ScriptLanguage is the script's language as the configuration has
	// it: what its scene headings are read by where Elements print their
	// parts (rules.Set.ArrangeIn); the zero Language reads as English.
	ScriptLanguage rules.Language
	// RTL is the script's language's direction (rules.TOMLConf.RTL): a
	// line with no direction of its own ("…", "2.") reads right to left.
	// Every other line follows its own letters (dir="auto").
	RTL bool
	// TitlePage lays the title page out (nil: Fountain's): titlepage.go.
	TitlePage *titlepage.Template
	// TitlePictures are its pictures' files, by the names its fields
	// give: put in the page as data. A picture not among them is linked
	// by its name.
	TitlePictures map[string][]byte
	// Dual is how dual dialogue prints: the name once (DualNames), as the
	// PDF prints it (lex.DualPrinted).
	Dual lex.DualOptions
}

// processInlineMarkup turns Fountain's emphasis (lex.Emphasis) into
// HTML: <b>, <i> and <u> around the escaped text.
func processInlineMarkup(text string) template.HTML {
	var b strings.Builder
	for _, s := range lex.Emphasis(text) {
		open, close := "", ""
		for _, t := range []struct {
			on  bool
			tag string
		}{{s.Bold, "b"}, {s.Italic, "i"}, {s.Underline, "u"}} {
			if t.on {
				open += "<" + t.tag + ">"
				close = "</" + t.tag + ">" + close
			}
		}
		b.WriteString(open + template.HTMLEscapeString(s.Text) + close)
	}
	return template.HTML(b.String())
}

// htmlTemplateString is the template for HTML output with configurable CSS
const htmlTemplateString = `
<!DOCTYPE html>
<html>
<head>
<title>Screenplay</title>
<meta charset="UTF-8">
<meta name="generator" content="Lexington">
<style>
body {
    font-family: "{{.Config.FontFamily}}", Courier, monospace;
    font-size: {{.Config.FontSize}}pt;
    background-color: #fdfdfd;
    color: #111;
    margin: 0;
    padding: 0;
}
.page {
    margin: {{.Config.PageMargins}};
    min-height: 9in;
    max-width: 8.5in;
    margin-left: auto;
    margin-right: auto;
}
.scene-heading {
    text-transform: uppercase;
    {{.Config.SceneStyle}}
    margin-inline-start: {{.Config.SceneLeft}}in;
    margin-inline-end: {{.Config.SceneRight}}in;
    margin-top: 1.5em;
    margin-bottom: 1em;
}
.action, .general {
    margin-inline-start: {{.Config.ActionLeft}}in;
    margin-inline-end: {{.Config.ActionRight}}in;
    margin-top: 1em;
    margin-bottom: 1em;
    text-align: justify;
}
.speaker {
    text-transform: uppercase;
    margin-inline-start: {{.Config.SpeakerLeft}}in;
    margin-inline-end: {{.Config.SpeakerRight}}in;
    margin-top: 1em;
    margin-bottom: 0;
}
.dialogue {
    margin-inline-start: {{.Config.DialogLeft}}in;
    margin-inline-end: {{.Config.DialogRight}}in;
    text-align: start;
}
.parenthetical {
    margin-inline-start: {{.Config.ParenLeft}}in;
    margin-inline-end: {{.Config.ParenRight}}in;
    text-align: start;
}
.transition {
    text-transform: uppercase;
    text-align: {{.Config.TransAlign}};
    margin-inline-start: {{.Config.TransLeft}}in;
    margin-inline-end: {{.Config.TransRight}}in;
    margin-top: 1.5em;
    margin-bottom: 1.5em;
}
.empty {
    height: 1em;
}
.dialogue:empty {
    min-height: 1em; /* a blank line within a speech (Fountain's two spaces) */
}
.title-page {
	text-align: center;
	min-height: 100vh;
	display: grid;
	grid-template-columns: 1fr 1fr;
	grid-template-rows: auto 1fr auto;
	position: relative;
}
.title-top { grid-column: 1 / 3; grid-row: 1; }
.title-centre { grid-column: 1 / 3; grid-row: 2; align-self: center; }
.title-page h1 {
	margin: 0 0 1em;
}
.title-page p {
	margin: 0.5em 0;
}
.title-meta { grid-column: 1; grid-row: 3; text-align: start; }
.title-meta-right { grid-column: 2; grid-row: 3; text-align: end; }
.title-meta p, .title-meta-right p {
	margin: 0;
}
.center {
	text-align: center;
	margin-inline-start: {{.Config.CenterLeft}}in;
	margin-inline-end: {{.Config.CenterRight}}in;
}
.dual-dialogue {
	width: {{.Config.DualDialogueWidth}}%;
	margin-top: 1em;
	margin-bottom: 1em;
}
.dual-dialogue td {
	width: 50%;
	vertical-align: top;
	padding: 0 {{.Config.DualCellPadding}}em;
}
.dual-dialogue .speaker {
	margin-inline-start: {{.Config.DualSpeakerLeft}}in;
	margin-inline-end: {{.Config.DualSpeakerRight}}in;
	margin-top: 0;
}
.dual-dialogue .dialogue {
	margin-inline-start: {{.Config.DualDialogLeft}}in;
	margin-inline-end: {{.Config.DualDialogRight}}in;
}
.dual-dialogue .parenthetical {
	margin-inline-start: {{.Config.DualParenLeft}}in;
	margin-inline-end: {{.Config.DualParenRight}}in;
}
.lyrics {
    {{.Config.LyricsStyle}}
    margin-inline-start: {{.Config.LyricsLeft}}in;
    margin-inline-end: {{.Config.LyricsRight}}in;
    text-align: start;
}
.scene-heading { position: relative; }
/* colors (-colors): a bar before the text down a scene, a marker, a band;
   printed as shown */
.colorbar, .marker, .scene-heading[style] { print-color-adjust: exact; -webkit-print-color-adjust: exact; }
.marker { padding: 0 0.05em; }
.scene-number { position: absolute; top: 0; font-weight: normal; }
.scene-number.left { inset-inline-end: calc(100% + 0.25in); }
.scene-number.right { inset-inline-start: calc(100% + 0.25in); }
/* printed as Lexington's PDF is: the paper's size, an inch above and
   below, the elements' indents from the paper's edge, one line (12 pt)
   for each blank line, page numbers top right from page 2 */
@page {
    size: {{.Config.PrintPage}};
    margin: 1in 0 1in 0;
    @top-right { content: counter(page) "."; margin-right: 1in; vertical-align: bottom; padding-bottom: 0.35in; }
}
@page :first { @top-right { content: none; } }
@page title { counter-increment: page 0; @top-right { content: none; } }
{{.Config.PageBoxes}}@media print {
    body { background: none; line-height: 12pt; }
    .page { margin: 0; max-width: none; min-height: 0; }
    .page:has(.title-page) { page: title; }
    /* as the PDF: centred between 1.5 and 1 in, the title a line below 4 in
       from the top, the details 2 in from the bottom */
    .title-page { display: block; height: {{.Config.PrintHeight}}; min-height: 0; position: relative; margin: 0 1in 0 1.5in; }
    .title-page h1 { font-size: inherit; font-weight: normal; margin: 0; }
    .title-page p { margin: 0; }
    .title-top { position: absolute; left: 0; right: 0; top: 0; }
    .title-centre { position: absolute; left: 0; right: 0; top: calc(3in + 12pt); margin: 0; }
    .title-meta { position: absolute; left: 0; top: calc({{.Config.PrintHeight}} - 1in); margin: 0; }
    .title-meta-right { position: absolute; right: 0; top: calc({{.Config.PrintHeight}} - 1in); margin: 0; text-align: end; }

    .page:has(.title-page) + .newpage { display: none; } /* the title page breaks already */
    .scene-heading, .action, .general, .speaker, .dialogue, .parenthetical,
    .transition, .center, .lyrics, .dual-dialogue { margin-top: 0; margin-bottom: 0; }
    .empty { height: 12pt; margin: 0; }
    .newpage { page-break-after: always; break-after: page; }
{{- if .Config.Pagination.Keep}}
    /* pagination (-pagination keep): headings, names and parentheticals
       never last on a page, transitions never first, a speech and dual
       dialogue not broken (no (MORE) in a browser) */
    .scene-heading, .speaker, .parenthetical,
    .scene-heading + .empty, .speaker + .empty, .parenthetical + .empty { break-after: avoid; page-break-after: avoid; }
    /* (apart: a browser without :has() drops only these) */
    .dialogue:has(+ .parenthetical), :has(+ .transition), :has(+ .empty + .transition) { break-after: avoid; page-break-after: avoid; }
    .scene-heading, .speaker, .parenthetical, .dialogue, .transition, .dual-dialogue { break-inside: avoid; page-break-inside: avoid; }
{{- end}}
{{- if .Config.Pagination.Widows}}
    /* (-pagination widows): two lines of a paragraph on each side of a break */
    .action, .general, .dialogue, .center, .lyrics { orphans: 2; widows: 2; }
{{- else}}
    .action, .general, .dialogue, .center, .lyrics { orphans: 1; widows: 1; }
{{- end}}
}
</style>
</head>
<body>
<div class="page">
{{- $inTitle := false -}}
{{- range .Screenplay -}}
    {{- if eq .Type "titlepage" -}}
{{ $.TitlePage }}{{- $inTitle = true -}}{{-
    else if eq .Type "scene" -}}
{{- $h := sceneHeading .Contents -}}
<div class="scene-heading" dir="{{dir $h.Text}}"{{headingColor $.Config.ColorScheme .Color}}>{{markerOpen $.Config.ColorScheme .Color}}{{- processInlineMarkup $h.Text -}}{{markerClose $.Config.ColorScheme .Color}}{{- if $h.Number -}}<span class="scene-number left">{{ $h.Number }}</span><span class="scene-number right">{{ $h.Number }}</span>{{- end -}}</div>{{-
    else if eq .Type "action" "general" -}}
<div class="action" dir="{{dir .Contents}}">{{markerOpen $.Config.ColorScheme .Color}}{{- processInlineMarkup .Contents -}}{{markerClose $.Config.ColorScheme .Color}}</div>{{-
    else if eq .Type "speaker" -}}
<div class="speaker" dir="{{dir .Contents}}">{{markerOpen $.Config.ColorScheme .Color}}{{- processInlineMarkup .Contents -}}{{markerClose $.Config.ColorScheme .Color}}</div>{{-
    else if eq .Type "dialog" -}}
<div class="dialogue" dir="{{dir .Contents}}">{{markerOpen $.Config.ColorScheme .Color}}{{- processInlineMarkup .Contents -}}{{markerClose $.Config.ColorScheme .Color}}</div>{{-
    else if eq .Type "lyrics" -}}
<div class="lyrics" dir="{{dir .Contents}}">{{markerOpen $.Config.ColorScheme .Color}}{{- processInlineMarkup .Contents -}}{{markerClose $.Config.ColorScheme .Color}}</div>{{-
    else if eq .Type "paren" -}}
<div class="parenthetical" dir="{{dir .Contents}}">{{markerOpen $.Config.ColorScheme .Color}}{{- processInlineMarkup .Contents -}}{{markerClose $.Config.ColorScheme .Color}}</div>{{-
    else if eq .Type "trans" -}}
<div class="transition" dir="{{dir .Contents}}">{{markerOpen $.Config.ColorScheme .Color}}{{- processInlineMarkup .Contents -}}{{markerClose $.Config.ColorScheme .Color}}</div>{{-
    else if eq .Type "center" -}}
<div class="center" dir="{{dir .Contents}}">{{markerOpen $.Config.ColorScheme .Color}}{{- processInlineMarkup .Contents -}}{{markerClose $.Config.ColorScheme .Color}}</div>{{-
    else if eq .Type "newpage" -}}
{{- if $inTitle -}}</div>{{- $inTitle = false -}}{{- end -}}
</div>
<div class="newpage"></div>
<div class="page">{{-
    else if eq .Type "empty" -}}
<div class="empty"></div>{{-
    else if eq .Type "colorbar_open" -}}
<div class="colorbar" style="{{css .Contents}}">{{-
    else if eq .Type "colorbar_close" -}}
</div>{{-
    else if eq .Type "dualspeaker_open" -}}
<table class="dual-dialogue"><tr><td>{{-
    else if eq .Type "dualspeaker_next" -}}
</td><td>{{-
    else if eq .Type "dualspeaker_close" -}}
</td></tr></table>{{-
    else -}}{{- end -}}
{{- end -}}
</div>
</body>
</html>
`

// HTMLTemplateData combines configuration and screenplay data for the template
type HTMLTemplateData struct {
	Config     TemplateConfig
	Screenplay lex.Screenplay
	// TitlePage is the title page, opened: the page break closes it
	TitlePage template.HTML
}

// TemplateConfig holds the configuration values for the HTML template
type TemplateConfig struct {
	// Font configuration
	FontFamily string
	FontSize   float64

	// Page layout
	PageMargins string
	PrintPage   string // the CSS @page size: letter, A4, A5
	PrintHeight string // the paper's height within its margins
	// PageBoxes are the @page rules of Highland's {{HEADER}} and
	// {{FOOTER}} (pageBoxes), "" for none
	PageBoxes template.CSS

	// Element margins (in inches)
	ActionLeft   float64
	ActionRight  float64
	SpeakerLeft  float64
	SpeakerRight float64
	DialogLeft   float64
	DialogRight  float64
	ParenLeft    float64
	ParenRight   float64
	SceneLeft    float64
	SceneRight   float64
	TransLeft    float64
	TransRight   float64
	CenterLeft   float64
	CenterRight  float64
	LyricsLeft   float64
	LyricsRight  float64

	// Dual dialogue configuration
	DualDialogueWidth int
	DualCellPadding   float64
	DualSpeakerLeft   float64
	DualSpeakerRight  float64
	DualDialogLeft    float64
	DualDialogRight   float64
	DualParenLeft     float64
	DualParenRight    float64

	// ColorScheme: how scene headings show their notes' colors
	// (lex.ColorScheme's String); "" when they do not
	ColorScheme string

	// Pagination: how printing breaks pages (the rules')
	Pagination rules.Pagination

	// Style configuration
	SceneStyle  template.CSS
	TransAlign  string
	LyricsStyle template.CSS
}

// getTemplateConfig creates TemplateConfig from rules configuration
// elements are the writer's rules, rules.Default if it has none.
func (h *HTMLWriter) elements() rules.Set {
	if h.Elements == nil {
		return rules.Default
	}
	return h.Elements
}

func (h *HTMLWriter) getTemplateConfig() TemplateConfig {
	elements := h.Elements
	if elements == nil {
		elements = rules.Default
	}

	// Get format configurations
	action := elements.Get("action")
	speaker := elements.Get("speaker")
	dialog := elements.Get("dialog")
	paren := elements.Get("paren")
	scene := elements.Get("scene")
	trans := elements.Get("trans")
	center := elements.Get("center")
	lyrics := elements.Get("lyrics")

	// Use industry standard margins directly - HTML can handle them
	// The page width will be set appropriately to accommodate these margins
	htmlActionLeft := action.Left
	htmlSpeakerLeft := speaker.Left
	htmlDialogLeft := dialog.Left
	htmlParenLeft := paren.Left

	// Get dual dialogue specific configuration
	dualSpeaker := elements.Get("dualspeaker")
	dualDialog := elements.Get("dualdialog")
	dualParen := elements.Get("dualparen")

	// Use configured dual dialogue margins
	dualSpeakerLeft := dualSpeaker.Left
	dualDialogLeft := dualDialog.Left
	dualParenLeft := dualParen.Left

	// Build CSS style strings
	sceneStyle := template.CSS("font-weight: normal;")
	if scene.Style == "b" || scene.Style == "B" {
		sceneStyle = template.CSS("font-weight: bold;")
	}

	transAlign := "end" // start and end: the other way round in right-to-left text
	switch trans.Align {
	case "L":
		transAlign = "start"
	case "C":
		transAlign = "center"
	}

	lyricsStyle := template.CSS("font-style: normal;")
	if lyrics.Style == "i" || lyrics.Style == "I" {
		lyricsStyle = template.CSS("font-style: italic;")
	}
	if lyrics.Font != "" && lyrics.Font != "Courier" {
		lyricsStyle = template.CSS(fmt.Sprintf("font-style: italic; font-family: %s;", lyrics.Font))
	}

	// Create page margins string (top, right, bottom, left) - use standard margins
	pageMargins := "1in 0.5in 1in 0.5in"

	return TemplateConfig{
		// Font configuration
		FontFamily: action.Font,
		FontSize:   action.Size,

		// Page layout
		PageMargins: pageMargins,
		PrintPage:   printPage(h.Page),
		PrintHeight: printHeight(h.Page),

		// Element margins (industry standard)
		ActionLeft:   htmlActionLeft,
		ActionRight:  action.Right,
		SpeakerLeft:  htmlSpeakerLeft,
		SpeakerRight: speaker.Right,
		DialogLeft:   htmlDialogLeft,
		DialogRight:  dialog.Right,
		ParenLeft:    htmlParenLeft,
		ParenRight:   paren.Right,
		SceneLeft:    scene.Left,
		SceneRight:   scene.Right,
		TransLeft:    trans.Left,
		TransRight:   trans.Right,
		CenterLeft:   center.Left,
		CenterRight:  center.Right,
		LyricsLeft:   lyrics.Left,
		LyricsRight:  lyrics.Right,

		// Dual dialogue configuration
		DualDialogueWidth: 100,
		DualCellPadding:   0.5,
		DualSpeakerLeft:   dualSpeakerLeft,
		DualSpeakerRight:  dualSpeaker.Right,
		DualDialogLeft:    dualDialogLeft,
		DualDialogRight:   dualDialog.Right,
		DualParenLeft:     dualParenLeft,
		DualParenRight:    dualParen.Right,

		ColorScheme: colorSchemeOf(elements),
		Pagination:  elements.Pagination(),

		// Style configuration
		SceneStyle:  sceneStyle,
		TransAlign:  transAlign,
		LyricsStyle: lyricsStyle,
	}
}

// Write converts the internal lex.Screenplay format to a self-contained HTML file.
// It implements the writer.Writer interface.
func (h *HTMLWriter) Write(w io.Writer, screenplay lex.Screenplay) error {
	// Get template configuration from rules
	config := h.getTemplateConfig()
	// the name once (DualNames); capitals, numbers, parentheticals beside
	// the name
	printable := lex.DualPrinted(lex.Printable(screenplay, printsNot), h.Dual)
	printable = h.elements().Flat(h.elements().ArrangeIn(printable, h.ScriptLanguage))
	config.PageBoxes = pageBoxes(printable)
	title, to := h.titlePageHTML(printable)
	if to > 0 { // the title page, laid out by its template (titlepage.go)
		printable = append(lex.Screenplay{printable[0]}, printable[to:]...)
	}

	// Create combined template data
	templateData := HTMLTemplateData{
		Config:     config,
		Screenplay: withBlocks(printable, config.ColorScheme, h.elements()), // notes are not printed
		TitlePage:  title,
	}

	// Parse and execute the HTML template with better error context
	tmpl, err := template.New("screenplay").Funcs(template.FuncMap{
		"processInlineMarkup": processInlineMarkup,
		"sceneHeading":        sceneHeading,
		"headingColor":        headingColor,
		"css":                 func(s string) template.CSS { return template.CSS(s) },
		"markerOpen":          markerOpen,
		"markerClose":         markerClose,
		"dir":                 h.dir,
	}).Parse(htmlTemplateString)
	if err != nil {
		return fmt.Errorf("failed to parse HTML template: %w", err)
	}

	if err := tmpl.Execute(w, templateData); err != nil {
		return fmt.Errorf("failed to execute HTML template: %w", err)
	}

	return nil
}

// dir is a line's dir attribute: "auto", its own letters deciding,
// except for a line with none (no direction mark, no strong letter) in a
// right-to-left language, which is "rtl" (a browser reads "auto" there as
// left to right).
func (h *HTMLWriter) dir(text string) string {
	if _, own := direction.Own(text); !own && h.RTL {
		return "rtl"
	}
	return "auto"
}

// printPage is the CSS @page size for a paper name.
func printPage(page string) string {
	switch strings.ToLower(page) {
	case "a4":
		return "A4"
	case "a5":
		return "A5"
	}
	return "letter"
}

// printHeight is the paper's height within an inch above and below.
func printHeight(page string) string {
	switch strings.ToLower(page) {
	case "a4":
		return "9.69in"
	case "a5":
		return "6.27in"
	}
	return "9in"
}

// colorSchemeOf is how the rules show colors, "" when they do not.
func colorSchemeOf(set rules.Set) string {
	if !set.ShowsColors() {
		return ""
	}
	return set.ColorScheme().String()
}

// The bar of a scene's color: its width, and how far it is before the
// action's text, in inches.
const (
	barWidth     = 0.04
	barGap       = 1.0
	patternWidth = 0.07 // of a bar with a pattern, for its stripes to show
)

// scheme reads the template's color scheme; ok is false for none.
func scheme(text string) (lex.ColorScheme, bool) {
	if text == "" {
		return lex.ColorScheme{}, false
	}
	sch, err := lex.ParseColorScheme(text)
	return sch, err == nil
}

// hexFor is a color in a style (lex.ColorFor), "" for none.
func hexFor(style lex.ColorStyle, color string) string {
	c, ok := lex.ColorFor(style, color)
	if !ok {
		return ""
	}
	return lex.HexOf(c)
}

// headingColor is the style attribute of a heading in its color: the
// text's color, or a band behind it (the heading's alone; a block's band
// is its wrapper's).
func headingColor(text, color string) template.HTMLAttr {
	sch, ok := scheme(text)
	switch {
	case !ok:
	case sch.Style == lex.ColorText && hexFor(lex.ColorText, color) != "":
		return template.HTMLAttr(` style="color: ` + hexFor(lex.ColorText, color) + `"`)
	case sch.Style == lex.ColorBackground && !sch.Block && hexFor(lex.ColorBackground, color) != "":
		return template.HTMLAttr(` style="background-color: ` + hexFor(lex.ColorBackground, color) + `"`)
	}
	return ""
}

// markerOpen and markerClose put a line's text in a marker: a heading's,
// or every line's of a block (withBlocks gives them its color).
func markerOpen(text, color string) template.HTML {
	if sch, ok := scheme(text); ok && sch.Style == lex.ColorMarker && hexFor(lex.ColorMarker, color) != "" {
		return template.HTML(`<span class="marker" style="background-color: ` + hexFor(lex.ColorMarker, color) + `">`)
	}
	return ""
}

func markerClose(text, color string) template.HTML {
	if markerOpen(text, color) != "" {
		return "</span>"
	}
	return ""
}

// Lines the template gets around a block of a color (a scene, or a
// section whole) in the line style or a background over blocks: their
// Contents is the wrapper's CSS (a bar, a band).
const (
	typeBarOpen  = "colorbar_open"
	typeBarClose = "colorbar_close"
)

// withBlocks puts the lines of each block of a color (a scene or section
// with one, a color on a section covering it whole, a scene's own color
// its own span) between wrapper lines with its bar or band; a page break
// closes the wrapper, the next page opens it again. For a marker over
// blocks, every line gets its block's color.
func withBlocks(s lex.Screenplay, text string, set rules.Set) lex.Screenplay {
	sch, ok := scheme(text)
	if !ok || !(sch.Style == lex.ColorLine || sch.Block) {
		return s
	}
	action := set.Get("action")
	left, right := action.Left-0.05, action.Right-0.05
	// css is a block's background: layers of an image, its place, its size
	css := func(color string) string {
		var images, places, sizes []string
		layer := func(image, place, size string) {
			images, places, sizes = append(images, image), append(places, place), append(sizes, size)
		}
		if bar := hexFor(lex.ColorLine, color); bar != "" && sch.Style == lex.ColorLine {
			x := action.Left - barGap
			if !sch.Patterns {
				layer("linear-gradient("+bar+", "+bar+")", fmt.Sprintf("%.2fin 0", x), fmt.Sprintf("%.2fin 100%%", barWidth))
			} else {
				for _, st := range lex.BarPattern(color).Stripes {
					x0, w := x+st.From*patternWidth, (st.To-st.From)*patternWidth
					image := "linear-gradient(" + bar + ", " + bar + ")"
					if len(st.Dash) > 0 { // dashes: a gradient repeated down the bar
						var stops []string
						at := 0.0
						for k, l := range st.Dash {
							c := bar
							if k%2 == 1 {
								c = "transparent"
							}
							stops = append(stops, fmt.Sprintf("%s %.1fpt %.1fpt", c, at, at+l))
							at += l
						}
						image = "repeating-linear-gradient(to bottom, " + strings.Join(stops, ", ") + ")"
					}
					layer(image, fmt.Sprintf("%.3fin %.1fpt", x0, st.Offset), fmt.Sprintf("%.3fin 100%%", w))
				}
			}
		}
		band := ""
		switch {
		case sch.Style == lex.ColorLine && sch.Tint:
			band = hexFor(lex.ColorTint, color)
		case sch.Style == lex.ColorBackground:
			band = hexFor(lex.ColorBackground, color)
		}
		if band != "" {
			layer("linear-gradient("+band+", "+band+")", fmt.Sprintf("%.2fin 0", left),
				fmt.Sprintf("calc(100%% - %.2fin - %.2fin) 100%%", left, right))
		}
		text := ""
		if sch.Style == lex.ColorText && sch.Block && hexFor(lex.ColorText, color) != "" {
			text = "color: " + hexFor(lex.ColorText, color) // text+block: the lines take it
		}
		if len(images) == 0 {
			return text
		}
		if text != "" {
			text += "; "
		}
		return text + "background-image: " + strings.Join(images, ", ") + "; background-position: " + strings.Join(places, ", ") +
			"; background-size: " + strings.Join(sizes, ", ") + "; background-repeat: no-repeat"
	}
	blocks, colorOf := lex.ColorBlocks(s), map[int]string{}
	for _, l := range s {
		if l.Block != 0 && colorOf[l.Block] == "" {
			colorOf[l.Block] = l.Color
		}
	}
	// a block's wrapper is around its printed lines alone: not blank or
	// unprinted lines at its edge or a page's (dual dialogue's table
	// whole, never cut by a wrapper)
	lex.TrimBlocks(blocks, func(i int) bool {
		switch s[i].Type {
		case lex.TypeDualOpen, lex.TypeDualNext, lex.TypeDualClose:
			return true
		}
		return !printsNot(s[i].Type) && strings.TrimSpace(lex.Unstyled(s[i].Contents)) != ""
	}, func(i int) bool { return s[i].Type == lex.TypeNewPage })
	var out lex.Screenplay
	open := -1 // the block open, -1 for none
	for i, l := range s {
		want, color := blocks[i], colorOf[blocks[i]]
		switch {
		case l.Type == lex.TypeNewPage, l.Type == lex.TypeTitlePage, css(color) == "":
			want = -1
		}
		if want != open {
			if open >= 0 {
				out = append(out, lex.Line{Type: typeBarClose})
			}
			if want >= 0 {
				out = append(out, lex.Line{Type: typeBarOpen, Contents: css(color)})
			}
			open = want
		}
		if sch.Style == lex.ColorMarker && l.Type != lex.TypeScene && l.Type != lex.TypeSection {
			l.Color = color
		}
		out = append(out, l)
	}
	if open >= 0 {
		out = append(out, lex.Line{Type: typeBarClose})
	}
	return out
}

// printsNot reports whether the page leaves out lines of a type (see
// lex.Printable): the template prints these, and the title page's.
func printsNot(t lex.ElementType) bool {
	switch t {
	case lex.TypeScene, lex.TypeAction, "general", lex.TypeSpeaker, lex.TypeDialog, lex.TypeLyrics,
		lex.TypeParen, lex.TypeTrans, lex.TypeCenter:
		return false
	}
	return true
}

// heading is a scene heading's text and its number (#12#), if any.
type heading struct{ Text, Number string }

func sceneHeading(contents string) heading {
	text, number := lex.SceneNumber(contents)
	return heading{strings.TrimSpace(text), number}
}

// pageBoxes are the @page rules for Highland's header and footer (the
// script's first of each: HTML has one for all its pages): their
// segments in the page's margin boxes, %p the page's counter, %pp the
// pages', %# nothing (no browser has the section). A header takes the
// place of the page's number, on the first page too; a title page has
// neither. {{PAGENUMBER}} is not followed.
func pageBoxes(s lex.Screenplay) template.CSS {
	header, footer := lex.PageTexts(s)
	if header == nil && footer == nil {
		return ""
	}
	var b strings.Builder
	boxes := func(d *lex.Directive, where string) string {
		var out strings.Builder
		for i, seg := range [][]lex.PagePart{d.Left, d.Center, d.Right} {
			side := [...]string{"left", "center", "right"}[i]
			content := "none"
			if !d.Off && seg != nil {
				content = cssContent(seg)
			}
			style := ""
			switch side {
			case "left":
				style = " margin-left: 1in; text-align: left;"
			case "right":
				style = " margin-right: 1in; text-align: right;"
			}
			if where == "top" {
				style += " vertical-align: bottom; padding-bottom: 0.35in;"
			} else {
				style += " vertical-align: top; padding-top: 0.35in;"
			}
			fmt.Fprintf(&out, " @%s-%s { content: %s;%s }", where, side, content, style)
		}
		return out.String()
	}
	var rules string
	if header != nil {
		rules += boxes(header, "top")
	}
	if footer != nil {
		rules += boxes(footer, "bottom")
	}
	fmt.Fprintf(&b, "@page {%s }\n@page :first {%s }\n", rules, rules)
	b.WriteString("@page title { @top-left { content: none; } @top-center { content: none; } @top-right { content: none; }" +
		" @bottom-left { content: none; } @bottom-center { content: none; } @bottom-right { content: none; } }\n")
	return template.CSS(b.String())
}

// cssContent is a header's segment as CSS content.
func cssContent(seg []lex.PagePart) string {
	var parts []string
	for _, p := range seg {
		switch p.Kind {
		case lex.PartText:
			q := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", " ", "<", `\3C `).Replace(p.Text)
			parts = append(parts, `"`+q+`"`)
		case lex.PartPage:
			parts = append(parts, "counter(page)")
		case lex.PartPages:
			parts = append(parts, "counter(pages)")
		}
	}
	if parts == nil {
		return `""`
	}
	return strings.Join(parts, " ")
}
