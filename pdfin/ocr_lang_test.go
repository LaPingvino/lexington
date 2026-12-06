package pdfin

import "testing"

// Every language Tesseract has data for is offered, as a language tag;
// what is no language to pick is not.
func TestTesseractTag(t *testing.T) {
	for code, want := range map[string]string{
		"eng": "en", "heb": "he", "nld": "nl", "epo": "eo", "hin": "hi", "pol": "pl", "tur": "tr",
		"chi_sim": "zh-Hans", "chi_tra": "zh-Hant", "srp_latn": "sr-Latn", "uzb_cyrl": "uz-Cyrl",
		"aze_cyrl": "az-Cyrl", "deu_latf": "de-Latf",
		"osd": "", "equ": "", "chi_sim_vert": "", "ita_old": "", "script/Latin": "",
	} {
		if got := tesseractTag(code); got != want {
			t.Errorf("%s: %q, want %q", code, got, want)
		}
	}
}
