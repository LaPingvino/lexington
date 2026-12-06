package pdf

import (
	"regexp"
	"strings"
)

// TeX's Computer Modern fonts (dvips, Distiller, pdfTeX's older output)
// carry their own encodings, which a PDF often leaves to the font: an
// /Encoding with a few /Differences over the font's built-in one, or
// none at all. Read as Latin-1 the ligatures vanish ("Ja e" for Jaffe,
// " eld" for field), “ comes out as \ and — as |. texEncoding is the
// built-in encoding of such a font, by its name.

// texFont matches a Computer Modern font's name, with or without a
// subset's prefix (IEFDMD+CMSY10): its family's letters.
var texFont = regexp.MustCompile(`^(?:[A-Z]{6}\+)?(CM[A-Z]*?|LCMSS[A-Z]*?)\d+$`)

// texEncoding is the built-in encoding of a TeX font by its BaseFont, or
// nil for a font that isn't one.
func texEncoding(baseFont string) *[256]rune {
	m := texFont.FindStringSubmatch(baseFont)
	if m == nil {
		return nil
	}
	switch family := m[1]; {
	case family == "CMMI" || family == "CMMIB":
		return &omlEncoding
	case family == "CMSY" || family == "CMBSY":
		return &omsEncoding
	case family == "CMEX":
		return nil // big delimiters: nothing for text
	case strings.HasPrefix(family, "CMTT") || family == "CMSLTT" || family == "CMITT" || family == "CMTCSC":
		return &ot1ttEncoding
	case family == "CMTI" || family == "CMBXTI" || family == "CMU":
		return &ot1itEncoding
	}
	return &ot1Encoding
}

// ot1Encoding is TeX's OT1, Computer Modern Roman's (cmr, cmbx, cmsl, cmss,
// cmcsc …).
var ot1Encoding = func() [256]rune {
	var e [256]rune
	for i := 32; i < 127; i++ {
		e[i] = rune(i)
	}
	copy(e[:32], []rune{
		'Γ', 'Δ', 'Θ', 'Λ', 'Ξ', 'Π', 'Σ', 'Υ', 'Φ', 'Ψ', 'Ω', 'ﬀ', 'ﬁ', 'ﬂ', 'ﬃ', 'ﬄ',
		'ı', 'ȷ', '`', '´', 'ˇ', '˘', '¯', '˚', '¸', 'ß', 'æ', 'œ', 'ø', 'Æ', 'Œ', 'Ø',
	})
	e[32] = ' ' // the "suppress" slash: a space as text
	e[34], e[39] = '”', '’'
	e[60], e[62] = '¡', '¿'
	e[92], e[94], e[95], e[96] = '“', 'ˆ', '˙', '‘'
	e[123], e[124], e[125], e[126], e[127] = '–', '—', '˝', '˜', '¨'
	return e
}()

// ot1itEncoding is OT1 in Computer Modern italic: £ for $.
var ot1itEncoding = func() [256]rune {
	e := ot1Encoding
	e['$'] = '£'
	return e
}()

// ot1ttEncoding is OT1 in Computer Modern typewriter: ASCII as typed.
var ot1ttEncoding = func() [256]rune {
	e := ot1Encoding
	for _, c := range `"'<>\_{|}~` {
		e[c] = c
	}
	e[11], e[12], e[13], e[14], e[15] = '↑', '↓', '\'', '¡', '¿'
	e[32] = '␣'
	return e
}()

// omlEncoding is TeX's math italic (cmmi): Greek, old-style digits,
// italic Latin.
var omlEncoding = func() [256]rune {
	var e [256]rune
	for i, r := range []rune("ΓΔΘΛΞΠΣΥΦΨΩαβγδϵζηθικλμνξπρστυϕχψωεϑϖϱςφ↼↽⇀⇁''▹◃0123456789.,</>⋆∂") {
		e[i] = r
	}
	for c := 'A'; c <= 'Z'; c++ {
		e[c] = c
	}
	for c := 'a'; c <= 'z'; c++ {
		e[c] = c
	}
	e[91], e[92], e[93], e[94], e[95], e[96] = '♭', '♮', '♯', '⌣', '⌢', 'ℓ'
	e[123], e[124], e[125], e[126], e[127] = 'ı', 'ȷ', '℘', '→', '⁀'
	return e
}()

// omsEncoding is TeX's math symbols (cmsy): operators, arrows, relations,
// and the bullet, dagger and section sign text uses.
var omsEncoding = func() [256]rune {
	var e [256]rune
	for i, r := range []rune("−·×∗÷⋄±∓⊕⊖⊗⊘⊙◯∘•≍≡⊆⊇≤≥⪯⪰∼≈⊂⊃≪≫≺≻←→↑↓↔↗↘≃⇐⇒⇑⇓⇔↖↙∝′∞∈∋△▽/↦∀∃¬∅ℜℑ⊤⊥ℵ") {
		e[i] = r
	}
	for c := 'A'; c <= 'Z'; c++ { // calligraphic capitals
		e[c] = c
	}
	for i, r := range []rune("∪∩⊎∧∨⊢⊣⌊⌋⌈⌉{}⟨⟩|‖↕⇕\\≀√⨿∇∫⊔⊓⊑⊒§†‡¶♣♦♥♠") {
		e[91+i] = r
	}
	return e
}()

// unligature is a character as text: a typeset ligature (ﬁ, ﬀ, ﬄ, TeX's
// and many fonts') as its letters, so that the words read, search and
// spell as typed; any other as it is.
func unligature(r rune) string {
	switch r {
	case 'ﬀ':
		return "ff"
	case 'ﬁ':
		return "fi"
	case 'ﬂ':
		return "fl"
	case 'ﬃ':
		return "ffi"
	case 'ﬄ':
		return "ffl"
	case 'ﬅ', 'ﬆ':
		return "st"
	}
	return string(r)
}
