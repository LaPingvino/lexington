package pdf

import (
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/lexington/rules"
)

func TestLineDirection(t *testing.T) {
	he, en := Tree{rtl: true}, Tree{}
	for _, c := range []struct {
		text      string
		tree      Tree
		rtl, bidi bool
	}{
		{"שלום", en, true, true},
		{"Shalom שלום", he, false, true},
		{"Hello.", he, false, false},
		{"...", he, true, true},
		{"...", en, false, false},
		{"\u200f2.", en, true, true},
		{"*שלום* there", en, true, true},
	} {
		rtl := c.tree.lineRTL(c.text)
		if bidi := canvas.NeedsBidi(c.text, rtl); rtl != c.rtl || bidi != c.bidi {
			t.Errorf("%q (language rtl %v): rtl %v, bidi %v; want %v, %v", c.text, c.tree.rtl, rtl, bidi, c.rtl, c.bidi)
		}
	}
	f := mirrored(rules.Default.Get("trans"))
	if f.Left != 1 || f.Right != 1.5 || f.Align != "L" {
		t.Errorf("a transition mirrored: %+v", f)
	}
}
