package pdf_test

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/layout"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/rules"
)

// Invented scripts for the locked pages: scenes of action, speeches with
// parentheticals and extensions, emphasis, list items ("- "), and dual
// dialogue of every kind (two names, one name and its translation, a
// SUBTITLE side, opening parentheticals on one side or both, one in the
// middle), some of it long enough to go over several pages.

var inventedWords = strings.Fields("the kettle sings rain runs down glass in long thin lines nobody answers she " +
	"folds letter twice and puts it under clock a dog barks somewhere far off he counts coins again slower " +
	"this time as if they could change lamp flickers outside tram goes past whole room hums with for moment")

// inventedSentence is a sentence of the invented words (word: each as
// written), some of it emphasised: in italics, underlined if underline.
func inventedSentence(r *rand.Rand, word func(string) string, underline bool) string {
	w := make([]string, 3+r.Intn(12))
	for i := range w {
		w[i] = word(inventedWords[r.Intn(len(inventedWords))])
	}
	s := strings.Join(w, " ")
	end := []string{".", "!", "?", "..."}[r.Intn(4)]
	if r.Intn(9) == 0 {
		s = "*" + s + "*"
	}
	if underline && r.Intn(13) == 0 {
		s = "_" + s + "_"
	}
	first, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(first)) + s[size:] + end
}

func inventedSaid(r *rand.Rand, n int, word func(string) string, underline bool) string {
	b := make([]string, n)
	for i := range b {
		b[i] = inventedSentence(r, word, underline)
	}
	return strings.Join(b, " ")
}

// inventedScript is a script of scenes from a seed.
func inventedScript(seed int64, scenes int) string {
	r := rand.New(rand.NewSource(seed))
	plain := func(w string) string { return w }
	said := func(n int) string { return inventedSaid(r, n, plain, true) }
	var b strings.Builder
	if seed%2 == 0 {
		b.WriteString("Title: Two Kettles\nAuthor: Nobody\n\n")
	}
	const anna, ivo, nela, softly = "ANNA", "IVO", "NELA", "(softly)"
	names := []string{ivo, "PIM", nela, "BRAM", anna, "DOV"}
	side := func(cue string, open []string, n, mid int, midp string) string {
		lines := append([]string{cue}, open...)
		for i := range n {
			if i == mid && mid > 0 {
				lines = append(lines, midp)
			}
			lines = append(lines, said(1+r.Intn(3)))
		}
		return strings.Join(lines, "\n")
	}
	for scene := range scenes {
		tod := []string{"DAY", "NIGHT", "LATER", "CONTINUOUS"}[r.Intn(4)]
		fmt.Fprintf(&b, "INT. KITCHEN %d - %s\n\n%s\n\n", scene+1, tod, said(1+r.Intn(8)))
		if r.Intn(4) == 0 {
			for range 2 + r.Intn(3) {
				fmt.Fprintf(&b, "- %s\n", said(1+r.Intn(2)))
			}
			b.WriteString("\n")
		}
		for range 1 + r.Intn(4) {
			switch r.Intn(7) {
			case 0, 1:
				nm := names[r.Intn(len(names))]
				if r.Intn(3) == 0 {
					nm += " (V.O.)"
				}
				fmt.Fprintf(&b, "%s\n", nm)
				if r.Intn(2) == 0 {
					b.WriteString("(quietly, looking at the clock on the wall)\n")
				}
				fmt.Fprintf(&b, "%s\n", said(1+r.Intn(14)))
				if r.Intn(3) == 0 {
					fmt.Fprintf(&b, "(beat)\n%s\n", said(1+r.Intn(10)))
				}
				b.WriteString("\n")
			case 2:
				fmt.Fprintf(&b, "%s\n\n", said(3+r.Intn(20)))
				if r.Intn(2) == 0 {
					b.WriteString("CUT TO:\n\n")
				}
			default:
				n := 1 + r.Intn(5)
				if r.Intn(4) == 0 {
					n = 25 + r.Intn(35)
				}
				mid := 0
				if r.Intn(3) == 0 {
					mid = n / 2
				}
				var left, right string
				switch r.Intn(6) {
				case 0:
					left, right = side(ivo, nil, n, mid, "(beat)"), side("PIM ^", nil, n, mid, "(beat)")
				case 1:
					left = side("NELA (V.O.)", []string{softly}, n, mid, "(beat)")
					right = side("NELA (V.O.) ^", []string{softly}, n, mid, "(beat)")
				case 2:
					left, right = side("NELA", []string{"(to Ivo)"}, n, mid, "(laughs)"), side("NELA ^", nil, n, mid, "(laughs)")
				case 3:
					left, right = side("BRAM (English)", nil, n, mid, "(beat)"), side("SUBTITLE ^", nil, n, mid, "(beat)")
				case 4:
					left = side(anna+" (English)", []string{"(whispering)"}, n, mid, "(beat)")
					right = side(anna+" (Esperanto) ^", []string{"(whispering)", "(to herself)"}, n, mid, "(beat)")
				default:
					left, right = side("DOV", []string{"(off)"}, n, 0, ""), side(anna+" ^", []string{"(to Dov)"}, n/2+1, 0, "")
				}
				fmt.Fprintf(&b, "%s\n\n%s\n\n", left, right)
			}
		}
		if r.Intn(4) == 0 {
			b.WriteString("> FADE OUT.\n\n")
		}
	}
	return b.String()
}

