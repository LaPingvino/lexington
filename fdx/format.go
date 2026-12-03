package fdx

import (
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/lexington/rules"
)

// An FDX's (or a Final Draft 5–7 file's) element settings are its look:
// its margins, case, bold, italics, underlining and spacing per
// paragraph type. Lexington keeps them in a format (rules.Set), not in
// the script: the reader leaves out of a paragraph's text the styles its
// type has (a transition's underlining is the format's, not _CUT TO:_),
// and FormatOf makes the format of them, to print the script by. The
// writer (FDXWriter.Elements) writes a format's back as the settings.

// formatKeys are the paragraph types whose look is a format's element:
// by the format's key, the type.
var formatKeys = []struct{ key, typ string }{
	{rules.KeyScene.String(), FDXSceneHeading}, {rules.KeyAction.String(), FDXAction},
	{rules.KeyAllCaps.String(), FDXAction}, {rules.KeySpeaker.String(), FDXCharacter},
	{rules.KeyParen.String(), FDXParenthetical}, {rules.KeyDialog.String(), FDXDialogue},
	{rules.KeyTrans.String(), FDXTransition}, {rules.KeyLyrics.String(), FDXLyrics},
}

// capsTypes are the types whose text Fountain needs in capitals (a
// heading, a cue and a transition are read by them): in capitals in the
// script, whatever their format says.
var capsTypes = map[string]bool{FDXSceneHeading: true, FDXCharacter: true, FDXTransition: true}

// centredType is the type the format's centre element stands for: a
// type with no Fountain element that Final Draft centres (an act's
// heading, > ACT ONE < in Fountain): New Act, else End of Act, else the
// first such; "" for none.
func centredType(es []FdxElementSettings) string {
	var centred []string
	for _, e := range es {
		if _, own := fountainTypes[e.Type]; !own && e.ParagraphSpec.Alignment == alignCenter &&
			!strings.Contains(e.FontSpec.Style, "HiddenText") {
			centred = append(centred, e.Type)
		}
	}
	for _, t := range []string{"New Act", "End of Act", "End Of Act"} {
		if slices.Contains(centred, t) {
			return t
		}
	}
	if len(centred) > 0 {
		return centred[0]
	}
	return ""
}

// FormatOf is the format of an FDX's element settings: rules.Default's
// elements, each that has a type of Final Draft's as that type's
// settings (its indents, alignment, font and size, bold, italics,
// underlining, capitals, line spacing), the centre element as the
// centred act heading's; nil without settings. Indents are as on a
// Letter page.
func FormatOf(es []FdxElementSettings) rules.Set {
	if len(es) == 0 {
		return nil
	}
	byType := map[string]FdxElementSettings{}
	for _, e := range es {
		byType[e.Type] = e
	}
	set := maps.Clone(rules.Default)
	for _, k := range formatKeys {
		if e, ok := byType[k.typ]; ok {
			set[k.key] = formatOfSettings(e, set[k.key])
		}
	}
	if c := centredType(es); c != "" {
		set[rules.KeyCenter.String()] = formatOfSettings(byType[c], set[rules.KeyCenter.String()])
	}
	return set
}

