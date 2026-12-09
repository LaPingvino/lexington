package pdf_test

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/lexington/cli"
	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/layout"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/rules"
)

// sentences of an invented script.
var sentences = []string{
	"The kettle sings.", "Rain runs down the glass in long thin lines.", "Nobody answers.",
	"She folds the letter twice and puts it under the clock.", "A dog barks somewhere far off.",
	"He counts the coins again, slower this time, as if they could change.", "The lamp flickers.",
	"Outside the tram goes past and the whole room hums with it for a moment.",
}

func said(r *rand.Rand, n int) string {
	var b []string
	for range n {
		b = append(b, sentences[r.Intn(len(sentences))])
	}
	return strings.Join(b, " ")
}

// dualScript is an invented script heavy with dual dialogue: two names,
// a speech and its translation (NAME and NAME ^, SUBTITLE), opening
// parentheticals on one side or both, one in the middle of both, columns
// short and taller than a page, wherever they fall on the page.
func dualScript(seed int64) string {
	r := rand.New(rand.NewSource(seed))
	var b strings.Builder
	b.WriteString("Title: Two Kettles\nAuthor: Nobody\n\n")
	side := func(cue string, open []string, n, mid int) string {
		lines := []string{cue}
		lines = append(lines, open...)
		for i := range n {
			if i == mid && mid > 0 {
				lines = append(lines, "(beat)")
			}
			lines = append(lines, said(r, 1+r.Intn(3)))
		}
		return strings.Join(lines, "\n")
	}
	for scene := range 14 {
		fmt.Fprintf(&b, "INT. KITCHEN %d - DAY\n\n%s\n\n", scene+1, said(r, 1+r.Intn(6)))
		for range 1 + r.Intn(3) {
			if r.Intn(3) == 0 {
				fmt.Fprintf(&b, "ANNA\n%s\n\n", said(r, 2+r.Intn(10)))
				continue
			}
			n := 1 + r.Intn(5)
			if r.Intn(6) == 0 {
				n = 30 + r.Intn(30) // taller than a page
			}
			mid := 0
			if r.Intn(3) == 0 {
				mid = n / 2
			}
			var left, right string
			switch r.Intn(4) {
			case 0:
				left, right = side("IVO", nil, n, mid), side("PIM ^", nil, n, mid)
			case 1:
				left, right = side("NELA (V.O.)", []string{"(softly)"}, n, mid), side("NELA (V.O.) ^", []string{"(softly)"}, n, mid)
			case 2:
				left, right = side("NELA", []string{"(to Ivo)"}, n, mid), side("NELA ^", nil, n, mid)
			default:
				left, right = side("BRAM (English)", nil, n, mid), side("SUBTITLE ^", nil, n, mid)
			}
			fmt.Fprintf(&b, "%s\n\n%s\n\n", left, right)
		}
		b.WriteString("CUT TO:\n\n")
	}
	return b.String()
}

// joinedScript is an invented script whose speeches stand on their
// names' lines and whose transitions end the action's, long speeches
// among them, dual dialogue too.
func joinedScript(seed int64) string {
	r := rand.New(rand.NewSource(seed))
	var b strings.Builder
	for scene := range 10 {
		fmt.Fprintf(&b, "INT. ROOM %d - NIGHT\n\n%s\n\n", scene+1, said(r, 1+r.Intn(5)))
		for range 2 + r.Intn(3) {
			name := []string{"ANNA", "BRAM", "CAROL"}[r.Intn(3)]
			paren := ""
			if r.Intn(3) == 0 {
				paren = "(quietly)\n"
			}
			fmt.Fprintf(&b, "%s\n%s%s\n", name, paren, said(r, 1+r.Intn(18)))
			if r.Intn(3) == 0 { // a speech that goes on after a parenthetical
				fmt.Fprintf(&b, "(beat)\n%s\n", said(r, 1+r.Intn(12)))
			}
			b.WriteString("\n")
			if r.Intn(4) == 0 {
				n := 1 + r.Intn(4)
				if r.Intn(3) == 0 {
					n = 40 + r.Intn(20) // taller than a page
				}
				fmt.Fprintf(&b, "IVO\n(low)\n%s\n\nPIM ^\n%s\n\n", said(r, n), said(r, n))
			}
		}
		fmt.Fprintf(&b, "%s\n\nCUT TO:\n\n", said(r, 2+r.Intn(4)))
	}
	return b.String()
}

