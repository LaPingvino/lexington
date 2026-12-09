package pdf_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/lexington/cli"
	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// A speech on its name's line printed as one text (NAME: speech
// centred, or in a right-to-left script) breaks over pages as a speech
// does: after a sentence, (MORE) under it and NAME (CONT'D): over its
// rest, never going over whole nor past the page's foot.
func TestFlatSpeechBreaksAsASpeech(t *testing.T) {
	conf := rules.TOMLConf{}.WithPresets()
	set := rules.Set{}
	for k, f := range conf.Elements["default"] {
		set[k] = f
	}
	sp := set[lex.TypeSpeaker]
	sp.Postfix = ":"
	set[lex.TypeSpeaker] = sp
	d := set[lex.TypeDialog]
	d.Join = rules.JoinIndent
	set[lex.TypeDialog] = d
	centred := rules.Set{}
	for k, f := range set {
		centred[k] = f
	}
	for _, k := range []string{lex.TypeSpeaker, lex.TypeDialog} {
		f := centred[k]
		f.Align = "C"
		centred[k] = f
	}
	conf.Elements["joined"], conf.Elements["centred"] = set, centred
	long := strings.Repeat("The kettle sings and the rain runs down the glass in long thin lines. ", 70)
	for _, c := range []struct{ elements, name, speech string }{
		{"centred", nameAnna, long},
		{"joined", "@אנה", strings.Repeat("הקומקום שר והגשם יורד על הזכוכית בקווים ארוכים. ", 70)},
	} {
		s := fountain.Parse(nil, strings.NewReader("INT. ROOM - DAY\n\nShe waits.\n\n"+c.name+"\n"+c.speech+"\n"))
		o := cli.Options{Conf: &conf, Elements: c.elements, ConfigFile: filepath.Join(t.TempDir(), "none.toml")}
		lines, err := cli.Lines(context.Background(), s, o)
		if err != nil {
			t.Fatal(err)
		}
		var d canvas.Drawing
		w := o
		w.To, w.Output, w.Record = formatPDF, filepath.Join(t.TempDir(), "t.pdf"), &d
		if err := cli.Write(context.Background(), s, w); err != nil {
			t.Fatal(err)
		}
		more, contd, pages := 0, 0, 1
		for _, l := range lines {
			switch text := l.Text(); {
			case l.PageBreak:
				pages++
			case strings.Contains(text, "(MORE)"):
				more++
			case strings.Contains(text, strings.TrimPrefix(c.name, "@")+" (CONT'D):"):
				contd++
			}
		}
		if more == 0 || more != contd || pages != len(d.Pages) {
			t.Errorf("%s: %d (MORE), %d %s (CONT'D):, Lines' pages %d, the PDF's %d",
				c.elements, more, contd, c.name, pages, len(d.Pages))
		}
		for _, p := range d.Pages {
			for _, m := range p.Marks {
				if tx, ok := m.(canvas.Text); ok && tx.Y > p.Height-0.5*72 {
					t.Errorf("%s: %q past the page's foot (%.0f of %.0f)", c.elements, tx.Text, tx.Y, p.Height)
				}
			}
		}
	}
}
