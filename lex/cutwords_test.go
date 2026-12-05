package lex

import "testing"

func TestCutWords(t *testing.T) {
	for _, c := range []struct {
		text       string
		n          int
		head, tail string
	}{
		{"one two three", 1, "one", "two three"},
		{"one *two three* four", 2, "one *two*", "*three* four"},
		{"**bold all the way**", 2, "**bold all**", "**the way**"},
		{"_a *b c* d_", 2, "_a *b*_", "_*c* d_"},
		{"- Sarah and Mike", 1, "-", "Sarah and Mike"},
		{"one two", 5, "one two", ""},
	} {
		if h, tl := CutWords(c.text, c.n); h != c.head || tl != c.tail {
			t.Errorf("CutWords(%q, %d) = %q, %q; want %q, %q", c.text, c.n, h, tl, c.head, c.tail)
		}
	}
}