func parse(src string) lex.Screenplay {
	return fountain.Parse([]string{"INT", "EXT"}, strings.NewReader(src))
}

func withRules(base rules.Set, pagination string, f map[string]rules.Format) rules.Set {
	set := rules.Set{}
	for k, v := range base {
		set[k] = v
	}
	for k, v := range f {
		set[k] = v
	}
	if pagination != "" {
		set[rules.KeyPagination.String()] = rules.Format{Style: pagination}
	}
	return set
}

// words are the words on each page of the body: of the lines, and of
// the text the PDF drew below its top margin (no page numbers).
func pageWords(t *testing.T, w pdf.PDFWriter, s lex.Screenplay) (laid, drawn [][]string, lines []layout.Line) {
	t.Helper()
	lines = w.Lines(s)
	page := 0
	if s[0].Type == lex.TypeTitlePage {
		page = -1
	}
	laid = [][]string{nil}
	for _, l := range lines {
		switch {
		case l.PageBreak:
			page++
			if page > 0 {
				laid = append(laid, nil)
			}
		case page >= 0 && l.Block == "":
			laid[len(laid)-1] = append(laid[len(laid)-1], strings.Fields(l.Text())...)
		}
	}
	var d canvas.Drawing
	w.Record = &d
	if _, err := w.Render(s); err != nil {
		t.Fatal(err)
	}
	first := 0
	if s[0].Type == lex.TypeTitlePage {
		first = 1
	}
	for _, p := range d.Pages[first:] {
		var words []string
		for _, m := range p.Marks {
			if x, ok := m.(canvas.Text); ok && x.Y > 72 { // below the top margin
				words = append(words, strings.Fields(x.Text)...)
			}
		}
		drawn = append(drawn, words)
	}
	return laid, drawn, lines
}

// The lines laid out page by page are the PDF's pages: as many, the
// same words on each as the PDF drew there, no two lines of a column on
// one row and none below the page's foot, with every setting of dual
// dialogue and with rows joined on a line, in and out of its columns.
func TestLinesArePages(t *testing.T) {
	pdf.FixDate()
	radio := map[string]rules.Format{
		"speaker": {Left: 1.5, Right: 1, Postfix: ":"},
		"dialog":  {Left: 3, Right: 1, Join: rules.JoinIndent},
		"paren":   {Left: 3, Right: 1.5, Style: "i", Join: rules.JoinAfter},
		"trans":   {Left: 1.5, Right: 1, Align: "R", Join: rules.JoinRight},
	}
	type run struct {
		name   string
		script string
		w      pdf.PDFWriter
	}
	var runs []run
	for seed := int64(1); seed <= 3; seed++ {
		if testing.Short() && seed > 2 { // (each setting once, parentheticals at the side with seed 2)
			break
		}
		src := dualScript(seed)
		n := 0
		for _, names := range []bool{false, true} {
			for _, merge := range []lex.ParenMerge{lex.ParenMergeNever, lex.ParenMergeSpeaker, lex.ParenMergeAlways} {
				// each DualContd and pagination in turn
				contd := []lex.DualContd{lex.DualContdName, lex.DualContdLabels, lex.DualContdParens}[n%3]
				pg := []string{"", "keep+widows"}[n%2]
				n++
				name := fmt.Sprintf("dual %d names=%v merge=%s contd=%s pagination=%q", seed, names, merge, contd, pg)
				runs = append(runs, run{name, src, pdf.PDFWriter{Elements: withRules(rules.Default, pg, nil), DualNames: names,
					ParenMerge: merge, DualContd: contd, SideParen: seed == 2}})
			}
		}
		for _, pg := range []string{"", "keep+widows", "keep", "none"} {
			runs = append(runs, run{fmt.Sprintf("joined %d pagination=%q", seed, pg), joinedScript(seed),
				pdf.PDFWriter{Elements: withRules(rules.Default, pg, radio), DualNames: true}})
		}
		sitcom, _ := rules.GetPreset("sitcom") // double-spaced speeches
		runs = append(runs, run{fmt.Sprintf("sitcom %d", seed), joinedScript(seed), pdf.PDFWriter{Elements: sitcom.Elements}})
	}
	for _, r := range runs {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			linesArePages(t, r.w, parse(r.script))
		})
	}
}

