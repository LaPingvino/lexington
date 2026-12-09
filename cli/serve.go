package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/lexington/celtx"
	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/rules"
)

// CeltxRenderAddr is where serve --celtx-render listens by default: this
// computer only, on a port of its own (Celtx's celtx.server.render.selection).
const CeltxRenderAddr = "127.0.0.1:7290"

// maxCeltxBody is the largest script a render takes.
const maxCeltxBody = 64 << 20

// serveUsage is serve's help.
func serveUsage(w io.Writer) {
	fmt.Fprintf(w, "usage: %s --celtx-render [addr] (or %s serve --celtx-render [addr])\n"+
		"  Print Celtx 2.9's scripts as render.celtx.com did, at http://addr (default %s):\n"+
		"  POST /as/pdf the PDF, POST /as/html its pages in HTML (the print preview).\n"+
		"  A port alone (7290, :7290) is this computer's.\n", progName(), progName(), CeltxRenderAddr)
}

// serveMain runs serve: --celtx-render [addr], the server that stands
// in for render.celtx.com, which Celtx 2.9 sent its scripts to be
// printed to.
func serveMain(ctx context.Context, args []string) int {
	usage := func() { serveUsage(os.Stderr) }
	render, addr := false, ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, value, hasValue := strings.Cut(strings.TrimLeft(a, "-"), "=")
		switch {
		case strings.HasPrefix(a, "-") && name == "celtx-render":
			render = true
			if hasValue {
				addr = value
			}
		case strings.HasPrefix(a, "-") && (name == "h" || name == "help"):
			usage()
			return 0
		case !strings.HasPrefix(a, "-") && addr == "":
			addr = a
		default:
			fmt.Fprintf(os.Stderr, "serve: %q is not an option of serve\n", a)
			usage()
			return 2
		}
	}
	if !render {
		usage()
		return 2
	}
	if err := ServeCeltxRender(ctx, addr); err != nil {
		log.Print(err)
		return 1
	}
	return 0
}

// listenAddr is the address to listen at: addr, a port alone this
// computer's (127.0.0.1), "" CeltxRenderAddr.
func listenAddr(addr string) string {
	addr = strings.TrimSpace(addr)
	switch {
	case addr == "":
		return CeltxRenderAddr
	case !strings.Contains(addr, ":"):
		return "127.0.0.1:" + addr
	case strings.HasPrefix(addr, ":"):
		return "127.0.0.1" + addr
	}
	return addr
}

// ServeCeltxRender serves the Celtx render (CeltxRenderHandler) at addr
// (listenAddr) until ctx is done.
func ServeCeltxRender(ctx context.Context, addr string) error {
	addr = listenAddr(addr)
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	if host, _, err := net.SplitHostPort(l.Addr().String()); err == nil {
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
			log.Printf("Listening at %s: other computers can reach it too", l.Addr())
		}
	}
	srv := &http.Server{Handler: CeltxRenderHandler(), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 2 * time.Minute, IdleTimeout: time.Minute}
	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shut); err != nil {
			log.Printf("Stopping the server: %v", err)
		}
	}()
	log.Printf("Printing Celtx's scripts at http://%s (POST /as/pdf, /as/html); "+
		"in Celtx, celtx.server.render.selection = %s", l.Addr(), l.Addr())
	if err := srv.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// CeltxRenderHandler answers as render.celtx.com did: POST /as/pdf with a
