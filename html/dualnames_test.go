package html

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// cues are the HTML's speakers' names, in order.
func cues(t *testing.T, w *HTMLWriter, script string) []string {
	t.Helper()
	var buf bytes.Buffer
	s := fountain.Parse(rules.DefaultConf().Scenes("en"), strings.NewReader(script))
	if err := w.Write(&buf, s); err != nil {
		t.Fatal(err)
	}
	var out []string
	speaker := regexp.MustCompile(`<div class="speaker"[^>]*>([^<]*)</div>`)
	for _, m := range speaker.FindAllStringSubmatch(buf.String(), -1) {
		out = append(out, m[1])
	}
	return out
}

// With DualNames, the HTML prints the name of dual dialogue whose sides
// have the same name once, before the columns, as the PDF does; without
// it, and for two names, each side its own.
func TestHTMLDualNames(t *testing.T) {
	const same = "INT. ROOM - DAY\n\nBIZIMA\nSaluton.\n\nBIZIMA ^\nHello.\n"
	const two = "INT. ROOM - DAY\n\nANNA\nHi.\n\nTOM ^\nHello.\n"
	once := &HTMLWriter{Dual: lex.DualOptions{Names: true}}
	if got := cues(t, once, same); len(got) != 1 || got[0] != "BIZIMA" {
		t.Errorf("DualNames: names %q, want BIZIMA once", got)
	}
	if got := cues(t, &HTMLWriter{}, same); len(got) != 2 {
		t.Errorf("without DualNames: names %q, want both", got)
	}
	if got := cues(t, once, two); len(got) != 2 {
		t.Errorf("two names: %q, want both", got)
	}
	var buf bytes.Buffer
	script := "MARIE (English)\nHello.\n\nMARIE (Esperanto) ^\nSaluton.\n"
	if err := once.Write(&buf, fountain.Parse(rules.DefaultConf().Scenes("en"), strings.NewReader(script))); err != nil {
		t.Fatal(err)
	}
	table := buf.String()[strings.Index(buf.String(), `<table class="dual-dialogue">`):]
	labels := regexp.MustCompile(`<td>\s*<div class="parenthetical"[^>]*>\(English\)</div>.*</td><td>` +
		`\s*<div class="parenthetical"[^>]*>\(Esperanto\)</div>`)
	if !labels.MatchString(table) {
		t.Errorf("labels not over their columns: %s", table)
	}
}

// With ParenMerge, a parenthetical both sides have in the middle prints
// once between the columns, as in the PDF.
func TestHTMLParenMerge(t *testing.T) {
	const script = "INT. ROOM - DAY\n\nANNA\nHi.\n(beat)\nBye.\n\nTOM ^\nHello.\n(beat)\nCiao.\n\nThey part.\n"
	for _, c := range []struct {
		merge lex.ParenMerge
		n     int
	}{{lex.ParenMergeNever, 2}, {lex.ParenMergeAlways, 1}} {
		var buf bytes.Buffer
		w := &HTMLWriter{Dual: lex.DualOptions{ParenMerge: c.merge}}
		if err := w.Write(&buf, fountain.Parse(rules.DefaultConf().Scenes("en"), strings.NewReader(script))); err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(buf.String(), "(beat)"); n != c.n {
			t.Errorf("%s: (beat) %d times, want %d", c.merge, n, c.n)
		}
	}
}
