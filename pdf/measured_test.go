package pdf_test

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/lexington/cli"
	"github.com/LaPingvino/lexington/fountain"
)

// The papers and the format the tests print in.
const (
	paperLetter, paperA4, paperA5 = "letter", "a4", "a5"
	formatPDF                     = "pdf"
)

// styledScript is an invented script with emphasis everywhere: action,
// speeches and dual dialogue's columns, runs of italics, bold and
// underline across many lines.
func styledScript(seed int64) string {
	r := rand.New(rand.NewSource(seed))
	marks := []string{"*", "**", "_"}
	styled := func(n int) string {
		var b []string
		for range n {
			s := sentences[r.Intn(len(sentences))]
			if r.Intn(2) == 0 {
				m := marks[r.Intn(len(marks))]
				s = m + strings.TrimSuffix(s, ".") + m + "."
			}
			b = append(b, s)
		}
		return strings.Join(b, " ")
	}
	var b strings.Builder
	for scene := range 12 {
		fmt.Fprintf(&b, "INT. KITCHEN %d - DAY\n\n%s\n\n", scene+1, styled(2+r.Intn(5)))
		fmt.Fprintf(&b, "ANNA\n%s\n\n", styled(1+r.Intn(8)))
		n := 1 + r.Intn(4)
		if r.Intn(4) == 0 {
			n = 20 + r.Intn(20)
		}
		var left, right []string
		for range n {
			left, right = append(left, styled(1+r.Intn(3))), append(right, styled(1+r.Intn(3)))
		}
		fmt.Fprintf(&b, "IVO\n%s\n\nPIM ^\n%s\n\n", strings.Join(left, "\n"), strings.Join(right, "\n"))
	}
	return b.String()
}

// Styled text prints line by line as it is counted: the PDF's lines on
// each page are as many as Lines has there, and Lines never puts two
// lines on one row (a column's and the row across both, or two of one
// column).
func TestStyledTextPrintsAsCounted(t *testing.T) {
	for seed := int64(1); seed <= 3; seed++ {
		s := fountain.Parse(nil, strings.NewReader(styledScript(seed)))
		settings := []cli.Options{{Page: paperLetter}, {Page: paperA5, DualNames: true},
			{Page: paperA4, Elements: "continuite"}}
		for _, o := range settings {
			o.ConfigFile = filepath.Join(t.TempDir(), "none.toml")
			name := fmt.Sprintf("seed %d, %s %s", seed, o.Page, o.Elements)
			lines, err := cli.Lines(context.Background(), s, o)
			if err != nil {
				t.Fatal(err)
			}
			rows := map[int]map[int]bool{} // page: rows with text
			type at struct{ page, row, column int }
			used := map[at]bool{}
			page := 1
			for _, l := range lines {
				if l.PageBreak {
					page++
					continue
				}
				if strings.TrimSpace(l.Text()) == "" {
					continue
				}
				if rows[page] == nil {
					rows[page] = map[int]bool{}
				}
				rows[page][l.Row] = true
				for _, c := range []int{l.Column, 0} {
					if c == 0 && l.Column != 0 {
						if used[at{page, l.Row, 0}] {
							t.Errorf("%s: page %d row %d: %q on a row across both columns", name, page, l.Row, l.Text())
						}
						continue
					}
					if used[at{page, l.Row, c}] {
						t.Errorf("%s: page %d row %d: %q on a row taken", name, page, l.Row, l.Text())
					}
				}
				used[at{page, l.Row, l.Column}] = true
				if l.Column != 0 && used[at{page, l.Row, 0}] {
					t.Errorf("%s: page %d row %d: %q beside a row across both columns", name, page, l.Row, l.Text())
				}
			}
			var d canvas.Drawing
			w := o
			w.To, w.Output, w.Record = formatPDF, filepath.Join(t.TempDir(), "t.pdf"), &d
			if err := cli.Write(context.Background(), s, w); err != nil {
				t.Fatal(err)
			}
			for n, p := range d.Pages {
				ys := map[int]bool{}
				for _, m := range p.Marks {
					tx, ok := m.(canvas.Text)
					if w := strings.TrimSpace(tx.Text); ok && w != "" && !pageNumber.MatchString(w) {
						ys[int(math.Round(tx.Y))] = true
					}
				}
				if len(ys) != len(rows[n+1]) {
					t.Errorf("%s: page %d prints %d lines, Lines counts %d", name, n+1, len(ys), len(rows[n+1]))
				}
			}
		}
	}
}
