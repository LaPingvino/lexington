package pdfin

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/text/language"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// OCR recognises the text of a scanned page: an image in, hOCR out (the
// HTML with each word's box that Tesseract writes).
type OCR interface {
	HOCR(ctx context.Context, img image.Image) (string, error)
}

// ResolutionOCR is an OCR that can be told a scan's resolution, in pixels
// per inch. Tesseract guesses it otherwise, from the letters, and a guess
// too high takes small words for specks: a scene number alone in the
// margin is lost.
type ResolutionOCR interface {
	OCR
	HOCRAt(ctx context.Context, img image.Image, dpi float64) (string, error)
}

// hocrOf is img's hOCR, read at dpi if ocr can be told it.
func hocrOf(ctx context.Context, ocr OCR, img image.Image, dpi float64) (string, error) {
	if r, ok := ocr.(ResolutionOCR); ok && dpi > 0 {
		return r.HOCRAt(ctx, img, dpi)
	}
	return ocr.HOCR(ctx, img)
}

// Options for reading a PDF.
type Options struct {
	// RevisionOrder is the order of the revision sets (a key of
	// lex.RevisionSequences, "" the WGA's) ReadRevisions sorts the sets of
	// one day by and takes the set of a mark from when the PDF names none.
	RevisionOrder string
	// RevisionOrders are orders of one's own by key (a settings file's),
	// one named as a built-in taking its place.
	RevisionOrders map[string]lex.RevisionSequence
	// OCR reads pages without text (a scanned script); without it such
	// a PDF is an error.
	OCR OCR
	// OCRText has OCR read the scanned pages that carry a text layer too
	// (a poor OCR's, made with the scan: see GarbledPages), in place of
	// it; a page OCR cannot read keeps its layer.
	OCRText bool
	// Progress, if set, is told how many of the pages are read.
	Progress func(done, pages int)
	// Skipped, if set, is told of a page that could not be read (a broken
	// stream, a scan in a format that cannot be decoded); the script is
	// read without it.
	Skipped func(page int, err error)
	// Context, if set, stops the reading when it is done (a Cancel
	// button): reading returns its error.
	Context context.Context
	// MaxPages, if more than 0, reads only the first so many pages: enough
	// to tell what a PDF is (a title page and the pages after it) without
	// reading a whole book.
	MaxPages int
	// Scenes are the words scene headings start with in the script's
	// language (Lexington's settings: Scenes["ru"]); nil is English.
	Scenes []string
	// Extensions are a cue's extensions in the script's language
	// (Lexington's settings: Language("ru").Extensions), English's too:
	// what OCR misreads on a cue's line is put right to the nearest.
	Extensions []string
	// ParenMerge is when a parenthetical centred across a speech's two
	// columns (a speech and its translation side by side) goes to both
	// sides of the dual dialogue it is read as: "" or never, the first
	// side only.
	ParenMerge lex.ParenMerge
	// ImportNotes writes the readings in doubt into the script as notes
	// (lex.Doubt: "[[import proper-noun: … — \"jews\" → \"Jews\"]]"),
	// for the writer to decide (fountain.Doubts, fountain.ApplyDoubt).
	ImportNotes bool
	// Pattern is the heading pattern the PDF's format printed its scene
	// headings by (rules.Format.ScenePattern: "{n}. {io} {place}.
	// {time}."), when it is known: a heading that reads by it comes back
	// as the script has it (rules.Language.Unprinted: INT. HOUSE - NIGHT
	// #12#), read in Language (the zero Language: English). A number
	// the format gave a heading without one comes back as its own.
	Pattern  string
	Language rules.Language
}

// Tesseract is the tesseract program as OCR, for -l Language ("eng"
// if empty).
type Tesseract struct {
	Path     string
	Language string
}

// InstalledTesseract is the tesseract program if it is installed.
func InstalledTesseract() (*Tesseract, bool) {
	path, err := exec.LookPath("tesseract")
	if err != nil {
		return nil, false
	}
	return &Tesseract{Path: path}, true
}

// UseLanguage makes t read lang (a language tag: "he", "zh-Hans",
// "sr-Latn", or Tesseract's own name for it: "heb"), with English for the
// Latin in it, if its data is installed; it reports whether it is.
func (t *Tesseract) UseLanguage(lang string) bool {
	for _, code := range t.installed() {
		if code == lang || tesseractTag(code) == lang {
			t.Language = code
			if code != "eng" {
				t.Language += "+eng"
			}
			return true
		}
	}
	return false
}

