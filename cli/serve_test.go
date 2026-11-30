package cli

import (
	"bytes"
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// post is the handler's answer to a POST of body to path.
func post(t *testing.T, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "text/html; charset=UTF-8")
	CeltxRenderHandler().ServeHTTP(rec, req)
	return rec
}

// longCeltx is celtxSent with enough scenes for several pages.
func longCeltx() string {
	var b strings.Builder
	for k := 0; k < 40; k++ {
		b.WriteString(`<p class="sceneheading">INT. ROOM - DAY</p>` + "\n" +
			`<p class="action">Rain on the window, again and again.</p>` + "\n" +
			`<p class="character">ANNA</p><p class="dialog">Not yet.</p>` + "\n")
	}
	return strings.Replace(celtxSent, "<body>\n", "<body>\n"+b.String(), 1)
}

// POST /as/pdf is the PDF of the script, as its head says (A4).
func TestCeltxRenderPDF(t *testing.T) {
	rec := post(t, "/as/pdf", celtxSent)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("%d %s: %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	if !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF")) || rec.Header().Get("Content-Length") == "" {
		t.Fatalf("no PDF: %.40q", rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("595.28")) {
		t.Error("the PDF is not on A4")
	}
}

// POST /as/html is the PDF's pages, each a div.page right under body, in
// CSS 2.1 alone; the cursor is kept, and changes nothing else.
func TestCeltxRenderHTML(t *testing.T) {
	script := longCeltx()
	rec := post(t, "/as/html", script)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("%d: %s", rec.Code, rec.Body.String())
	}
	page := rec.Body.String()
	body := page[strings.Index(page, "<body>")+len("<body>") : strings.Index(page, "</body>")]
	// the body's children: the pages only, none in another
	depth, pages := 0, 0
	for _, tag := range regexp.MustCompile(`</?div[^>]*>`).FindAllString(body, -1) {
		if strings.HasPrefix(tag, "</") {
			depth--
			continue
		}
		if depth == 0 {
			if !strings.HasPrefix(tag, `<div class="page"`) {
				t.Errorf("a child of body not a page: %s", tag)
			}
			pages++
		}
		if !strings.HasSuffix(tag, "/>") {
			depth++
		}
	}
	if !strings.HasPrefix(body, `<div class="page"`) || !strings.HasSuffix(body, "</div>") {
		t.Errorf("the body holds more than its pages: %.80q … %.80q", body, body[max(0, len(body)-80):])
	}
	pdfRec := post(t, "/as/pdf", script)
	n := len(regexp.MustCompile(`/Type\s*/Page[^s]`).FindAll(pdfRec.Body.Bytes(), -1))
	if pages != n || pages < 3 {
		t.Errorf("%d pages in HTML, %d in the PDF", pages, n)
	}
	for _, css3 := range []string{"flex", "grid", "var(", "--", "-inline", "-block", "calc(", "rgba(", "@font-face",
		"inset", "rem;", "vw", "vh;", "transform"} {
		if strings.Contains(page[:strings.Index(page, "<body>")], css3) || regexp.MustCompile(`style="[^"]*`+
			regexp.QuoteMeta(css3)).MatchString(page) {
			t.Errorf("CSS beyond 2.1: %q", css3)
		}
	}
	if strings.Count(page, `id="cursor"`) != 1 {
		t.Errorf("%d cursors", strings.Count(page, `id="cursor"`))
	}
	without := post(t, "/as/html", strings.Replace(script, `<span id="cursor"></span>`, "", 1)).Body.String()
	if strings.Contains(without, `id="cursor"`) {
		t.Error("a cursor in a script with none")
	}
	cursor := regexp.MustCompile(`<span id="cursor"[^>]*></span>`)
	if cursor.ReplaceAllString(page, "") != without {
		t.Error("the pages with the cursor differ from those without")
	}
}