// inventedRTL is a script in Hebrew letters, its dual dialogue long.
func inventedRTL(scenes int) string {
	heb := map[rune]rune{'a': 'א', 'b': 'ב', 'c': 'ג', 'd': 'ד', 'e': 'ה', 'f': 'ו', 'g': 'ז', 'h': 'ח', 'i': 'י',
		'k': 'כ', 'l': 'ל', 'm': 'מ', 'n': 'נ', 'o': 'ס', 'p': 'פ', 'r': 'ר', 's': 'ש', 't': 'ת', 'u': 'ע',
		'w': 'צ', 'y': 'ק', 'v': 'ט', 'x': 'ף', 'q': 'ץ', 'j': 'ם', 'z': 'ן'}
	toHeb := func(s string) string {
		var b strings.Builder
		for _, c := range strings.ToLower(s) {
			if h, ok := heb[c]; ok {
				c = h
			}
			b.WriteRune(c)
		}
		return b.String()
	}
	r := rand.New(rand.NewSource(99))
	said := func(n int) string { return inventedSaid(r, n, toHeb, false) }
	var b strings.Builder
	for scene := range scenes {
		fmt.Fprintf(&b, "INT. KITCHEN %d - DAY\n\n%s\n\n", scene+1, said(2+r.Intn(6)))
		for range 2 {
			n := 1 + r.Intn(4)
			if r.Intn(3) == 0 {
				n = 25 + r.Intn(30)
			}
			var left, right []string
			for range n {
				left, right = append(left, said(1+r.Intn(3))), append(right, said(1+r.Intn(3)))
			}
			name := toHeb("nela")
			fmt.Fprintf(&b, "%s\n(%s)\n%s\n\n", name, toHeb("softly"), strings.Join(left, "\n"))
			fmt.Fprintf(&b, "%s ^\n%s\n\n", name, strings.Join(right, "\n"))
			fmt.Fprintf(&b, "%s\n%s\n\n", toHeb("ivo"), said(3+r.Intn(15)))
		}
	}
	return b.String()
}

// laidPages are the lines a writer lays out, page by page, as text: what
// is on each page (each line's place, column and text; not the blank
// lines at its foot, which print nothing; not its element, which for a
// row broken over pages is the row's, the same lines printed as a row
// of their own when a locked page starts in them: a speech on its
// name's line goes on as a speech).
func laidPages(lines []layout.Line) []string {
	var pages []string
	var page []string
	end := func() {
		for len(page) > 0 && strings.HasSuffix(page[len(page)-1], "|") {
			page = page[:len(page)-1]
		}
		pages, page = append(pages, strings.Join(page, "\n")), nil
	}
	for _, l := range lines {
		if l.PageBreak {
			end()
			continue
		}
		var text strings.Builder
		for _, s := range l.Spans {
			text.WriteString(s.Text)
		}
		page = append(page, fmt.Sprintf("%d %d|%s", l.Row, l.Column, strings.TrimSpace(text.String())))
	}
	end()
	return pages
}

