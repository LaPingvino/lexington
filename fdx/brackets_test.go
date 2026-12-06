package fdx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/internal/formattest"
)

// TestPrintedBrackets: Final Draft has no Fountain notes: double brackets
// in its text are printed, written as they print and read back escaped;
// its script notes stay notes.
func TestPrintedBrackets(t *testing.T) {
	var b bytes.Buffer
	if err := (&FDXWriter{}).Write(&b, formattest.Read(formattest.Brackets)); err != nil {
		t.Fatal(err)
	}
	data := b.Bytes()
	back, err := ParseWithError(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	formattest.PrintedBrackets(t, data, back, true)
}

// TestBracketsSplitOverRuns: a "[[" over two runs of one look is one.
func TestBracketsSplitOverRuns(t *testing.T) {
	doc := `<?xml version="1.0" encoding="UTF-8" standalone="no" ?>
<FinalDraft DocumentType="Script" Template="No" Version="5">
<Content>
<Paragraph Type="Action"><Text>A [</Text><Text Font="Courier Final Draft">[cue]] and *stars*.</Text></Paragraph>
</Content>
</FinalDraft>`
	s, err := ParseWithError(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(formattest.Rows(s, nil), "\n"); !strings.Contains(got, `action: A \[[cue]] and \*stars\*.`) {
		t.Errorf("read as\n%s", got)
	}
}

// TestBracketsInSynopsis: a synopsis and a note keep their brackets as
// typed, read as no note there.
func TestBracketsInSynopsis(t *testing.T) {
	doc := `<?xml version="1.0" encoding="UTF-8" standalone="no" ?>
<FinalDraft DocumentType="Script" Template="No" Version="5">
<Content>
<Paragraph Type="Scene Heading"><SceneProperties><Summary>
<Paragraph><Text>Rain [[falls]].</Text></Paragraph>
</Summary></SceneProperties><Text>INT. HALL - DAY</Text></Paragraph>
<Paragraph Type="Summary"><Text>A [[cue]].</Text></Paragraph>
</Content>
</FinalDraft>`
	s, err := ParseWithError(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(formattest.Rows(s, nil), "\n")
	for _, want := range []string{"synopse: Rain [[falls]].", "synopse: A [[cue]]."} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}
