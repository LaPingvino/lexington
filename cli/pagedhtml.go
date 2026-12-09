package cli

import (
	"fmt"
	stdhtml "html"
	"image/color"
	"strings"
	"unicode"

	"github.com/LaPingvino/inquire/canvas"
)

// cursorAt is where a cursor goes in the pages: the script's line it is
// in (lex.Line.Source; 0 none), that row's text, and the letters (runes
// not white space) of it before the cursor; same are the lines before it
// of the same text, which a page can show before it.
type cursorAt struct {
	line    int
	text    string
	letters int
	same    []int
}

// pagedHTML is a PDF's pages as drawn, in HTML: each page a <div
// class="page"> right under <body>, its text and boxes placed where the
// PDF has them, in CSS 2.1 alone (absolute positions in points, no
// web fonts), for the Gecko 1.9 of Celtx 2.9's print preview; the
// cursor, if any, a <span id="cursor"> where its letter is.
func pagedHTML(d canvas.Drawing, title string, cur cursorAt) []byte {
	page, x, y := placeCursor(d, cur)
	var b strings.Builder
	b.WriteString(`<!DOCTYPE HTML PUBLIC "-//W3C//DTD HTML 4.01//EN" "http://www.w3.org/TR/html4/strict.dtd">` + "\n")
	b.WriteString("<html>\n<head>\n")
	b.WriteString(`<meta http-equiv="Content-Type" content="text/html; charset=UTF-8">` + "\n")
	b.WriteString("<title>" + stdhtml.EscapeString(title) + "</title>\n")
	b.WriteString(`<style type="text/css">
body { margin: 0; padding: 12pt 0; background: #808080; }
div.page { position: relative; overflow: hidden; margin: 0 auto 12pt auto; background: #ffffff; }
div.page span { position: absolute; white-space: pre; line-height: 1; color: #000000; }
div.page span.mono { font-family: "Courier Prime", "Courier New", Courier, monospace; }
div.page span.sans { font-family: Helvetica, Arial, sans-serif; }
div.page span.serif { font-family: "Times New Roman", Times, serif; }
div.page span.b { font-weight: bold; }
div.page span.i { font-style: italic; }
div.page div { position: absolute; font-size: 0; line-height: 0; overflow: hidden; }
</style>
</head>
<body>`)
	for i, p := range d.Pages {
		fmt.Fprintf(&b, `<div class="page" style="width: %spt; height: %spt;">`, pt(p.Width), pt(p.Height))
		for _, m := range p.Marks {
			switch m := m.(type) {
			case canvas.Text:
				writeText(&b, m)
			case canvas.Box:
				writeBox(&b, m)
			}
		}
		if i == page {
			fmt.Fprintf(&b, `<span id="cursor" style="left: %spt; top: %spt;"></span>`, pt(x), pt(y))
		}
		b.WriteString("</div>")
	}
	b.WriteString("</body>\n</html>\n")
	return []byte(b.String())
}

// ascent is where a line's baseline is in its box of line-height 1, in
// ems (Courier New's).
const ascent = 0.77

func writeText(b *strings.Builder, t canvas.Text) {
	if strings.TrimSpace(t.Text) == "" {
		return
	}
	family, style := fontOf(t.Font)
	class := family
	if strings.Contains(style, "B") {
		class += " b"
	}
	if strings.Contains(style, "I") {
		class += " i"
	}
	fmt.Fprintf(b, `<span class="%s" style="left: %spt; top: %spt; font-size: %spt;`,
		class, pt(t.X), pt(t.Y-ascent*t.Size), pt(t.Size))
	if c := painted(t.Color, t.Alpha); c != "#000000" {
		b.WriteString(" color: " + c + ";")
	}
	b.WriteString(`">` + stdhtml.EscapeString(t.Text) + "</span>")
}

func writeBox(b *strings.Builder, x canvas.Box) {
	if !x.Fill && !x.Stroke {
		return
	}
	fmt.Fprintf(b, `<div style="left: %spt; top: %spt; width: %spt; height: %spt;`,
		pt(x.X), pt(x.Y), pt(max(x.W, 0.1)), pt(max(x.H, 0.1)))
	if x.Fill {
		b.WriteString(" background: " + painted(x.FillColor, x.Alpha) + ";")
	}
	if x.Stroke {
		fmt.Fprintf(b, " border: %spt solid %s; margin: -%spt;", pt(x.LineWidth), painted(x.StrokeColor, x.Alpha),
			pt(x.LineWidth/2))
	}
	b.WriteString(`"></div>`)
}

