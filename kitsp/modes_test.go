// SPDX-License-Identifier: MIT

package kitsp

import (
	"html"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/internal/formattest"
	"github.com/LaPingvino/lexington/lex"
)

var (
	cdataRe   = regexp.MustCompile(`(?s)<!\[CDATA\[(.*?)\]\]>`)
	commentRe = regexp.MustCompile(`comment="([^"]*)"`)
)

// TestNoMarkers: KIT has a place of its own for all of a script (its
// formats for emphasis, its splitter for dual dialogue, its title for a
// centred line, folders and descriptions for the outline, reviews for
// notes), so that it takes no mode (CleanDrops in Trelby, Celtx and
// OSF): what it is written has no Fountain markers, KIT's own projects
// and the synthetic scripts alike.
func TestNoMarkers(t *testing.T) {
	scripts := map[string]lex.Screenplay{}
	for name, src := range formattest.Inputs(t) {
		scripts[name] = formattest.Read(src)
	}
	files, err := filepath.Glob("testdata/real-kit/*.kitsp")
	if err != nil || len(files) == 0 {
		t.Fatalf("no KIT projects: %v", err)
	}
	for _, f := range files {
		scripts[filepath.Base(f)] = realKIT(t, strings.TrimSuffix(filepath.Base(f), ".kitsp"))
	}
	for name, s := range scripts {
		_, paras := lex.Paragraphs(s)
		xml := ScenarioXML(paras)
		var texts []string
		for _, m := range cdataRe.FindAllStringSubmatch(xml, -1) {
			texts = append(texts, html.UnescapeString(m[1]))
		}
		for _, m := range commentRe.FindAllStringSubmatch(xml, -1) {
			texts = append(texts, html.UnescapeString(html.UnescapeString(m[1])))
		}
		formattest.NoMarkers(t, name, texts, true)
	}
}
