package rules

import (
	"slices"
	"strings"
	"testing"
)

func TestProposedWords(t *testing.T) {
	c := DefaultConf()
	text := "INT. KITCHEN - DAY\n\nShe cooks.\n\nEXT. GARDEN - NIGHT\n\nint. kitchen - later\n\n.MONTAGE\n\nI/E CAR - DAY"
	got := c.ProposedWords(text, "en", "nl")
	want := []WordProposal{{"INT", 2, "BIN."}, {"EXT", 1, "BUI."}, {"I/E", 1, "BIN./BUI."}}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestTranslatedLines(t *testing.T) {
	c := DefaultConf()
	words := map[string]string{"INT": "INNEN.", "EXT.": "DRAUSSEN", "I/E": ""}
	in := "INT. KITCHEN - DAY #3#\n\nShe cooks.\n\nEXT. GARDEN - NIGHT\n\n" +
		"I/E CAR - DAY\n\n.MONTAGE\n\n\u200FINT. HALL"
	out, headings, kept, actions := c.TranslatedLines(strings.Split(in, "\n"), "en", "de", words)
	want := "INNEN. KITCHEN - DAY #3#\n\nShe cooks.\n\n.DRAUSSEN GARDEN - NIGHT\n\n" +
		"I/E CAR - DAY\n\n.MONTAGE\n\n\u200FINNEN. HALL"
	if got := strings.Join(out, "\n"); got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
	// I/E (cleared) and .MONTAGE are kept; DRAUSSEN is no German scene word: dotted
	if headings != 3 || kept != 2 || actions != 0 {
		t.Errorf("headings %d kept %d actions %d", headings, kept, actions)
	}
	// kept, and no heading in Dutch by itself: dotted
	if got, _, kept := c.TranslatedHeading("I/E CAR", "en", "nl", words); got != ".I/E CAR" || !kept {
		t.Errorf("I/E to nl: %q %v", got, kept)
	}
	// a forced heading with a scene word: translated, its dot kept
	forced, changed, keeps := c.TranslatedHeading(".INT. KITCHEN", "en", "de", words)
	if forced != ".INNEN. KITCHEN" || !changed || keeps {
		t.Errorf("forced: %q %v %v", forced, changed, keeps)
	}
	// a word not in the map stays: the map is the choice, not the proposal
	if got, changed, kept := c.TranslatedHeading("EST. CITY", "en", "nl", nil); got != ".EST. CITY" || !changed || !kept {
		t.Errorf("EST. nil words: %q %v %v", got, changed, kept)
	}
	if got, changed, _ := c.TranslatedHeading("She cooks.", "en", "de", words); got != "She cooks." || changed {
		t.Errorf("action: %q %v", got, changed)
	}
}

func TestActionLine(t *testing.T) {
	c := DefaultConf()
	if got := c.ActionLine("INNEN. bleibt sie.", "en", "de"); got != "!INNEN. bleibt sie." {
		t.Errorf("to de: %q", got)
	}
	if got := c.ActionLine("!INNEN. bleibt sie.", "de", "en"); got != "INNEN. bleibt sie." {
		t.Errorf("to en: %q", got)
	}
	if got := c.ActionLine("!Just so.", "de", "en"); got != "!Just so." {
		t.Errorf("own bang: %q", got)
	}
}