// Celtx script's HTML (text/html, UTF-8) the PDF of it, POST /as/html its
// pages in HTML (pagedHTML), anything that fails a status not 2xx with
// what failed as plain text. One script is printed at a time.
func CeltxRenderHandler() http.Handler {
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.Error(w, "no such page: POST /as/pdf or /as/html", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintln(w, "Lexington prints Celtx's scripts here: POST /as/pdf, POST /as/html")
	})
	for _, kind := range []string{internal.FormatPDF, internal.FormatHTML} {
		mux.HandleFunc("/as/"+kind, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				w.Header().Set("Allow", http.MethodPost)
				http.Error(w, "POST the script's HTML", http.StatusMethodNotAllowed)
				return
			}
			data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCeltxBody))
			if err != nil {
				http.Error(w, "the script could not be read: "+err.Error(), http.StatusRequestEntityTooLarge)
				return
			}
			mu.Lock()
			out, err := RenderCeltx(r.Context(), data, kind == internal.FormatHTML)
			mu.Unlock()
			if err != nil {
				status := http.StatusInternalServerError
				if errors.Is(err, errNotCeltx) {
					status = http.StatusBadRequest
				}
				log.Printf("/as/%s: %v", kind, err)
				http.Error(w, err.Error(), status)
				return
			}
			ctype := "application/pdf"
			if kind == internal.FormatHTML {
				ctype = "text/html; charset=UTF-8"
			}
			w.Header().Set("Content-Type", ctype)
			w.Header().Set("Content-Length", fmt.Sprint(len(out)))
			if _, err := w.Write(out); err != nil {
				log.Printf("/as/%s: sending: %v", kind, err)
			}
		})
	}
	return mux
}

var errNotCeltx = errors.New("not a Celtx script: no Celtx paragraphs (<p class=\"sceneheading\">, …) in it")

// RenderCeltx prints a script Celtx sent (its HTML, or a project's zip)
// as Lexington prints a Celtx script, with its head's CX.* metas
// (celtxDefaults): the PDF, or with asHTML its pages in HTML (pagedHTML),
// the script's cursor in its place.
func RenderCeltx(ctx context.Context, data []byte, asHTML bool) ([]byte, error) {
	sent, err := readSent(data)
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	o, conf := sent.o, sent.conf
	s, err := filter(o, sent.rows)
	if err != nil {
		return nil, err
	}
	if err = titlePageFor(&o, conf, s); err != nil {
		return nil, err
	}
	if conf, err = printConf(o, conf); err != nil {
		return nil, err
	}
	w, err := createWriter(o, conf)
	if err != nil {
		return nil, err
	}
	pw, ok := w.(*pdf.PDFWriter)
	if !ok {
		return nil, errors.New("no PDF writer")
	}
	var d canvas.Drawing
	if asHTML {
		pw.Record = &d
	}
	out, err := pw.Render(s)
	if err != nil || !asHTML {
		return out, err
	}
	return pagedHTML(d, sent.title, sent.cursor), nil
}

// sentScript is a script Celtx sent, read: the options its head gives,
// the settings, its rows (each its number as its Source, to find it on
// the pages), its title and where its cursor is.
type sentScript struct {
	o      Options
	conf   rules.TOMLConf
	rows   lex.Screenplay
	title  string
	cursor cursorAt
}

func readSent(data []byte) (sentScript, error) {
	var sent sentScript
	o := Options{Input: "-", Output: "celtx.pdf", From: formatCeltx, To: internal.FormatPDF, in: data,
		noIncludes: true}
	if err := celtxDefaults(&o); err != nil {
		return sent, err
	}
	setDefaults(&o)
	conf := confOf(o)
	if _, ok := conf.Elements[o.Elements]; !ok {
		return sent, fmt.Errorf("no element settings %q", o.Elements)
	}
	p, err := celtx.Open(data)
	if err != nil {
		return sent, fmt.Errorf("%w: %v", errNotCeltx, err)
	}
	sc, err := p.Script("")
	if err != nil {
		return sent, err
	}
	rows, cur, err := p.ReadCursor(sc)
	if err != nil {
		return sent, fmt.Errorf("could not read the Celtx script: %w", err)
	}
	for i := range rows {
		rows[i].Source = i + 1
	}
	sent = sentScript{o: o, conf: conf, rows: rows, title: sc.Title}
	if cur.Row >= 0 && cur.Row < len(rows) {
		sent.cursor = cursorAt{line: cur.Row + 1, text: rows[cur.Row].Contents, letters: cur.Letters}
		text := string(lettersOf(rows[cur.Row].Contents))
		for j := range cur.Row {
			if string(lettersOf(rows[j].Contents)) == text {
				sent.cursor.same = append(sent.cursor.same, j+1)
			}
		}
	}
	return sent, nil
}
