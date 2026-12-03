package lex

import "testing"

func TestColorName(t *testing.T) {
	for _, c := range []struct {
		rgb  [3]uint8
		name string
		ok   bool
	}{
		{[3]uint8{0, 0, 255}, "Blue", true},
		{[3]uint8{0, 128, 0}, "Green", true},
		{[3]uint8{148, 54, 52}, "Dark Red", true}, // Word's dark red (Accent 2, darker)
		{[3]uint8{227, 108, 10}, "Orange", true},
		{[3]uint8{255, 0, 0}, "Red", true},
		{[3]uint8{200, 170, 130}, "#c8aa82", false},
	} {
		if name, ok := ColorName(c.rgb); name != c.name || ok != c.ok {
			t.Errorf("ColorName(%v) = %q, %v; want %q, %v", c.rgb, name, ok, c.name, c.ok)
		}
	}
	for _, c := range [][3]uint8{{0, 0, 0}, {54, 54, 54}, {10, 41, 0}} {
		if !Dark(c) {
			t.Errorf("%v is not dark", c)
		}
	}
	if Dark([3]uint8{0, 0, 255}) || Dark([3]uint8{148, 54, 52}) {
		t.Errorf("a colour taken for dark")
	}
	if !Gray([3]uint8{128, 128, 128}) || !Gray([3]uint8{82, 82, 82}) || Gray([3]uint8{0, 128, 0}) {
		t.Errorf("Gray wrong")
	}
}
