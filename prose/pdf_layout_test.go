// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package prose

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/pdf"
)

func texts(p pdf.DrawnPage) []pdf.Text {
	var out []pdf.Text
	for _, m := range p.Marks {
		if t, ok := m.(pdf.Text); ok {
			out = append(out, t)
		}
	}
	return out
}

func find(ts []pdf.Text, s string) *pdf.Text {
	for i := range ts {
		if strings.Contains(ts[i].Text, s) {
			return &ts[i]
		}
	}
	return nil
}

// A layout's frames take the text in order; breaks move it to the next
// frame or page; looks set size, colour and alignment.
func TestLayoutFramesAndLooks(t *testing.T) {
	red := [3]int{200, 0, 0}
	big := &Look{Size: 30, Color: &red, Align: AlignCenter}
	doc := &Doc{
		Blocks: []*Block{
			{Kind: Para, Spans: []Span{{Text: "Title"}}, Look: big},
			{Kind: Para, Spans: []Span{{Text: "Body"}}, Look: &Look{Break: BreakFrame}},
			{Kind: Para, Spans: []Span{{Text: "Second"}}, Look: &Look{Break: BreakPage, Align: AlignRight}},
		},
		Layout: &Layout{
			W: 960, H: 540,
			Frames: func(int) []Frame { return []Frame{{50, 30, 860, 80}, {50, 150, 860, 350}} },
			Over: func(n, pages int) []Placed {
				num := "p" + string(rune('0'+n)) + "/" + string(rune('0'+pages))
				foot := []*Block{{Kind: Para, Spans: []Span{{Text: num}}}}
				return []Placed{{Frame: Frame{900, 510, 50, 20}, Blocks: foot}}
			},
		},
	}
	var buf bytes.Buffer
	d, err := doc.WritePDF(&buf, PDFFonts{})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Pages) != 2 || d.Pages[0].Width != 960 || d.Pages[0].Height != 540 {
		t.Fatalf("pages: %d, %gx%g", len(d.Pages), d.Pages[0].Width, d.Pages[0].Height)
	}
	p1 := texts(d.Pages[0])
	title, body := find(p1, "Title"), find(p1, "Body")
	if title == nil || body == nil {
		t.Fatalf("page 1 texts: %+v", p1)
	}
	if title.Size != 30 || title.Color.R != 200 || title.X < 400 {
		t.Errorf("title look: %+v", title)
	}
	if body.Y < 150 || body.X > 60 {
		t.Errorf("body not in the second frame: %+v", body)
	}
	p2 := texts(d.Pages[1])
	if s := find(p2, "Second"); s == nil || s.X < 800 {
		t.Errorf("second page, right aligned: %+v", p2)
	}
	if find(p2, "p2/2") == nil || find(p1, "p1/2") == nil {
		t.Errorf("page numbers over the pages missing: %+v", p2)
	}
}

func TestLayoutOverflow(t *testing.T) {
	var blocks []*Block
	for range 40 {
		blocks = append(blocks, &Block{Kind: Para, Spans: []Span{{Text: "A line of text."}}})
	}
	var over []int
	doc := &Doc{Blocks: blocks, Layout: &Layout{W: 400, H: 300,
		Frames:   func(int) []Frame { return []Frame{{20, 20, 360, 100}} },
		Overflow: func(n int) { over = append(over, n) }}}
	var buf bytes.Buffer
	d, err := doc.WritePDF(&buf, PDFFonts{})
	if err != nil {
		t.Fatal(err)
	}
	if len(over) == 0 || len(d.Pages) < 2 || over[0] != 1 {
		t.Errorf("overflow not told: %v, %d pages", over, len(d.Pages))
	}
}

// A paragraph that goes on into the next frame of a chain is drawn in
// that frame, not at the first frame's left.
func TestLayoutFrameChainShifts(t *testing.T) {
	var blocks []*Block
	for i := range 12 {
		text := "Paragraph " + string(rune('A'+i)) + " with words."
		blocks = append(blocks, &Block{Kind: Para, Spans: []Span{{Text: text}}})
	}
	doc := &Doc{Blocks: blocks, Layout: &Layout{W: 400, H: 300,
		Frames: func(int) []Frame { return []Frame{{20, 20, 160, 150}, {220, 20, 160, 150}} }}}
	var buf bytes.Buffer
	d, err := doc.WritePDF(&buf, PDFFonts{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tx := range texts(d.Pages[0]) {
		if tx.X > 180 && tx.X < 220 {
			t.Errorf("text between the frames: %+v", tx)
		}
	}
	if last := find(texts(d.Pages[0]), "L"); last == nil || last.X < 220 {
		t.Errorf("the last paragraph is not in the second frame: %+v", last)
	}
}

// Without a layout, endnotes print where they always did (laid out
// outside a block, they must not be shifted).
func TestNoLayoutEndnotesUnshifted(t *testing.T) {
	doc := &Doc{NotesAt: NotesAtEnd, Blocks: []*Block{{Kind: Para, Spans: []Span{{Text: "Text"},
		{Note: []*Block{{Kind: Para, Spans: []Span{{Text: "Notetext"}}}}}}}}}
	var buf bytes.Buffer
	d, err := doc.WritePDF(&buf, PDFFonts{})
	if err != nil {
		t.Fatal(err)
	}
	var note *pdf.Text
	for _, pg := range d.Pages {
		if n := find(texts(pg), "Notetext"); n != nil {
			note = n
		}
	}
	if note == nil || note.X < 72 || note.X > 110 {
		t.Errorf("endnote at %+v", note)
	}
}