// formatOfSettings is a format element as a type's settings say, over
// the one it had (for what they do not say).
func formatOfSettings(e FdxElementSettings, f rules.Format) rules.Format {
	ps := e.ParagraphSpec
	num := func(s string) (float64, bool) {
		v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		return v, err == nil
	}
	if v, ok := num(ps.LeftIndent); ok {
		f.Left = round2(v)
	}
	if v, ok := num(ps.RightIndent); ok && v > 0 {
		f.Right = round2(math.Max(0, 8.5-v))
	}
	switch ps.Alignment {
	case alignCenter:
		f.Align = "C"
	case alignRight:
		f.Align = "R"
	default:
		f.Align = ""
	}
	f.Spacing = 0
	if v, ok := num(ps.Spacing); ok && v > 1 {
		f.Spacing = v
	}
	styles := strings.Split(e.FontSpec.Style, "+")
	f.Style = ""
	for _, s := range []struct{ name, letter string }{{"Bold", "b"}, {"Italic", "i"}, {"Underline", "u"}} {
		if slices.Contains(styles, s.name) {
			f.Style += s.letter
		}
	}
	f.Caps = slices.Contains(styles, "AllCaps")
	f.Font = fontOf(e.FontSpec.Font)
	f.Size = 0
	if v, ok := num(e.FontSpec.Size); ok && v > 0 && v != 12 {
		f.Size = v
	}
	return f
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// fontOf is a Final Draft font as Lexington names it: Courier (any) its
// own Courier Prime (""), Arial and Helvetica Helvetica, Times Times;
// another as named.
func fontOf(font string) string {
	f := strings.ToLower(strings.TrimSpace(font))
	switch {
	case f == "" || strings.HasPrefix(f, "courier"):
		return ""
	case strings.HasPrefix(f, "arial") || strings.HasPrefix(f, "helvetica"):
		return "Helvetica"
	case strings.HasPrefix(f, "times"):
		return "Times"
	}
	return font
}

// ParseFormat reads an FDX's format (FormatOf) as a format of one's own,
// named after where it is from ("From CSI.fdx": rules.ImportedFormat),
// with the preset nearest to it; an FDX without element settings gives
// the screenplay's.
func ParseFormat(r io.Reader, source string) (rules.Preset, error) {
	var f FdxFile
	if err := xml.NewDecoder(r).Decode(&f); err != nil {
		return rules.Preset{}, fmt.Errorf("reading FDX: %w", err)
	}
	set := FormatOf(f.ElementSettings)
	if set == nil {
		set = rules.Default
	}
	return rules.ImportedFormat(set, source), nil
}

// SettingsOf are the element settings of a format: Final Draft's own
// (as the writer writes for the screenplay), each type with an element
// of the format as that element (its indents, alignment, font, size,
// style, capitals, spacing), New Act and End of Act as the centre
// element; nil for the screenplay's format (rules.Default), whose
// settings are Final Draft's.
func SettingsOf(set rules.Set) []FdxElementSettings {
	if set == nil || !looksOwn(set) {
		return nil
	}
	out := slices.Clone(elementSettings)
	put := func(typ string, f rules.Format, behaviour *FdxBehavior) {
		e := settingsOfFormat(typ, f)
		if i := slices.IndexFunc(out, func(o FdxElementSettings) bool { return o.Type == typ }); i >= 0 {
			e.Behavior = out[i].Behavior
			out[i] = e
			return
		}
		e.Behavior = behaviour
		out = append(out, e)
	}
	for _, k := range formatKeys {
		if k.key == rules.KeyAllCaps.String() {
			continue
		}
		if f, ok := set[k.key]; ok {
			put(k.typ, f, nil)
		}
	}
	if f, ok := set[rules.KeyCenter.String()]; ok {
		act := &FdxBehavior{PaginateAs: FDXSceneHeading, ReturnKey: FDXSceneHeading}
		for _, t := range []string{"New Act", "End of Act"} {
			put(t, f, act)
		}
		for i := range out {
			if out[i].Type == "New Act" {
				out[i].ParagraphSpec.StartsNewPage = "Yes"
			}
		}
	}
	return out
}

// looksOwn reports whether a set's elements with a type of Final
// Draft's (and its centre) look otherwise than the screenplay's
// (rules.Default), its switches (pagination, colours) not counted.
func looksOwn(set rules.Set) bool {
	keys := []string{rules.KeyCenter.String()}
	for _, k := range formatKeys {
		keys = append(keys, k.key)
	}
	for _, k := range keys {
		if set[k] != rules.Default[k] {
			return true
		}
	}
	return false
}

// settingsOfFormat is a format element as a type's settings.
func settingsOfFormat(typ string, f rules.Format) FdxElementSettings {
	var style []string
	for _, s := range []struct{ letter, name string }{{"b", "Bold"}, {"i", "Italic"}, {"u", "Underline"}} {
		if strings.Contains(strings.ToLower(f.Style), s.letter) {
			style = append(style, s.name)
		}
	}
	if f.Caps || capsTypes[typ] {
		style = append(style, "AllCaps")
	}
	align := "Left"
	switch strings.ToUpper(f.Align) {
	case "C":
		align = alignCenter
	case "R":
		align = alignRight
	}
	font := "Courier Final Draft"
	switch fontOf(f.Font) {
	case "Helvetica":
		font = "Arial"
	case "Times":
		font = "Times New Roman"
	case "":
	default:
		font = f.Font
	}
	size := f.Size
	if size == 0 {
		size = 12
	}
	before := "12"
	switch typ {
	case FDXParenthetical, FDXDialogue, FDXLyrics:
		before = "0"
	case FDXSceneHeading:
		before = "24"
	}
	inch := func(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }
	return FdxElementSettings{Type: typ,
		FontSpec: FdxFontSpec{AdornmentStyle: "0", Background: "#FFFFFFFFFFFF", Color: "#000000000000",
			Font: font, RevisionID: "0", Size: strconv.FormatFloat(size, 'f', -1, 64), Style: strings.Join(style, "+")},
		ParagraphSpec: FdxParagraphSpec{Alignment: align, FirstIndent: "0.00", Leading: "Regular", LeftIndent: inch(f.Left),
			RightIndent: inch(8.5 - f.Right), SpaceBefore: before, Spacing: strconv.FormatFloat(f.LineSpacing(), 'f', -1, 64),
			StartsNewPage: "No"}}
}
