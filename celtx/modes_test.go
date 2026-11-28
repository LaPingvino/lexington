// SPDX-License-Identifier: MIT

package celtx

import (
	"bytes"
	"html"
	"regexp"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/internal/formattest"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/writer"
)

var (
	paraRe = regexp.MustCompile(`(?s)<p[^>]*>(.*?)</p>`)
	noteRe = regexp.MustCompile(`text="([^"]*)" class="note"`)
	tagRe  = regexp.MustCompile(`<[^>]*>`)
)

// htmlTexts are the script's paragraphs' lines and its notes, as Celtx
// shows them.
func htmlTexts(script []byte) []string {
	var out []string
	for _, m := range paraRe.FindAllStringSubmatch(string(script), -1) {
		for _, n := range noteRe.FindAllStringSubmatch(m[1], -1) {
			out = append(out, html.UnescapeString(n[1]))
		}
		for _, l := range strings.Split(strings.ReplaceAll(m[1], "<br>", "\n"), "\n") {
			if l = strings.TrimSpace(html.UnescapeString(tagRe.ReplaceAllString(l, ""))); l != "" {
				out = append(out, l)
			}
		}
	}
	return out
}

func scriptHTML(w *CeltxWriter, s lex.Screenplay) []byte { return newProjectWriter(w, s).script(s) }

// TestModes: roundtrip loses nothing (Celtx's own projects, and what a
// project holds of the synthetic scripts, written and read back), with
// Fountain's markers for what Celtx has no place for; clean has none of
// them, and reads back without dual dialogue, lyrics, centring or
// sections (a scene's synopsis is its index card, Celtx's own).
func TestModes(t *testing.T) {
	scripts := map[string]lex.Screenplay{}
	for name, src := range formattest.Inputs(t) {
		scripts[name] = formattest.Read(src)
	}
	for _, name := range []string{chameleon, biscuits} {
		s, err := Parse(bytes.NewReader(realProject(t, name)))
		if err != nil {
			t.Fatal(err)
		}
		scripts[name] = s
	}
	for name, s := range scripts {
		t.Run(name, func(t *testing.T) {
			// what Celtx holds of it (a real project's all), written
			// again, comes back the same
			again := s
			if name != chameleon && name != biscuits {
				var err error
				if again, err = Parse(bytes.NewReader(write(t, &CeltxWriter{}, s))); err != nil {
					t.Fatal(err)
				}
			}
			again = formattest.Read(fountainOf(t, again))
			back, err := Parse(bytes.NewReader(write(t, &CeltxWriter{Mode: writer.Roundtrip}, again)))
			if err != nil {
				t.Fatal(err)
			}
			formattest.Same(t, "roundtrip", strings.Split(fountainOf(t, again), "\n"), strings.Split(fountainOf(t, back), "\n"))
			formattest.NoMarkers(t, "clean", htmlTexts(scriptHTML(&CeltxWriter{Mode: writer.Clean}, s)), true)
			clean, err := Parse(bytes.NewReader(write(t, &CeltxWriter{Mode: writer.Clean}, s)))
			if err != nil {
				t.Fatal(err)
			}
			for _, l := range clean {
				switch l.Type {
				case lex.TypeDualOpen, lex.TypeLyrics, lex.TypeCenter, lex.TypeSection:
					t.Errorf("clean: %s %q", l.Type, l.Contents)
				}
			}
		})
	}
	s := formattest.Read(formattest.Script)
	if !formattest.HasMarkers(htmlTexts(scriptHTML(&CeltxWriter{}, s)), true) {
		t.Error("roundtrip: no markers in the synthetic script")
	}
}
