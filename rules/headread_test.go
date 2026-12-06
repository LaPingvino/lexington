package rules

import (
	"maps"
	"testing"

	"github.com/LaPingvino/lexington/lex"
)

// A heading's slots, as typed: Fountain's by its scene word (a forced
// one without), Chinese, Korean and Japanese by their patterns and
// words; the number and notes at its end no slot's but the number its
// n; a line that reads as no heading has none.
func TestHeadingSlots(t *testing.T) {
	c := DefaultConf()
	for _, tc := range []struct {
		lang, line string
		want       map[string]string
	}{
		{"en", "INT. KITCHEN - DAY", map[string]string{"io": "INT.", "place": "KITCHEN", "time": "DAY"}},
		{"en", "int. kitchen  -  day", map[string]string{"io": "int.", "place": "kitchen", "time": "day"}},
		{"en", "INT./EXT. CAR - NIGHT #4#", map[string]string{"io": "INT./EXT.", "place": "CAR", "time": "NIGHT", "n": "4"}},
		{"en", "EXT. YARD - DAY #3A# [[Blue]]", map[string]string{"io": "EXT.", "place": "YARD", "time": "DAY", "n": "3A"}},
		{"en", "EXT. FIELD - DAY [[one]] [[two]]", map[string]string{"io": "EXT.", "place": "FIELD", "time": "DAY"}},
		{"en", "INT. HALL - LATER - CONTINUOUS",
			map[string]string{"io": "INT.", "place": "HALL - LATER", "time": "CONTINUOUS"}},
		{"en", "INT. ATTIC #7#", map[string]string{"io": "INT.", "place": "ATTIC", "n": "7"}},
		{"en", ".THE ROOF - NIGHT", map[string]string{"place": "THE ROOF", "time": "NIGHT"}},
		{"en", ".ROOFTOP", map[string]string{"place": "ROOFTOP"}},
		{"zh", "场景12 小区楼下 日 外", map[string]string{"n": "12", "place": "小区楼下", "time": "日", "io": "外"}},
		{"zh", "场景A11  小区楼下  日  外", map[string]string{"n": "A11", "place": "小区楼下", "time": "日", "io": "外"}},
		{"zh", "内景 厨房 - 夜", map[string]string{"io": "内景", "place": "厨房", "time": "夜"}},
		{"ko", "S#14. 지훈의 집 거실 (밤)", map[string]string{"n": "14", "place": "지훈의 집 거실", "time": "밤"}},
		{"ko", "S#14. 거실 (밤) [[rain]]", map[string]string{"n": "14", "place": "거실", "time": "밤"}},
		{"ja", "○駅（朝）", map[string]string{"io": "○", "place": "駅", "time": "朝"}},
		{"ja", "○警察署・外観（夜） #5#", map[string]string{"io": "○", "place": "警察署・外観", "time": "夜", "n": "5"}},
	} {
		got, ok := c.Language(tc.lang).HeadingSlots(tc.line)
		if !ok || !maps.Equal(got, tc.want) {
			t.Errorf("%s %q: %v %v; want %v", tc.lang, tc.line, got, ok, tc.want)
		}
	}
	for _, tc := range []struct{ lang, line string }{
		{"en", "She opens the door."},
		{"en", "THE ROOF - NIGHT"},
		{"en", "INTERIOR KITCHEN - DAY"},
		{"en", "..AND THEN - NIGHT"},
		{"zh", "他走进厨房。"},
		{"ko", "지훈이 문을 연다."},
		{"ja", "駅（朝）"},
	} {
		if got, ok := c.Language(tc.lang).HeadingSlots(tc.line); ok {
			t.Errorf("%s %q read as a heading: %v", tc.lang, tc.line, got)
		}
	}
}

// A heading's words read by slots give its text back as typed.
func TestHeadingWordsRoundTrip(t *testing.T) {
	c := DefaultConf()
	for _, tc := range []struct{ lang, line string }{
		{"en", "INT.   WIDE   HALL   -   DUSK"},
		{"en", "int. kitchen - day"},
		{"zh", "场景12  小区楼下  日  外"},
		{"ko", "S#14. 거실 (밤)"},
		{"ja", "○駅（朝）"},
	} {
		h := c.Language(tc.lang).readHeading(tc.line, false)
		if got := FillParts(h.words, h.values); got != tc.line {
			t.Errorf("%s %q: %q (%v)", tc.lang, tc.line, got, h.words)
		}
	}
}

// Any heading slot with a format that Joins goes aside on the heading's
// line, by the one path the time takes: its io as well as its time.
func TestSlotsAside(t *testing.T) {
	set := Set{"io": {Join: JoinAfter, Caps: true}, "time": {Join: JoinRight}}
	got := set.Arrange(lex.Screenplay{{Type: lex.TypeScene, Contents: "int. house - night #3#"}})
	if len(got) != 1 || got[0].Contents != "house #3#" {
		t.Fatalf("Arrange: %+v", got)
	}
	j := got[0].Joined()
	if len(j) != 2 || j[0].Type != "io" || j[0].Contents != "INT." || j[1].Type != "time" || j[1].Contents != "night" {
		t.Errorf("joined: %+v", j)
	}
	if set.JoinsTo("io") != KeyScene.String() || set.joining() {
		t.Error("a heading's part joins its heading, and only it")
	}
	// the time after any dash the reader reads (SplitTime split at " - "
	// alone before it was a call to the reader)
	if rest, time, ok := SplitTime("INT. HOUSE – NIGHT"); !ok || rest != "INT. HOUSE" || time != "NIGHT" {
		t.Errorf("SplitTime at an en dash: %q %q", rest, time)
	}
	// nothing but the time: nothing goes aside
	if rest, time, ok := SplitTime("- NIGHT"); ok {
		t.Errorf("SplitTime of a heading with nothing but a time: %q %q", rest, time)
	}
}
