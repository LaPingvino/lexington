package cli

import (
	"testing"

	"github.com/LaPingvino/lexington/html"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/office"
	"github.com/LaPingvino/lexington/rules"
)

// -dualnames, -sideparen and -parenmerge reach every writer that lays a
// script out, not the PDF's alone.
func TestDualOptionsReachWriters(t *testing.T) {
	want := lex.DualOptions{Names: true, SideParen: true, ParenMerge: lex.ParenMergeSpeaker}
	for _, to := range []string{"html", "docx", "odt"} {
		w, err := createWriter(Options{To: to, DualNames: true, SideParen: true, ParenMerge: "speaker"}, rules.DefaultConf())
		if err != nil {
			t.Fatal(err)
		}
		var got lex.DualOptions
		switch w := w.(type) {
		case *html.HTMLWriter:
			got = w.Dual
		case *office.DOCXWriter:
			got = w.Dual
		case *office.ODTWriter:
			got = w.Dual
		}
		if got != want {
			t.Errorf("%s: %+v, want %+v", to, got, want)
		}
	}
	p, err := pdfWriter(Options{DualNames: true, SideParen: true, ParenMerge: "speaker"}, rules.DefaultConf())
	if err != nil {
		t.Fatal(err)
	}
	if !p.DualNames || !p.SideParen || p.ParenMerge != lex.ParenMergeSpeaker {
		t.Errorf("PDF: %v %v %v", p.DualNames, p.SideParen, p.ParenMerge)
	}
}