// Languages are the languages t has the data for, as language tags ("he",
// "zh-Hans", "sr-Latn"): every one Tesseract can read, whatever the
// script's format or Lexington's scene headings know, as a script in any
// format can be in any language. Tesseract's vertical, historical and
// special data (osd, equ, chi_sim_vert, ita_old) are left out.
func (t *Tesseract) Languages() []string {
	seen := map[string]bool{}
	var langs []string
	for _, code := range t.installed() {
		if tag := tesseractTag(code); tag != "" && !seen[tag] {
			seen[tag] = true
			langs = append(langs, tag)
		}
	}
	sort.Strings(langs)
	return langs
}

// installed are the names of the languages whose data t has ("eng",
// "chi_sim"), as tesseract --list-langs gives them.
func (t *Tesseract) installed() []string {
	out, err := exec.Command(t.Path, "--list-langs").Output()
	if err != nil {
		return nil
	}
	var codes []string
	for _, l := range strings.Fields(string(out)) {
		// the list's heading ("List of available languages in …:")
		if strings.HasSuffix(l, ":") || strings.Contains(l, " ") {
			continue
		}
		codes = append(codes, l)
	}
	return codes
}

// tesseractTag is the language tag of Tesseract's name for a language's
// data: "heb" he, "chi_sim" zh-Hans, "srp_latn" sr-Latn, "deu_latf"
// de-Latf; "" for data that is no language to pick (osd, equ, script/…,
// vertical and historical variants).
func tesseractTag(code string) string {
	switch code {
	case "chi_sim":
		return "zh-Hans"
	case "chi_tra":
		return "zh-Hant"
	case "osd", "equ":
		return ""
	}
	if strings.Contains(code, "/") || strings.HasSuffix(code, "_vert") || strings.HasSuffix(code, "_old") {
		return ""
	}
	base, script, _ := strings.Cut(code, "_")
	b, err := language.ParseBase(base)
	if err != nil {
		return ""
	}
	tag := b.String()
	if script != "" {
		s, err := language.ParseScript(script)
		if err != nil {
			return ""
		}
		tag += "-" + s.String()
	}
	// canonical: he, not the deprecated iw
	return language.Make(tag).String()
}

func (t *Tesseract) HOCR(ctx context.Context, img image.Image) (string, error) {
	return t.HOCRAt(ctx, img, 0)
}

// HOCRAt is HOCR of an image of dpi pixels per inch (0: not known).
func (t *Tesseract) HOCRAt(ctx context.Context, img image.Image, dpi float64) (string, error) {
	data, err := pngOf(img)
	if err != nil {
		return "", err
	}
	lang := t.Language
	if lang == "" {
		lang = "eng"
	}
	args := []string{"stdin", "stdout", "-l", lang}
	if dpi > 0 {
		args = append(args, "--dpi", strconv.Itoa(int(math.Round(dpi))))
	}
	cmd := exec.CommandContext(ctx, t.Path, append(args, "hocr")...)
	// one thread: tesseract's OpenMP threads wait for each other spinning,
	// and on a busy machine a page took a hundred seconds where one thread
	// takes four (unless the caller says otherwise)
	if _, set := os.LookupEnv("OMP_THREAD_LIMIT"); !set {
		cmd.Env = append(os.Environ(), "OMP_THREAD_LIMIT=1")
	}
	cmd.Stdin = bytes.NewReader(data)
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("tesseract: %v: %s", err, strings.TrimSpace(errs.String()))
	}
	return out.String(), nil
}

func encodePNG(w io.Writer, img image.Image) error { return png.Encode(w, img) }

var (
	hocrLine = regexp.MustCompile(`class=['"]ocr_(?:line|caption|header|textfloat)['"][^>]*title=['"]bbox (\d+) (\d+) (\d+) (\d+)([^'"]*)`)
	hocrSize = regexp.MustCompile(`x_size ([0-9.]+)`)
	hocrWord = regexp.MustCompile(`(?s)class=['"]ocrx_word['"][^>]*title=['"]bbox (\d+) (\d+) (\d+) (\d+)[^'"]*['"][^>]*>(.*?)</span>`)
	hocrTags = regexp.MustCompile(`<[^>]*>`)
)

type box struct {
	x0, y0, x1, y1 float64
	text           string
}

