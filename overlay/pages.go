// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package overlay

import (
	"strings"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/pdfin"
)

// PagesOf are a PDF's pages as Lexington read them (pdfin.ReadPages: the
// screenplay and each page's facts), each with its text as the script's,
// written by write (the title page left out). A page that starts inside
// a speech has its cue written with it, from the page before.
func PagesOf(sp lex.Screenplay, pages []pdfin.PrintedPage, write func(lex.Screenplay) (string, error)) ([]Page, error) {
	var out []Page
	for k, p := range pages {
		if p.Title {
			continue
		}
		from, to := min(p.From, len(sp)), min(p.To, len(sp))
		from = speechStart(sp, from, to)
		pg := Page{Label: p.Label, Set: p.Set.Name, Omitted: p.Omitted}
		pg.JoinedBefore = k > 0 && !pages[k-1].Title && pages[k-1].To > p.From && p.From < p.To
		pg.JoinedAfter = k+1 < len(pages) && pages[k+1].From < p.To && pages[k+1].From < pages[k+1].To
		if from < to {
			text, err := write(sp[from:to])
			if err != nil {
				return nil, err
			}
			pg.Text = strings.Trim(text, "\n")
			pg.Marked = marksOnText(sp[from:to], p.Marked, from, pg.Text)
		}
		out = append(out, pg)
	}
	return out, nil
}

// speechStart moves a page's first row back to its speech's cue when the
// page starts inside a speech.
func speechStart(sp lex.Screenplay, from, to int) int {
	for from > 0 && from < to && speechPart(sp[from].Type) && speechPart(sp[from-1].Type) {
		from--
	}
	if from > 0 && from < to && speechPart(sp[from].Type) && sp[from-1].Type == lex.TypeSpeaker {
		from--
	}
	return from
}

func speechPart(t lex.ElementType) bool {
	return t == lex.TypeDialog || t == lex.TypeParen
}

// marksOnText are the marked rows (by their index in the screenplay,
// rows from at) as lines of the text written from rows: each row found
// in the next lines that hold its words.
func marksOnText(rows lex.Screenplay, marked []int, at int, text string) []int {
	is := map[int]bool{}
	for _, r := range marked {
		is[r-at] = true
	}
	lines := strings.Split(text, "\n")
	var out []int
	k := 0
	for r, row := range rows {
		key := strings.ToUpper(strings.TrimSpace(lex.StripNotes(row.Contents)))
		if key == "" || row.Type == lex.TypeBoneyard {
			continue
		}
		for l := k; l < len(lines) && l < k+40; l++ {
			if strings.Contains(strings.ToUpper(lines[l]), key) {
				if is[r] {
					out = append(out, l)
				}
				k = l + 1
				break
			}
		}
	}
	return out
}