// linesArePages checks the lines w lays out for s against the PDF it
// prints (TestLinesArePages).
func linesArePages(t *testing.T, w pdf.PDFWriter, s lex.Screenplay) {
	laid, drawn, lines := pageWords(t, w, s)
	if len(laid) != len(drawn) {
		t.Fatalf("%d pages laid, %d printed", len(laid), len(drawn))
	}
	for p := range laid {
		a, b := slices.Clone(laid[p]), slices.Clone(drawn[p])
		slices.Sort(a)
		slices.Sort(b)
		if !slices.Equal(a, b) {
			t.Errorf("page %d laid %q\nprinted %q", p+1, laid[p], drawn[p])
			break
		}
	}
	page, seen := 0, map[[3]int]bool{}
	for _, l := range lines {
		if l.PageBreak {
			page++
			continue
		}
		if l.Block != "" {
			continue
		}
		key := [3]int{page, l.Column, l.Row}
		if seen[key] || l.Row < 0 || l.Row >= 55 {
			t.Errorf("page %d column %d row %d: %q (twice, or off the page)", page, l.Column, l.Row, l.Text())
			break
		}
		seen[key] = true
	}
}

// pageOf splits lines into the body's pages (no title page).
func pagesOf(lines []layout.Line) [][]layout.Line {
	out := [][]layout.Line{nil}
	for _, l := range lines {
		if l.PageBreak {
			out = append(out, nil)
			continue
		}
		out[len(out)-1] = append(out[len(out)-1], l)
	}
	return out
}

// A row with others on its line breaks over pages as its elements may:
// a speech on its name's line after a sentence, (MORE) under it and the
// name again with the rest on its line; a long action with its
// transition at its end between its lines, the transition with its last
// line; in a column of dual dialogue too, the name's parenthetical on
// its line.
func TestJoinedRowsBreak(t *testing.T) {
	pdf.FixDate()
	radio := map[string]rules.Format{
		"speaker": {Left: 1.5, Right: 1, Postfix: ":"},
		"dialog":  {Left: 3, Right: 1, Join: rules.JoinIndent},
		"paren":   {Left: 3, Right: 1.5, Style: "i", Join: rules.JoinAfter},
		"trans":   {Left: 1.5, Right: 1, Align: "R", Join: rules.JoinRight},
	}
	r := rand.New(rand.NewSource(7))
	filler := "INT. ROOM - NIGHT\n\n" + said(r, 40) + "\n\n"
	speech := filler + "ANNA\n" + said(r, 70) + "\n\nThe end.\n"
	lines := (&pdf.PDFWriter{Elements: withRules(rules.Default, "", radio)}).Lines(parse(speech))
	pages := pagesOf(lines)
	if len(pages) < 2 {
		t.Fatalf("one page: %v", lines)
	}
	foot, top := pages[0][len(pages[0])-1], pages[1][0]
	if foot.Text() != "(MORE)" || !strings.HasPrefix(top.Text(), "ANNA (CONT'D):") || len(strings.Fields(top.Text())) < 4 {
		t.Errorf("speech on the name's line broken as %q / %q", foot.Text(), top.Text())
	}
	first := pages[0][len(pages[0])-2]
	if first.Type != lex.TypeSpeaker || !strings.HasSuffix(strings.TrimSpace(first.Text()), ".") {
		t.Errorf("the speech's part above the break ends %q", first.Text())
	}

	action := filler + said(r, 60) + "\n\nCUT TO:\n\nINT. HALL - DAY\n\nThe end.\n"
	lines = (&pdf.PDFWriter{Elements: withRules(rules.Default, "widows", radio)}).Lines(parse(action))
	pages = pagesOf(lines)
	if len(pages) < 2 {
		t.Fatal("one page")
	}
	if foot := pages[0][len(pages[0])-1]; foot.Type != lex.TypeAction || foot.Row < 50 {
		t.Errorf("the action breaks at row %d: %q", foot.Row, foot.Text())
	}
	cut := -1
	for k, l := range pages[1] {
		if strings.HasSuffix(l.Text(), "CUT TO:") {
			cut = k
		}
	}
	if cut < 1 || pages[1][0].Type != lex.TypeAction || pages[1][cut].Type != lex.TypeAction {
		t.Errorf("the action's last lines with its transition on the next page: %q %q",
			pages[1][0].Text(), pages[1][1].Text())
	}

	// in the columns: the parenthetical on the name's line, a column
	// that goes on over the page with its name and parenthetical again
	cont := rules.Set{}
	for k, f := range rules.Default {
		cont[k] = f
	}
	cont["paren"] = rules.Format{Left: 3.1, Right: 1.5, Style: "i", Join: rules.JoinAfter}
	dual := filler + "IVO\n(softly)\n" + said(r, 40) + "\n\nPIM ^\n(softly)\n" + said(r, 40) + "\n\nThe end.\n"
	lines = (&pdf.PDFWriter{Elements: cont, DualContd: lex.DualContdParens}).Lines(parse(dual))
	var heads []string
	for _, l := range lines {
		if l.Column > 0 && l.Type == lex.TypeSpeaker {
			heads = append(heads, l.Text())
		}
	}
	// (NAME (CONT'D) (softly) is wider than the column: the
	// parenthetical on the next line, at its indent)
	want := []string{"IVO (softly)", "PIM (softly)", "(MORE)", "(MORE)", // the page's foot
		"IVO (CONT'D)", "(softly)", "PIM (CONT'D)", "(softly)"} // the next one's top
	if len(heads) < len(want) || !slices.Equal(heads[:len(want)], want) {
		t.Errorf("the columns' heads %q, want %q", heads, want)
	}
}