// hocrLines are the lines of an OCRed page, as if printed: each word's
// position in inches, words close together in one run. dpi is the
// image's pixels per inch.
func hocrLines(page int, hocr string, dpi float64) []line {
	// the words, each in the line whose box comes before it
	lineAt := hocrLine.FindAllStringSubmatchIndex(hocr, -1)
	// each line's font size, in points: Tesseract's x_size, the line's
	// height (the words' own boxes vary with their letters, too much)
	sizes := make([]float64, len(lineAt)+1)
	tops, bottoms := make([]float64, len(lineAt)), make([]float64, len(lineAt))
	for i, m := range lineAt {
		if sm := hocrSize.FindStringSubmatch(hocr[m[10]:m[11]]); sm != nil {
			v, _ := strconv.ParseFloat(sm[1], 64)
			sizes[i] = v / dpi * 72
		}
		y0, _ := strconv.Atoi(hocr[m[4]:m[5]])
		y1, _ := strconv.Atoi(hocr[m[8]:m[9]])
		tops[i], bottoms[i] = float64(y0)/dpi, float64(y1)/dpi
	}
	var lines [][]box
	var lineSizes []float64
	var apart [][]box // words of a line that stand elsewhere on the page
	var apartSizes []float64
	for _, m := range hocrWord.FindAllStringSubmatchIndex(hocr, -1) {
		n := 0
		for n < len(lineAt) && lineAt[n][0] < m[0] {
			n++
		}
		for len(lines) < n {
			lines = append(lines, nil)
			lineSizes = append(lineSizes, sizes[len(lines)-1])
		}
		text := strings.TrimSpace(html.UnescapeString(hocrTags.ReplaceAllString(hocr[m[10]:m[11]], "")))
		if text == "" {
			continue
		}
		num := func(i int) float64 { v, _ := strconv.Atoi(hocr[m[i]:m[i+1]]); return float64(v) / dpi }
		b := box{num(2), num(4), num(6), num(8), text}
		if n == 0 {
			lines = append(lines, nil)
			lineSizes = append(lineSizes, 0)
			n = 1
		}
		// Tesseract puts what stands in a column of its own in one line,
		// however far apart (the scene numbers in a margin, a page
		// apart): a word off its line's height is a line of its own
		if n <= len(lineAt) {
			top, bottom := tops[n-1], bottoms[n-1]
			if mid := (b.y0 + b.y1) / 2; mid < top || mid > bottom {
				apart = append(apart, []box{b})
				apartSizes = append(apartSizes, sizes[n-1])
				continue
			}
		}
		lines[n-1] = append(lines[n-1], b)
	}
	lines = append(lines, apart...)
	lineSizes = append(lineSizes, apartSizes...)
	var out []line
	for li, ws := range lines {
		if len(ws) == 0 {
			continue
		}
		sort.Slice(ws, func(i, j int) bool { return ws[i].x0 < ws[j].x0 })
		// a character's width, from the words: a gap of several is
		// another run (a scene number, the second column)
		chars, width := 0, 0.0
		for _, w := range ws {
			chars += len([]rune(w.text))
			width += w.x1 - w.x0
		}
		cw := width / float64(max(chars, 1))
		var runs []run
		bottom := 0.0
		for _, w := range ws {
			bottom = max(bottom, w.y1)
			if n := len(runs); n > 0 && w.x0-runs[n-1].End < 3*cw {
				runs[n-1].Text += " " + w.text
				runs[n-1].End = w.x1
				continue
			}
			runs = append(runs, run{X: w.x0, End: w.x1, Text: w.text, Size: lineSizes[li]})
		}
		out = append(out, line{Page: page, Y: bottom, Runs: runs, ocr: true})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Y < out[j].Y })
	// Tesseract makes lines of their own of what stands apart on one
	// line (scene numbers in the margins, dual dialogue's columns)
	var merged []line
	for _, l := range out {
		// (a margin's scene number can sit a little off the line)
		if n := len(merged); n > 0 && l.Y-merged[n-1].Y < 0.1 {
			m := &merged[n-1]
			m.Runs = append(m.Runs, l.Runs...)
			sort.SliceStable(m.Runs, func(i, j int) bool { return m.Runs[i].X < m.Runs[j].X })
			m.Y = max(m.Y, l.Y)
			continue
		}
		merged = append(merged, l)
	}
	return merged
}
