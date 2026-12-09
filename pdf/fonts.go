package pdf

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/font"
	"github.com/LaPingvino/lexington/lex"
)

// fonts resolves the rules' Font settings to the PDF's fonts:
//   - "" or Courier (Prime, Badi): the embedded Courier Badi;
//   - Helvetica (or Arial), Times: the PDF's standard fonts, which cover
//     Western European text (cp1252); a line with other characters is
//     printed in Courier Badi instead;
//   - the path of a TrueType or OpenType file, with its -Bold, -Italic and
//     -BoldItalic siblings if there are; an unreadable file is Courier.
//
// In the embedded and file fonts a Hebrew letter with points prints as
// its presentation form when the font has it (composeHebrew).
type fonts struct {
	pdf       canvas.Drawer
	translate func(string) string
	files     map[string]string          // a file's path to its name in the PDF
	has       map[string]func(rune) bool // a font's name to its glyph test
	data      map[string][]byte          // a file font's name to its regular face, name/style to a style's
	runes     []rune                     // the script's characters, for a file font's fallback glyphs
	lang      string                     // the script's language, as the computer's fonts are asked in it
	spanned   map[[2]string]spannedText  // texts taken into spans (spans)
}

func newFonts(pdf canvas.Drawer, runes []rune, lang string) *fonts {
	return &fonts{pdf: pdf, translate: pdf.UnicodeTranslatorFromDescriptor(""),
		files: map[string]string{}, has: map[string]func(rune) bool{}, data: map[string][]byte{}, runes: runes,
		lang: fontLang(lang), spanned: map[[2]string]spannedText{}}
}

// compose is text as the (embedded or file) font name prints it: Hebrew
// letters with points as the presentation forms it has, Arabic shaped
// by the font's own features (arabic.go).
func (f *fonts) compose(name, text string) string {
	has, ok := f.has[name]
	if !ok {
		has = canvas.GlyphTest(font.GetFont(name, ""))
		f.has[name] = has
	}
	if has == nil {
		return text
	}
	text = canvas.ComposeHebrew(text, has)
	if canvas.HasArabic(text) {
		data, ok := f.data[name]
		if !ok {
			data = font.GetFont(name, "")
		}
		if s := canvas.ShaperOf(data); s != nil {
			text, _ = s.Shape(text)
		}
	}
	return text
}

// marks are where the font name in style puts the marks of text (a span
// as written) printed as printed (compose's), one for each character of
// printed: from the shaping of text itself (shapeMarks), in the style's
// own face. Nil where they are not known (no Arabic, or the style's face
// shapes text other than printed): the marks are then placed by
// reshaping the printed form (markOffsets).
func (f *fonts) marks(name, style, text, printed string) []canvas.MarkPlace {
	if f == nil {
		return nil
	}
	has := f.has[name]
	sh := f.shaper(name, style)
	if has == nil || sh == nil {
		return nil
	}
	text = canvas.ComposeHebrew(text, has)
	if !canvas.HasArabic(text) {
		return nil
	}
	out, marks, _ := sh.ShapeMarks(text)
	if out != printed {
		return nil
	}
	return marks
}

// shaper is the shaper of the (embedded or file) font name in a style,
// nil if it has none.
func (f *fonts) shaper(name, style string) *canvas.Shaper {
	if f == nil {
		return nil
	}
	style = strings.ReplaceAll(strings.ToUpper(style), "U", "") // the underline is no face
	if style == "IB" {
		style = "BI"
	}
	data := font.GetFont(name, style)
	if strings.HasPrefix(name, "file:") {
		data = f.data[name+"/"+strings.ToUpper(style)]
		if data == nil {
			data = f.data[name]
		}
	}
	if data == nil {
		return nil
	}
	return canvas.ShaperOf(data)
}

// core are the standard fonts by the names one can give them.
var core = map[string]string{
	"helvetica": "Helvetica", "arial": "Helvetica", "sans": "Helvetica", "sans-serif": "Helvetica",
	"times": "Times", "times new roman": "Times", "serif": "Times",
}

// font is the PDF font for a Font setting and the text as that font
// needs it.
func (f *fonts) font(setting, text string) (string, string) {
	name := f.fontName(setting, text)
	switch {
	case f == nil:
		return name, text
	case name == "Helvetica" || name == "Times":
		return name, f.translate(text)
	}
	return name, f.compose(name, text)
}

// fontName is the font text prints in for a setting (font).
func (f *fonts) fontName(setting, text string) string {
	if f == nil {
		return font.CourierPrimeName
	}
	if name, ok := core[strings.ToLower(strings.TrimSpace(setting))]; ok {
		if !cp1252(text) {
			return font.CourierPrimeName
		}
		return name
	}
	if ext := strings.ToLower(filepath.Ext(setting)); ext == ".ttf" || ext == ".otf" {
		if name := f.file(setting); name != "" {
			return name
		}
	}
	return font.GetFontName(setting)
}

// spans are a text's emphasis (lex.Emphasis), each span's text as the
// font for the setting needs it, and that font.
func (f *fonts) spans(setting, text string) (string, []lex.Span) {
	if f == nil {
		return f.fontName(setting, ""), lex.Emphasis(text)
	}
	key := [2]string{setting, text}
	if s, ok := f.spanned[key]; ok { // (a row's text is measured and printed more than once)
		return s.name, slices.Clone(s.spans)
	}
	spans := lex.Emphasis(text)
	name := f.fontName(setting, lex.Unstyled(text))
	for i := range spans {
		if name == "Helvetica" || name == "Times" {
			spans[i].Text = f.translate(spans[i].Text)
		} else {
			spans[i].Text = f.compose(name, spans[i].Text)
		}
	}
	f.spanned[key] = spannedText{name, slices.Clone(spans)}
	return name, spans
}

// spannedText is a text taken into its spans in its font (fonts.spans).
type spannedText struct {
	name  string
	spans []lex.Span
}

// file registers a font file and its style siblings; "" if unreadable.
func (f *fonts) file(path string) string {
	if name, ok := f.files[path]; ok {
		return name
	}
	regular, err := os.ReadFile(path)
	if err != nil {
		f.files[path] = ""
		return ""
	}
	name := "file:" + path
	base := strings.TrimSuffix(path, filepath.Ext(path))
	base = strings.TrimSuffix(strings.TrimSuffix(base, "-Regular"), "Regular")
	for style, suffixes := range map[string][]string{
		"B": {"-Bold", "Bold"}, "I": {"-Italic", "Italic"}, "BI": {"-BoldItalic", "BoldItalic"},
	} {
		b := regular // without a sibling the regular face does
		for _, s := range suffixes {
			if data, err := os.ReadFile(base + s + filepath.Ext(path)); err == nil {
				b = data
				break
			}
		}
		canvas.AddFont(f.pdf, name, style, canvas.WithFallback(b, style, f.runes, f.lang))
		f.data[name+"/"+style] = b
	}
	canvas.AddFont(f.pdf, name, "", canvas.WithFallback(regular, "", f.runes, f.lang))
	f.files[path] = name
	f.has[name] = canvas.GlyphTest(regular)
	f.data[name] = regular
	return name
}

// cp1252 reports whether the standard fonts can print text.
func cp1252(text string) bool {
	for _, r := range text {
		if r < 0x80 || (r >= 0xA0 && r <= 0xFF) {
			continue
		}
		if !strings.ContainsRune("€‚ƒ„…†‡ˆ‰Š‹ŒŽ‘’“”•–—˜™š›œžŸ", r) {
			return false
		}
	}
	return true
}
