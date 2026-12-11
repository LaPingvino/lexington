package timing

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestSubtitlesFromScript(t *testing.T) {
	res := Align(scriptFile(t, false), readFile(t, "film.srt"))
	subs, problems := res.Subtitles(SubtitleOptions{})
	var b bytes.Buffer
	if err := WriteSRT(&b, subs); err != nil {
		t.Fatal(err)
	}
	srt := b.String()
	for _, want := range []string{
		"5\n00:00:08,600 --> 00:00:11,000\nThe harbour master closed the port at six.\n", // the script's words
		"6\n00:00:11,500 --> 00:00:12,400\n- Are you sure?\n- Yes.\n",                    // two speakers
		"11\n00:00:27,500 --> 00:00:28,500\nHold the rail.\n",                            // added: the cut's
	} {
		if !strings.Contains(srt, want) {
			t.Errorf("no %q in\n%s", want, srt)
		}
	}
	b.Reset()
	if err := WriteVTT(&b, subs); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "<v ANNA>Are you sure?\n<v TOM>Yes.\n") {
		t.Errorf("vtt:\n%s", b.String())
	}
	// 26 characters in 1.5 s, 42 in 2.4 s, 17 in 0.9 s: over 17 a second
	if len(problems) != 3 || problems[0].Cue != 1 || problems[1].Cue != 5 || problems[2].Cue != 6 ||
		problems[1].Kind != "speed" {
		t.Errorf("problems: %v", problems)
	}
	_, problems = res.Subtitles(SubtitleOptions{MaxLine: 25, MaxCPS: 30})
	if len(problems) != 0 {
		t.Errorf("problems at 25/30: %v", problems)
	}
	_, problems = res.Subtitles(SubtitleOptions{MaxLine: 10, MaxCPS: 30})
	if len(problems) == 0 || problems[0].Kind != "lines" && problems[0].Kind != "length" {
		t.Errorf("problems at 10: %v", problems)
	}
}

func TestSubtitleTranslation(t *testing.T) {
	sc := script(t,
		"INT. A - DAY\n\nPIERRE\nBonjour, mes amis. Comment allez-vous?\n\nPIERRE (SUBTITLE) ^\nHello, my friends. "+
			"How are you?\n\nANNA\nVery well.\n", false)
	es := []Entry{
		{Start: time.Second, End: 2 * time.Second, Text: "Bonjour, mes amis."},
		{Start: 2 * time.Second, End: 4 * time.Second, Text: "Comment allez-vous?"},
		{Start: 5 * time.Second, End: 6 * time.Second, Text: "Very well."},
	}
	res := Align(sc, es)
	if len(res.Cut) != 0 { // the translation is said with its speech: not cut
		t.Errorf("cut %v", res.Cut)
	}
	subs, _ := res.Subtitles(SubtitleOptions{})
	if len(subs) != 2 || subs[0].Text != "Hello, my friends. How are you?" || subs[0].End != 4*time.Second ||
		subs[1].Text != "Very well." {
		t.Errorf("%+v", subs)
	}
}

func TestBreak(t *testing.T) {
	if got := Break("The harbour master closed the port at six and went home to bed.",
		42); got != "The harbour master closed the\nport at six and went home to bed." {
		t.Errorf("%q", got)
	}
	if got := Break("Short.", 42); got != "Short." {
		t.Errorf("%q", got)
	}
	if got := Break("a supercalifragilistic b", 10); got != "a\nsupercalifragilistic\nb" {
		t.Errorf("%q", got)
	}
}
