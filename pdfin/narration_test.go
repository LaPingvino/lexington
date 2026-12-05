package pdfin

import (
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
)

func italic(r run) run { r.Italic = true; return r }

// narratedPages are a narrated typescript's pages (invented lines), as a
// scan's text layer has them: headings numbered with a word at the
// margin, the action there (a shot described in brackets), the names in
// bold at the speech's indent 1" in, a parenthetical on the name's line
// (one wrapped onto the next line), the narrator's paragraphs in quotes
// and italics at that indent with no name over them, a list going on
// after a blank line, a name at a page's foot with its speech on the
// next page; the even pages 0.4" left of the odd ones.
func narratedPages() [][]line {
	const step = 0.175
	var pages [][]line
	for p := 1; p <= 8; p++ {
		off := 0.0
		if p%2 == 0 {
			off = -0.4
		}
		y := 1.0
		var ls []line
		add := func(r run) {
			r.X += off
			r.End += off
			ls = append(ls, line{Page: p, Y: y, Runs: []run{r}, scanned: true})
			y += step
		}
		gap := func() { y += step }
		place := []string{"The lighthouse", "The harbour", "The keeper's room", "The beach"}[p/2]
		add(at(1.1, "Scene "+string(rune('0'+p))+" - int. day - "+place))
		gap()
		add(bold(at(2.1, "VOICE OVER")))
		add(italic(at(2.1, `"On the first of May, the keeper of the light counted`)))
		add(italic(at(2.1, `the gulls on the rail for the third time that day."`)))
		gap()
		add(at(1.1, "(A gull lands on the rail and looks at the lamp.)"))
		gap()
		add(italic(at(2.1, `"The keeper likes:`)))
		gap()
		add(italic(at(2.1, "-Polishing the brass of the big lamp")))
		add(italic(at(2.1, "-Counting the ships that go past")))
		gap()
		add(at(1.1, "The keeper climbs the stairs, a lantern in his hand. He"))
		add(at(1.1, "stops on the landing to get his breath back."))
		gap()
		add(bold(at(2.1, "KEEPER")))
		add(at(2.1, "Not one ship today. Not a single one."))
		gap()
		add(bold(at(2.1, "MARTA")))
		add(at(2.1, "They'll come with the tide, you'll see."))
		gap()
		add(bold(at(2.1, "KEEPER (looking out to sea, his hand over his")))
		add(at(2.1, "eyes)"))
		add(at(2.1, "The tide came in an hour ago."))
		gap()
		add(at(1.1, "Marta shrugs and goes back down."))
		gap()
		add(bold(at(2.1, "MARTA (from the stairs)")))
		pages = append(pages, ls)
		// her speech at the next page's top
		y = 1.0
		ls = nil
		p++
		off = -0.4
		add(at(2.1, []string{"Then it'll come in again tonight.", "Then wait for the next one.",
			"Then go to bed, and let it come.", "Then tomorrow, maybe."}[(p-1)/2]))
		gap()
		add(at(1.1, "The keeper smiles."))
		gap()
		add(italic(at(2.1, `"He did not say that the tide had brought no ship for`)))
		add(italic(at(2.1, `a week."`)))
		gap()
		add(at(1.1, "(The lamp turns over the empty sea.)"))
		for k := 0; k < 4; k++ {
			gap()
			add(bold(at(2.1, "MARTA")))
			add(at(2.1, "Come and eat, it's getting cold."))
			gap()
			add(bold(at(2.1, "KEEPER")))
			add(at(2.1, "In a minute."))
		}
		pages = append(pages, ls)
	}
	return pages
}

// A narrated typescript is read as a script: the narrator's paragraphs
// as the voice-over's speech, a list after a blank line going on with
// it, names at the speech's indent with their parentheticals (one going
// on on the next line), a name at a page's foot over its speech on the
// next page, the shots in brackets as action; both pages of a sheet
// alike, though they stand 0.4" apart.
func TestNarratedLayout(t *testing.T) {
	s := classified(narratedPages(), 8.6, scenePrefix, nil)
	got := kinds(s)
	for _, want := range []string{
		"scene: INT. DAY - THE HARBOUR #3#\nspeaker: VOICE OVER\ndialog: \"On the first of May, the keeper of the light counted the gulls on the rail for the third time that day.\"\n" +
			"action: (A gull lands on the rail and looks at the lamp.)\n" +
			"speaker: VOICE OVER\ndialog: \"The keeper likes:\ndialog: -Polishing the brass of the big lamp\ndialog: -Counting the ships that go past\n" +
			"action: The keeper climbs the stairs, a lantern in his hand. He stops on the landing to get his breath back.\n" +
			"speaker: KEEPER\ndialog: Not one ship today. Not a single one.\n" +
			"speaker: MARTA\ndialog: They'll come with the tide, you'll see.\n" +
			"speaker: KEEPER\nparen: (looking out to sea, his hand over his eyes)\ndialog: The tide came in an hour ago.\n" +
			"action: Marta shrugs and goes back down.\n" +
			"speaker: MARTA\nparen: (from the stairs)\ndialog: Then wait for the next one.\n" +
			"action: The keeper smiles.\n" +
			"speaker: VOICE OVER\ndialog: \"He did not say that the tide had brought no ship for a week.\"\n" +
			"action: (The lamp turns over the empty sea.)\n" +
			"speaker: MARTA\ndialog: Come and eat, it's getting cold.\nspeaker: KEEPER\ndialog: In a minute.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no\n%s\nin:\n%s", want, got)
		}
	}
	if strings.Contains(got, "center:") {
		t.Errorf("a line read as centred:\n%s", got)
	}
	// (each page alike: as many speeches on the odd pages as the even)
	if n := strings.Count(got, "speaker: VOICE OVER"); n != 12 {
		t.Errorf("%d speeches of the narrator, want 12:\n%s", n, got)
	}
	// (a blank line between a speech and the action under it: as Fountain,
	// the speech would go on into it)
	for i, l := range s {
		if i > 0 && l.Type == lex.TypeAction && (s[i-1].Type == lex.TypeDialog || s[i-1].Type == lex.TypeParen) {
			t.Errorf("no blank line between the speech and %q", l.Contents)
		}
	}
}