// lockWriters are the writers the invented scripts are locked with:
// Letter, A4 and A5; the dual dialogue's name once, its parentheticals
// merged and on their side, its CONT'D's kinds; joined formats (a radio
// play's lines on the name's line, a scene's time at its heading's
// right); the paginations; CONTINUEDs.
func lockWriters() map[string]func() *pdf.PDFWriter {
	presets := rules.TOMLConf{}.WithPresets().Elements
	join := func(set rules.Set, joins map[string]string) rules.Set {
		out := rules.Set{}
		for k, f := range set {
			out[k] = f
		}
		for k, j := range joins {
			f := out.Get(k)
			f.Join = j
			out[k] = f
		}
		return out
	}
	timed := join(rules.Default, map[string]string{lex.TypeParen: rules.JoinAfter, lex.TypeTrans: rules.JoinRight})
	timed[rules.KeyTime.String()] = rules.Format{Left: 1.5, Right: 1, Join: rules.JoinRight, Style: "b"}
	radio := join(presets["radio"], map[string]string{lex.TypeDialog: rules.JoinIndent, lex.TypeParen: rules.JoinIndent,
		lex.TypeTrans: rules.JoinRight})
	return map[string]func() *pdf.PDFWriter{
		"letter": func() *pdf.PDFWriter { return &pdf.PDFWriter{} },
		"a4-names": func() *pdf.PDFWriter {
			return &pdf.PDFWriter{Page: paperA4, DualNames: true}
		},
		"a5-names-side-merged-parens": func() *pdf.PDFWriter {
			return &pdf.PDFWriter{Page: paperA5, DualNames: true, SideParen: true, ParenMerge: lex.ParenMergeAlways,
				DualContd: lex.DualContdParens}
		},
		"letter-names-speaker-name": func() *pdf.PDFWriter {
			return &pdf.PDFWriter{DualNames: true, ParenMerge: lex.ParenMergeSpeaker, DualContd: lex.DualContdName}
		},
		"a4-continuite-names": func() *pdf.PDFWriter {
			return &pdf.PDFWriter{Elements: presets["continuite"], Page: paperA4, DualNames: true}
		},
		"radio-joined-letter-names": func() *pdf.PDFWriter {
			return &pdf.PDFWriter{Elements: radio, DualNames: true, DualContd: lex.DualContdParens}
		},
		"radio-joined-a5": func() *pdf.PDFWriter {
			return &pdf.PDFWriter{Elements: radio, Page: paperA5}
		},
		"radio-joined-a5-widows": func() *pdf.PDFWriter {
			return &pdf.PDFWriter{Elements: radio.WithPagination(rules.Pagination{Widows: true}), Page: paperA5, DualNames: true}
		},
		"time-joined-letter-continueds": func() *pdf.PDFWriter {
			return &pdf.PDFWriter{Elements: timed, DualNames: true, Continueds: true, ParenMerge: lex.ParenMergeAlways}
		},
		"time-joined-a5-more": func() *pdf.PDFWriter {
			return &pdf.PDFWriter{Elements: timed.WithPagination(rules.Pagination{More: true}), Page: paperA5}
		},
		"a4-keep-widows-names": func() *pdf.PDFWriter {
			kept := rules.Default.WithPagination(rules.Pagination{Keep: true, Widows: true})
			return &pdf.PDFWriter{Elements: kept, Page: paperA4, DualNames: true}
		},
		"letter-none": func() *pdf.PDFWriter {
			return &pdf.PDFWriter{Elements: rules.Default.WithPagination(rules.Pagination{})}
		},
	}
}

// TestLockKeepsInventedPages: a script locked as it prints, unchanged,
// prints the same pages locked: each page's lines the same (its breaks
// where they were, within a speech, a styled paragraph or dual dialogue
// too), no A-page, and locking it again gives the same lock. (A page
// that started within a dual dialogue was locked at the dialogue's start,
// all its pages at the same place, and printed locked from there; a page
// that started within emphasis, or after a "- ", locked within the row
// was printed with its row whole.)
func TestLockKeepsInventedPages(t *testing.T) {
	// (the Hebrew one long enough for pages that start within a name's
	// line with its speech on it, printed as one text from the right)
	scripts := map[string]string{"rtl": inventedRTL(10)}
	for seed := int64(1); seed <= 4; seed++ {
		if testing.Short() && seed > 2 { // (a script with a title page, one without)
			break
		}
		scripts[fmt.Sprintf("seed%d", seed)] = inventedScript(seed, 10)
	}
	for name, src := range scripts {
		s := parseLocked(src)
		if name == "rtl" { // read as Hebrew: its INT. lines are no headings, a page's start may be in a long speech
			s = fountain.ParseLinesIn(rules.TOMLConf{}.WithPresets().Language("he"), strings.NewReader(src))
		}
		for wname, writer := range lockWriters() {
			t.Run(name+"/"+wname, func(t *testing.T) {
				t.Parallel()
				w := writer()
				want := laidPages(w.Lines(s))
				lock := w.LockPages(s)
				if len(lock.Pages) < 3 {
					t.Fatalf("only %d pages", len(lock.Pages))
				}
				w.Lock = &lock
				got := laidPages(w.Lines(s))
				for p := range min(len(got), len(want)) {
					if got[p] != want[p] {
						t.Fatalf("locked, page %d of %d differs:\n%s\nwant:\n%s", p+1, len(want), got[p], want[p])
					}
				}
				if len(got) != len(want) {
					t.Fatalf("locked: %d pages, want %d", len(got), len(want))
				}
				for _, p := range w.Pages(s) {
					if p.New {
						t.Fatalf("locked: an A-page, %s: %v", p.Label, labelsOf(w.Pages(s)))
					}
				}
				if again := w.LockPages(s); !slices.Equal(again.Pages, lock.Pages) {
					t.Fatalf("locking again:\n%s\nfirst:\n%s", again.Text(), lock.Text())
				}
			})
		}
	}
}

