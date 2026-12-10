package pdfin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/lekhan"
	"github.com/LaPingvino/inquire/pdfread"
	"github.com/LaPingvino/inquire/typeset"

	"github.com/LaPingvino/lexington/mddoc"
)

// readProse is a Markdown document's PDF (mddoc's, through InQuire's
// typesetter) read back by Pages: its lines, page by page, and how many
// pages were drawn.
func readProse(t *testing.T, md string, titlePage []string) (lines []string, pages, drawn int) {
	t.Helper()
	data, drawing, err := mddoc.Setup{Paper: "a5"}.PDF(md, "", titlePage, typeset.PDFFonts{})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "doc.pdf")
	if werr := os.WriteFile(file, data, 0o644); werr != nil {
		t.Fatal(werr)
	}
	read, err := pdfread.Pages(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range read {
		for _, l := range p {
			lines = append(lines, strings.TrimSpace(l.Text))
		}
	}
	return lines, len(read), len(drawing.Pages)
}

// The import reads a prose PDF back as written: a page for each drawn,
// its text in order.
func TestProsePDF(t *testing.T) {
	md := "# The Lighthouse Keeper\n\n## One\n\nThe wind came in from the *west*, and the rain followed it **hard**.\n\n" +
		"- a brass compass\n  1. read once\n\n> The sea gives back what it takes.\n\n" +
		"```\nfunc light() {\n\treturn \"on\"\n}\n```\n\n| Room | Things |\n| --- | --- |\n| Kitchen | a kettle, two cups |\n"
	lines, pages, drawn := readProse(t, md, []string{"The Lighthouse Keeper", "A. Writer"})
	if pages != drawn || pages < 2 {
		t.Fatalf("%d pages in the PDF, %d drawn", pages, drawn)
	}
	all := strings.Join(strings.Fields(strings.Join(lines, "\n")), " ")
	for _, want := range []string{"The Lighthouse Keeper A. Writer",
		"The wind came in from the west, and the rain followed it hard.", "• a brass compass", "1. read once",
		"The sea gives back what it takes.", "func light() {", `return "on"`, "Room Things", "Kitchen a kettle, two cups"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
}

// Devanagari in a prose PDF (shaped by InQuire's canvas) reads back as
// written, and a word too long for its line is broken between clusters.
func TestProsePDFDevanagari(t *testing.T) {
	long := "लम्बाशब्द" + strings.Repeat("क्षत्रियकृष्णश्रद्धाज्ञान", 6)
	md := "# हिन्दी में कहानी\n\n" +
		"क्षत्रिय किसान ने **धर्म** और *श्रद्धा* से ज्ञान पाया। कृष्ण की ट्रेन आई, र्\u200dय भी।\n\n" +
		"> हिन्दी की *कविता* माँ के लिए।\n\n" + long + "\n"
	lines, _, _ := readProse(t, md, nil)
	all := strings.Join(strings.Fields(strings.Join(lines, "\n")), " ")
	for _, want := range []string{"हिन्दी में कहानी", "क्षत्रिय किसान ने धर्म और श्रद्धा से ज्ञान पाया।",
		"कृष्ण की ट्रेन आई, र्\u200dय भी।", "हिन्दी की कविता माँ के लिए।"} {
		if !strings.Contains(all, want) {
			t.Errorf("read back without %q:\n%s", want, strings.Join(lines, "\n"))
		}
	}
	var parts []string
	for _, l := range lines {
		if strings.HasPrefix(l, "लम्बा") || len(parts) > 0 && len(strings.Join(parts, "")) < len(long) {
			parts = append(parts, l)
		}
	}
	if len(parts) < 2 || strings.Join(parts, "") != long {
		t.Errorf("the long word read back as %q", parts)
	}
	for i := 1; i < len(parts); i++ {
		a, b := []rune(parts[i-1]), []rune(parts[i])
		if lekhan.Joins(a[len(a)-1], b[0]) {
			t.Errorf("the long word broken inside a cluster: %q | %q", parts[i-1], parts[i])
		}
	}
}