// A screenplay whose names stand where a screenplay's do, with a voice
// over or two, is not a narrated one.
func TestNoNarration(t *testing.T) {
	var ls []line
	y := 1.0
	for i := range 60 {
		p := 1 + i/15
		ls = append(ls, ln(p, y, at(3.7, "ANNA (V.O.)")), ln(p, y+1.0/6, at(2.5, "Words of the speech, said.")),
			ln(p, y+3.0/6, at(1.5, "She looks at the sea.")), ln(p, y+5.0/6, at(2.5, `"A letter read out," she says.`)))
		y += 7.0 / 6
		if i%15 == 14 {
			y = 1.0
		}
	}
	if n := narrationOf(ls, 1.5, 1.0/6); n.on() {
		t.Errorf("a screenplay read as narrated: %+v", n)
	}
}

// OCR misreads an underlined heading numbered with a word: the number's
// letters for digits, a dot after the word, a tilde for the dash; a line
// of speech or action that starts with "Scene" is no heading.
func TestOCRSceneWord(t *testing.T) {
	for in, want := range map[string]string{
		"Scene. 54 - ext. day - The harbour": "EXT. DAY - THE HARBOUR #54#",
		"Scens 105 - int. day - The attic":   "INT. DAY - THE ATTIC #105#",
		"Scene 58 ~ int. day - The beach":    "INT. DAY - THE BEACH #58#",
		"Scene B2 - ext. evening - A garden": "EXT. EVENING - A GARDEN #82#",
		"Scene %1 =~ int. night - A station": "INT. NIGHT - A STATION #91#",
		"Scene 30 int. & ext. day":           "INT. & EXT. DAY #30#",
		"Scene 12A - int. day - A room":      "INT. DAY - A ROOM #12A#",
		"Scene 12B - int. day - A room":      "INT. DAY - A ROOM #12B#",
		"Scene B - ext. day - A road":        "EXT. DAY - A ROAD #8#",
		"Scene two of the play begins.":      "",
		"Scene 3 was cut from the film.":     "",
	} {
		if got := ocrSceneWord(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// A character's voice-over speaks for the narrator in her own scene only;
// in the next, a quoted paragraph is the script's narrator's.
func TestLastNarrator(t *testing.T) {
	n := narration{speech: 1, first: "VOICE OVER"}
	out := lex.Screenplay{
		{Type: lex.TypeScene, Contents: "INT. A ROOM #1#"},
		{Type: lex.TypeSpeaker, Contents: "VOICE OVER - MARTA"},
		{Type: lex.TypeDialog, Contents: "\"I counted them twice.\""},
	}
	if got := n.lastNarrator(out); got != "VOICE OVER - MARTA" {
		t.Errorf("in her scene: %q", got)
	}
	out = append(out, lex.Line{Type: lex.TypeScene, Contents: "EXT. A ROAD #2#"})
	if got := n.lastNarrator(out); got != "VOICE OVER" {
		t.Errorf("in the next scene: %q", got)
	}
}

// A list's items with the dash glued to the word, after a line that is
// none, keep their lines; a heading's piece starting with a glued dash
// after an item with a spaced one goes on its line.
func TestGluedListItems(t *testing.T) {
	const step = 1.0 / 6
	var page []line
	y := 1.0
	add := func(x float64, text string) { page = append(page, ln(1, y, at(x, text))); y += step }
	add(1.5, "INT. A STUDIO - NIGHT")
	y += step
	for range 3 {
		add(1.5, "Somebody crosses the studio floor to the big board on the far wall")
		add(1.5, "and stops there, and looks up at it for a long time, and then turns")
		add(1.5, "away.")
		y += step
	}
	y += step
	add(1.5, "The board reads, in order:")
	add(1.5, "-A piece of toast.")
	add(1.5, "-Two men in hats.")
	got := kinds(classified([][]line{page}, 8.5, scenePrefix, nil))
	if !strings.Contains(got, "action: The board reads, in order:\naction: -A piece of toast.\naction: -Two men in hats.") {
		t.Errorf("the items joined:\n%s", got)
	}
}
