package rules

import "testing"

// The narrator's word is the script's language's: a Hindi script's
// table read labels its narration कथावाचक, not NARRATOR; a language
// without one has English's, and a configuration's own word wins.
func TestNarratorWord(t *testing.T) {
	c := DefaultConf()
	for lang, want := range map[string]string{
		"hi-Deva": "कथावाचक", "hi-Deva-IN": "कथावाचक", "en": "NARRATOR", "": "NARRATOR", "nl": "VERTELLER",
		"ar": "الراوي", Hekaya: "الراوي", "tok": "NARRATOR", "xq": "NARRATOR",
	} {
		if got := c.Language(lang).NarratorWord(); got != want {
			t.Errorf("%q: %q, want %q", lang, got, want)
		}
	}
	c.Languages = map[string]Language{"nl": {Narrator: "VOICE"}}
	if got := c.Language("nl").NarratorWord(); got != "VOICE" {
		t.Errorf("the configuration's own: %q", got)
	}
}
