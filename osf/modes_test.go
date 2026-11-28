// SPDX-License-Identifier: MIT

package osf

import (
	"html"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/internal/formattest"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/writer"
)

var (
	paraRe = regexp.MustCompile(`(?s)<para\b([^>]*)>(.*?)</para>`)
	noteRe = regexp.MustCompile(`note="([^"]*)"`)
	textRe = regexp.MustCompile(`<text[^>]*>([^<]*)</text>`)
)

// docTexts are a document's paragraphs' texts and their notes' lines,
// as Fade In shows them.
func docTexts(doc []byte) []string {
	var out []string
	for _, m := range paraRe.FindAllStringSubmatch(string(doc), -1) {
		if n := noteRe.FindStringSubmatch(m[1]); n != nil {
			out = append(out, strings.Split(html.UnescapeString(n[1]), "\n")...)
		}
		var text strings.Builder
		for _, r := range textRe.FindAllStringSubmatch(m[2], -1) {
			text.WriteString(html.UnescapeString(r[1]))
		}
		out = append(out, text.String())
	}
	return out
}

// TestModes: roundtrip keeps the outline as Fountain's markers in the
// notes, which read back as it was; clean has the notes' text alone,
// and no markers anywhere (the synthetic scripts and Fade In 5's file).
func TestModes(t *testing.T) {
	scripts := map[string]lex.Screenplay{}
	for name, src := range formattest.Inputs(t) {
		scripts[name] = formattest.Read(src)
	}
	data, err := os.ReadFile("testdata/fadein5.fadein")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := FadeInDocument(data)
	if err != nil {
		t.Fatal(err)
	}
	scripts["fadein5"] = parse(t, string(doc))
	for name, s := range scripts {
		t.Run(name, func(t *testing.T) {
			round := (&OSFWriter{Mode: writer.Roundtrip}).Document(s)
			if string(round) != string((&OSFWriter{}).Document(s)) {
				t.Error("roundtrip is not the default")
			}
			again := parse(t, string(round))
			formattest.Same(t, "roundtrip", formattest.Rows(again, nil),
				formattest.Rows(parse(t, string((&OSFWriter{Mode: writer.Roundtrip}).Document(again))), nil))
			clean := (&OSFWriter{Mode: writer.Clean}).Document(s)
			formattest.NoMarkers(t, "clean", docTexts(clean), true)
			for _, l := range parse(t, string(clean)) {
				if l.Type == lex.TypeSection {
					t.Errorf("clean: a section %q", l.Contents)
				}
			}
		})
	}
	s := formattest.Read(formattest.Script)
	if !formattest.HasMarkers(docTexts((&OSFWriter{}).Document(s)), true) {
		t.Error("roundtrip: no markers in the synthetic script")
	}
	clean := parse(t, string((&OSFWriter{Mode: writer.Clean}).Document(s)))
	if got := strings.Join(formattest.Rows(clean, nil), "\n"); !strings.Contains(got,
		"note: [[Act One\nThe opening.]]\nscene: INT. HALL - DAY #1#") {
		t.Errorf("clean: the outline is not plain notes:\n%s", got)
	}
}