// fontOf is a drawn font's family class and style: its key is the
// family in lower case and the style, "B", "I" or "BI".
func fontOf(key string) (family, style string) {
	name := strings.TrimRightFunc(key, unicode.IsUpper)
	style = key[len(name):]
	switch {
	case strings.HasPrefix(name, "helvetica") || strings.HasPrefix(name, "arial"):
		return "sans", style
	case strings.HasPrefix(name, "times"):
		return "serif", style
	}
	return "mono", style
}

// painted is a color as CSS 2.1 has it: one painted at an opacity under
// 1 mixed with the white page.
func painted(c color.RGBA, alpha float64) string {
	if alpha <= 0 || alpha > 1 {
		alpha = 1
	}
	mix := func(v uint8) uint8 { return uint8(255 - alpha*(255-float64(v)) + 0.5) }
	return fmt.Sprintf("#%02x%02x%02x", mix(c.R), mix(c.G), mix(c.B))
}

// pt is a length in points, as CSS takes it.
func pt(v float64) string {
	s := fmt.Sprintf("%.2f", v)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" || s == "-" {
		return "0"
	}
	return s
}

// placeCursor is the page (an index in d.Pages; -1 none) and the place
// on it of the cursor: before its letter in the row's text as drawn, else
// at the start of the row, else at the top of its page.
func placeCursor(d canvas.Drawing, cur cursorAt) (page int, x, y float64) {
	if cur.line <= 0 {
		return -1, 0, 0
	}
	at := d.PageOf(cur.line)
	if at >= len(d.Pages) {
		return -1, 0, 0
	}
	row := lettersOf(cur.text)
	skip := sameBefore(d, cur, at) // the rows of its text on its page before it
	page, x, y = at, 72, 72
	started, done := false, 0 // the row's letters drawn before
	for i := at; i < len(d.Pages) && (i == at || d.Pages[i].First <= cur.line); i++ {
		for _, m := range d.Pages[i].Marks {
			t, ok := m.(canvas.Text)
			if !ok {
				continue
			}
			l := lettersOf(t.Text)
			if len(l) == 0 || !strings.HasPrefix(string(row[done:]), string(l)) {
				continue
			}
			if !started && skip > 0 {
				skip--
				continue
			}
			if !started {
				started, page, x, y = true, i, t.X, t.Y-ascent*t.Size
			}
			if cur.letters <= done+len(l) {
				return i, letterX(t, cur.letters-done), t.Y - ascent*t.Size
			}
			done += len(l)
		}
	}
	return page, x, y
}

// sameBefore is how many lines of the cursor's row's text before it are
// on its page.
func sameBefore(d canvas.Drawing, cur cursorAt, page int) int {
	n := 0
	for _, line := range cur.same {
		if d.PageOf(line) == page {
			n++
		}
	}
	return n
}

// letterX is where a drawn text's kth letter starts (its runes all of a
// width: the screenplay's Courier).
func letterX(t canvas.Text, k int) float64 {
	runes := len([]rune(t.Text))
	if runes == 0 {
		return t.X
	}
	lead := runes - len([]rune(strings.TrimLeft(t.Text, " ")))
	pos := lead + nthLetter(strings.TrimSpace(t.Text), k)
	return t.X + t.Width/float64(runes)*float64(pos)
}

// lettersOf is a text's letters: its runes but white space and
// Fountain's emphasis marks.
func lettersOf(s string) []rune {
	var out []rune
	for _, r := range s {
		if !unicode.IsSpace(r) && r != '*' && r != '_' && r != '\\' {
			out = append(out, r)
		}
	}
	return out
}

// nthLetter is the rune index in s of its kth letter (lettersOf), its
// length for k past the last.
func nthLetter(s string, k int) int {
	n := 0
	for i, r := range []rune(s) {
		if len(lettersOf(string(r))) == 0 {
			continue
		}
		if n == k {
			return i
		}
		n++
	}
	return len([]rune(s))
}