// A drawing made from a page's start is the whole drawing's from there
// with rows joined on a line, broken over pages: the speech on its
// name's line, the name again after (MORE) with its rest on its line.
func TestResumeJoined(t *testing.T) {
	dir := t.TempDir()
	format := `Name = "Radio, joined"
[Elements.speaker]
Left = 1.5
Right = 1.0
Postfix = ":"
[Elements.dialog]
Left = 3.0
Right = 1.0
Join = "indent"
[Elements.paren]
Left = 3.0
Right = 1.5
Join = "after"
[Elements.trans]
Left = 1.5
Right = 1.0
Align = "R"
Join = "right"
`
	if err := os.WriteFile(filepath.Join(dir, "radiojoin.toml"), []byte(format), 0o644); err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for seed := range int64(4) {
		text.WriteString(joinedScript(seed))
	}
	for _, pg := range []string{"", "keep+widows"} {
		t.Run(fmt.Sprintf("pagination %q", pg), func(t *testing.T) {
			t.Parallel()
			draw := drawer(t, text.String(), cli.Options{FormatDir: dir, Elements: "radiojoin", Pagination: pg})
			all := whole(t, draw)
			joined := 0 // the name again with its speech on its line
			for _, p := range all.Pages {
				for k, m := range p.Marks {
					if x, ok := m.(canvas.Text); ok && strings.HasSuffix(x.Text, "(CONT'D):") && k+1 < len(p.Marks) {
						if y, ok := p.Marks[k+1].(canvas.Text); ok && y.Y == x.Y {
							joined++
						}
					}
				}
			}
			if joined == 0 && pg == "" { // (with More)
				t.Errorf("pagination %q: no speech broken with its name again on its line", pg)
			}
			resumable := 0
			for i := 1; i < len(all.Pages); i++ {
				from := all.Pages[i].Start
				if !from.Resumable() {
					continue
				}
				resumable++
				end := min(i+2, len(all.Pages))
				last := all.Pages[end-1].Number
				d, err := draw(&pdf.Resume{From: from, Stop: func(s canvas.PageStart) bool { return s.Page > last }})
				if err != nil {
					t.Fatalf("from page %d: %v", from.Page, err)
				}
				samePages(t, fmt.Sprintf("pagination %q from page %d", pg, from.Page), d.Pages, all.Pages[i:end])
			}
			t.Logf("pagination %q: %d pages, %d resumable", pg, len(all.Pages), resumable)
			if resumable < len(all.Pages)/2 {
				t.Errorf("only %d of %d pages can be drawn from", resumable, len(all.Pages))
			}
		})
	}
}

// BenchmarkLines: a feature's lines laid out as the PDF prints them (a
// program's page count, its pages drawn itself).
func BenchmarkLines(b *testing.B) {
	s := parse(featureScript(1, 250))
	w := &pdf.PDFWriter{}
	pages := 1
	for _, l := range w.Lines(s) {
		if l.PageBreak {
			pages++
		}
	}
	b.Logf("%d pages", pages)
	for b.Loop() {
		w.Lines(s)
	}
}