// The cursor goes where its letter is drawn: in its row, at its end, or
// for an empty paragraph's at the start of the next.
func TestCursorPlaced(t *testing.T) {
	at := `A biscuit tin on the <span id="cursor"></span>counter.`
	for _, c := range []struct {
		html string
		x    float64
	}{
		{at, 108 + 21*7.2}, // the action's 1.5 inches, 7.2 points a letter
		{`A biscuit tin on the counter.<span id="cursor"></span>`, 108 + 29*7.2},
		{`A biscuit tin on the counter.</p><p class="action"><span id="cursor"></span>`, 262}, // at ANNA
	} {
		script := strings.Replace(celtxSent, at, c.html, 1)
		rec := post(t, "/as/html", script)
		re := regexp.MustCompile(`<span id="cursor" style="left: ([\d.]+)pt; top: ([\d.]+)pt;">`)
		m := re.FindStringSubmatch(rec.Body.String())
		if m == nil {
			t.Fatalf("no cursor in\n%s", rec.Body.String())
		}
		if x, err := strconv.ParseFloat(m[1], 64); err != nil || math.Abs(x-c.x) > 1 {
			t.Errorf("%s: the cursor at %spt, not %spt", c.html, m[1], pt(c.x))
		}
	}
}

// A cursor in a line of the same text as one before it on its page goes
// to its own line, not the first.
func TestCursorSameText(t *testing.T) {
	script := strings.Replace(celtxSent, `<p class="action">The tin is full again.</p>`,
		`<p class="action">Rain.</p><p class="action">Rain.</p><p class="action">Ra<span id="cursor"></span>in.</p>`, 1)
	script = strings.Replace(script, `<span id="cursor"></span>counter`, "counter", 1)
	page := post(t, "/as/html", script).Body.String()
	var tops []string
	for _, m := range regexp.MustCompile(`top: ([\d.]+)pt; font-size: 12pt;">Rain\.<`).FindAllStringSubmatch(page, -1) {
		tops = append(tops, m[1])
	}
	m := regexp.MustCompile(`<span id="cursor" style="left: [\d.]+pt; top: ([\d.]+)pt;">`).FindStringSubmatch(page)
	if len(tops) != 3 || m == nil || m[1] != tops[2] {
		t.Errorf("the cursor at top %v; the lines at %v", m, tops)
	}
}

// What is not a Celtx script, a wrong method or page, is no 2xx, with a
// short text.
func TestCeltxRenderErrors(t *testing.T) {
	rec := post(t, "/as/pdf", "INT. HOUSE - DAY\n\nRain.")
	if rec.Code != http.StatusBadRequest || rec.Body.Len() == 0 {
		t.Errorf("not Celtx's: %d %q", rec.Code, rec.Body.String())
	}
	if doc := post(t, "/as/doc", celtxSent); doc.Code != http.StatusNotFound {
		t.Errorf("/as/doc: %d", doc.Code)
	}
	rec = httptest.NewRecorder()
	CeltxRenderHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/as/pdf", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /as/pdf: %d", rec.Code)
	}
}

func TestListenAddr(t *testing.T) {
	for in, want := range map[string]string{"": CeltxRenderAddr, "8000": "127.0.0.1:8000", ":8000": "127.0.0.1:8000",
		"0.0.0.0:80": "0.0.0.0:80", "localhost:9": "localhost:9"} {
		if got := listenAddr(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// The server stops when its context does.
func TestServeStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- ServeCeltxRender(ctx, "127.0.0.1:0") }()
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// A script sent reads no file of the server's computer.
func TestCeltxRenderNoIncludes(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret.fountain")
	if err := os.WriteFile(secret, []byte("PRIVATE WORDS\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	script := strings.Replace(celtxSent, "The tin is full again.", "{{INCLUDE: "+secret+"}}", 1)
	if page := post(t, "/as/html", script).Body.String(); strings.Contains(page, "PRIVATE") {
		t.Error("the include was read")
	}
}