// dualLockSource is a scene with a dual dialogue long enough for three
// pages (its rows L01…L70 and R01…R70), before it the text before, then
// another scene.
func dualLockSource(before string) string {
	return "INT. ROOM - DAY #1#\n\n" + extras("A", 2) + before +
		dualSide("IVO", "L", 70, 0) + "\n\n" + dualSide("PIM ^", "R", 70, 0) + "\n\n" +
		extras("Z", 4) + "INT. HALL - NIGHT #2#\n\n" + extras("Y", 10)
}

// leftStart is the first row of the left column on a page as printed:
// its token (L07), "" for none.
func leftStart(page string) string {
	for _, l := range strings.Split(page, "\n") {
		if _, text, ok := strings.Cut(l, "|"); ok && strings.HasPrefix(l, strings.Fields(l)[0]+" 1|") {
			if f := strings.Fields(text); len(f) > 0 && len(f[0]) == 3 && f[0][0] == 'L' {
				return f[0]
			}
		}
	}
	return ""
}

// TestLockedDualDialogue: a locked page that starts within a dual
// dialogue starts there whatever is edited before it: text before the
// dialogue grown, a row of it grown (the page before it goes on to an
// A-page, the locked page starts where it did), or shortened (the page
// before it is short). (Its pages were locked at the dialogue's start.)
func TestLockedDualDialogue(t *testing.T) {
	src := dualLockSource("")
	w := &pdf.PDFWriter{}
	lock := w.LockPages(parseLocked(src))
	want := lockLabels(lock)
	printed := laidPages(w.Lines(parseLocked(src)))
	// the locked pages that start within the dialogue: the left
	// column's row each starts with
	var within []int
	for i := range lock.Pages {
		if f := strings.Fields(lock.Pages[i].Words); i > 0 && len(f) > 0 && len(f[0]) == 3 && f[0][0] == 'l' {
			within = append(within, i)
		}
	}
	if len(within) < 2 {
		t.Fatalf("pages within the dialogue: %v of %v\n%s", within, want, lock.Text())
	}
	first := within[0]
	starts := func(s lex.Screenplay) ([]string, map[string]string) {
		l := lock
		w := &pdf.PDFWriter{Lock: &l}
		labels := labelsOf(w.Pages(s))
		pages := laidPages(w.Lines(s))
		at := map[string]string{}
		for n, label := range labels {
			at[label] = leftStart(pages[n])
		}
		return labels, at
	}
	for _, c := range []struct {
		name, src string
		apage     bool // an A-page before the first locked page in it
	}{
		{"unchanged", src, false},
		{"text before grown", dualLockSource(extras("B", 2)), true},
		{"a row of it grown", strings.Replace(src, "L03 the kettle sings", "L03 the kettle sings and sings and sings, "+
			"the window fogs over and over, the kettle sings on and the window fogs over again, and the kettle", 1), true},
		{"text before shortened", strings.Replace(src, extras("A", 2), extras("A", 1), 1), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			labels, at := starts(parseLocked(c.src))
			exp := slices.Clone(want)
			if c.apage {
				exp = slices.Insert(exp, first, want[first-1]+"A")
			}
			if !slices.Equal(labels, exp) {
				t.Fatalf("pages %v, want %v", labels, exp)
			}
			t.Logf("pages %v; within the dialogue: %v", labels, at)
			for _, i := range within {
				if got, was := at[want[i]], leftStart(printed[i]); got != was {
					t.Errorf("page %s starts with %s, locked with %s", want[i], got, was)
				}
			}
		})
	}
}
