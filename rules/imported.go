package rules

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// A script read from Final Draft (.fdr, .fdt, .fdx) brings its own look:
// its element definitions, which Lexington makes a format of one's own
// (ImportedFormat), kept beside the script and not in it, with the
// preset nearest to it so that one can switch to the standard one.

// comparedKeys are the elements NearestPreset compares.
var comparedKeys = []string{"scene", "action", "speaker", "paren", "dialog", "trans", "center"}

// Distance is how far two sets' looks are apart: over the elements a
// script has most (comparedKeys), the inches their margins differ (of
// text at the left its left margin, its right one half; of text at the
// right its right margin; of centred text its middle), and a
// point for each of style (bold, italics, underlining), capitals,
// alignment and font that differs, three for line spacing (double-spaced
// dialogue is what sets a page apart most). Capitals do not count
// on headings, cues and transitions, which Fountain has in capitals
// anyway.
func Distance(a, b Set) float64 {
	d := 0.0
	for _, k := range comparedKeys {
		fa, fb := a.Get(k), b.Get(k)
		switch align := strings.ToUpper(cmpOr(fa.Align, "L")); {
		case align != strings.ToUpper(cmpOr(fb.Align, "L")):
			d += math.Abs(fa.Left-fb.Left) + math.Abs(fa.Right-fb.Right)
		case align == "R": // where its lines end
			d += math.Abs(fa.Right - fb.Right)
		case align == "C": // its middle
			d += math.Abs((fa.Left-fa.Right)-(fb.Left-fb.Right)) / 2
		default: // where its lines start; their ragged end counts half
			d += math.Abs(fa.Left-fb.Left) + math.Abs(fa.Right-fb.Right)/2
		}
		for _, c := range "biu" {
			if strings.ContainsRune(strings.ToLower(fa.Style), c) != strings.ContainsRune(strings.ToLower(fb.Style), c) {
				d++
			}
		}
		if fa.Caps != fb.Caps && k != "scene" && k != "speaker" && k != "trans" {
			d++
		}
		if strings.ToUpper(cmpOr(fa.Align, "L")) != strings.ToUpper(cmpOr(fb.Align, "L")) {
			d++
		}
		if fa.LineSpacing() != fb.LineSpacing() { // the look of a page most of all
			d += 3
		}
		if fontFamily(fa.Font) != fontFamily(fb.Font) {
			d += 0.5
		}
	}
	return d
}

// fontFamily is a font as compared: Courier's and the default one alike.
func fontFamily(f string) string {
	f = strings.ToLower(f)
	if f == "" || strings.Contains(f, "courier") {
		return "courier"
	}
	return f
}

// NearestPreset is the preset of a list whose look is nearest to a set
// (Distance), and how far it is; the screenplay's for an empty list.
func NearestPreset(set Set, list []Preset) (Preset, float64) {
	best, dist := Preset{Key: ScreenplayPreset, Name: "Screenplay", Elements: Default}, math.Inf(1)
	for _, p := range list {
		if d := Distance(set, p.Elements); d < dist-1e-9 {
			best, dist = p, d
		}
	}
	if math.IsInf(dist, 1) {
		dist = Distance(set, Default)
	}
	return best, dist
}

// ImportedKey is the key of a format made from a file (ImportedFormat):
// "from-" and its name without its extension, in lower-case letters and
// digits with dashes between ("From CSI.fdr": from-csi).
func ImportedKey(source string) string {
	name := strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
	var b strings.Builder
	b.WriteString("from")
	dash := true
	for _, r := range strings.ToLower(name) {
		if r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			if dash {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
			continue
		}
		dash = true
	}
	return b.String()
}

// ImportedFormat is a set read from a file's element definitions as a
// format of one's own: its key (ImportedKey), its name ("From
// CSI.fdr"), a description that names the preset nearest to it, and in
// Nearest that preset's key, for a program to offer the switch.
func ImportedFormat(set Set, source string) Preset {
	base := filepath.Base(source)
	near, dist := NearestPreset(set, Presets())
	how := "close to"
	switch {
	case dist < 0.05:
		how = "the same as"
	case dist > 3:
		how = "nearest to"
	}
	return Preset{
		Key:  ImportedKey(source),
		Name: "From " + base,
		Description: fmt.Sprintf("The layout of %s's element definitions (margins, case, bold, underlining, spacing), "+
			"%s the preset %q (%s).", base, how, near.Name, near.Key),
		Elements: set,
		Nearest:  near.Key,
	}
}

// FormatFile is a preset as a format file (name.toml, as -formats folders
// and presets/ hold them): its name, description and paper, and each of
// its elements with the fields it sets.
func FormatFile(p Preset) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "Name = %s\nDescription = %s\n", strconv.Quote(p.Name), strconv.Quote(p.Description))
	if p.Page != "" {
		fmt.Fprintf(&b, "Page = %s\n", strconv.Quote(p.Page))
	}
	keys := make([]string, 0, len(p.Elements))
	for k := range p.Elements {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	num := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	for _, k := range keys {
		f := p.Elements[k]
		fmt.Fprintf(&b, "\n[Elements.%s]\n", k)
		if f.Left != 0 || f.Right != 0 {
			fmt.Fprintf(&b, "Left = %s\nRight = %s\n", num(f.Left), num(f.Right))
		}
		for _, s := range []struct{ name, v string }{{"Font", f.Font}, {"Style", f.Style}, {"Align", f.Align},
			{"Prefix", f.Prefix}, {"Postfix", f.Postfix}, {"Join", f.Join}, {"Separator", f.Separator},
			{"To", f.To}, {"Pattern", f.Pattern}, {"Number", f.Number}} {
			if s.v != "" {
				fmt.Fprintf(&b, "%s = %s\n", s.name, strconv.Quote(s.v))
			}
		}
		if f.Size != 0 {
			fmt.Fprintf(&b, "Size = %s\n", num(f.Size))
		}
		if f.Spacing != 0 {
			fmt.Fprintf(&b, "Spacing = %s\n", num(f.Spacing))
		}
		if f.Caps {
			b.WriteString("Caps = true\n")
		}
		if f.Hide {
			b.WriteString("Hide = true\n")
		}
	}
	return []byte(b.String())
}
