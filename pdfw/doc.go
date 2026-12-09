// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

// Package pdfw writes PDF files: pages of text, paths and pictures,
// with fonts embedded and subset (TrueType and CFF/OpenType, as Type0
// CID fonts with a ToUnicode map, so that text copies and searches as
// written), links, an outline, page labels, metadata and, when asked,
// the structure a screen reader reads (tagged PDF: headings,
// paragraphs, lists, tables, figures with their alternative text, in
// reading order, with the document's language).
//
// It is self-contained: it knows nothing of the programs that use it.
// Lengths are in points (1/72 inch); a page's coordinates have their
// origin at its top left corner, y growing downwards, as a layout
// thinks of a page (the PDF's own, from the bottom left, are written
// for it).
package pdfw

import (
	"bytes"
	"compress/zlib"
	"crypto/md5"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// Document is a PDF being made: its pages, fonts, pictures and the rest,
// written out by Write. A Document is not safe for use by several
// goroutines at once.
type Document struct {
	// Info is the document's information dictionary (and XMP metadata).
	Info Info
	// Lang is the document's natural language, a BCP 47 tag ("en", "ar"):
	// what a screen reader speaks it in.
	Lang string
	// Compress compresses the streams (on by New).
	Compress bool
	// CompressLevel is zlib's level for the streams (zlib.DefaultCompression by New).
	CompressLevel int
	// PageLayout and PageMode as the PDF names them ("", "OneColumn",
	// "UseOutlines"); "" leaves them out. PageMode is UseOutlines when
	// the document has an outline and it is not set.
	PageLayout, PageMode string

	pages    []*Page
	fonts    []*Font
	stdFonts []*StdFont
	images   []*Image
	outline  []outlineItem
	labels   []PageLabel
	gstates  map[gstateKey]string
	gsOrder  []gstateKey
	structs  *StructTree
	removed  map[*Page]bool
	nextFont int
}

// Info is a document's metadata.
type Info struct {
	Title, Author, Subject, Keywords, Creator, Producer string
	// CreationDate and ModDate: zero leaves them out (a document made
	// twice is then the same, byte for byte).
	CreationDate, ModDate time.Time
}

// New is an empty document, its streams compressed.
func New() *Document {
	return &Document{Compress: true, CompressLevel: zlib.DefaultCompression, gstates: map[gstateKey]string{}}
}

// Pages are the document's pages, in order.
func (d *Document) Pages() []*Page { return d.pages }

// AddPage adds a page w by h points at the end.
func (d *Document) AddPage(w, h float64) *Page {
	p := &Page{doc: d, W: w, H: h, index: len(d.pages)}
	d.pages = append(d.pages, p)
	return p
}

// RemovePages takes out of the document the pages keep says no to (by
// their index, from 0): they are not written, and links and outline
// entries to them go.
func (d *Document) RemovePages(keep func(i int) bool) {
	if d.removed == nil {
		d.removed = map[*Page]bool{}
	}
	for i, p := range d.pages {
		if !keep(i) {
			d.removed[p] = true
		}
	}
}

// writer writes the PDF's objects and keeps their offsets.
type writer struct {
	d       *Document
	buf     bytes.Buffer
	offsets []int // by object number; 0: not written
}

// alloc is a new object's number.
func (w *writer) alloc() int {
	w.offsets = append(w.offsets, 0)
	return len(w.offsets) - 1
}

// obj starts object n.
func (w *writer) obj(n int, dict string) {
	w.offsets[n] = w.buf.Len()
	fmt.Fprintf(&w.buf, "%d 0 obj\n%s\nendobj\n", n, dict)
}

// stream writes object n, a stream of data with the dictionary's
// entries dict (without << >>), compressed if the document compresses
// and the data is not compressed already (filtered).
func (w *writer) stream(n int, dict string, data []byte, filtered bool) {
	if w.d.Compress && !filtered && len(data) > 0 {
		var z bytes.Buffer
		zw, err := zlib.NewWriterLevel(&z, w.d.CompressLevel)
		if err != nil {
			zw = zlib.NewWriter(&z)
		}
		_, werr := zw.Write(data)
		cerr := zw.Close()
		if werr == nil && cerr == nil && z.Len() < len(data) {
			data = z.Bytes()
			dict = "/Filter /FlateDecode " + dict
		}
	}
	w.offsets[n] = w.buf.Len()
	fmt.Fprintf(&w.buf, "%d 0 obj\n<< %s/Length %d >>\nstream\n", n, dict, len(data))
	w.buf.Write(data)
	w.buf.WriteString("\nendstream\nendobj\n")
}

func ref(n int) string { return strconv.Itoa(n) + " 0 R" }

// Write writes the PDF to out.
func (d *Document) Write(out io.Writer) error {
	w := &writer{d: d, offsets: []int{0}}
	w.buf.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	pages := d.written()
	catalog, pagesObj := w.alloc(), w.alloc()
	gs := w.number(pages)
	var structRoot int
	if d.structs != nil {
		structRoot = w.alloc()
		d.structs.number(w)
	}
	kids := make([]string, len(pages))
	for i, p := range pages {
		kids[i] = ref(p.obj)
		w.page(p, pagesObj, gs)
	}
	w.obj(pagesObj, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pages)))
	if err := w.resources(gs); err != nil {
		return err
	}
	w.obj(catalog, w.catalog(pages, pagesObj, structRoot))
	info := w.alloc()
	w.obj(info, d.Info.dict())

	// the cross-reference table
	xref := w.buf.Len()
	fmt.Fprintf(&w.buf, "xref\n0 %d\n0000000000 65535 f \n", len(w.offsets))
	for _, off := range w.offsets[1:] {
		fmt.Fprintf(&w.buf, "%010d 00000 n \n", off)
	}
	id := md5.Sum(w.buf.Bytes())
	fmt.Fprintf(&w.buf, "trailer\n<< /Size %d /Root %s /Info %s /ID [<%x> <%x>] >>\nstartxref\n%d\n%%%%EOF\n",
		len(w.offsets), ref(catalog), ref(info), id, id, xref)
	_, err := out.Write(w.buf.Bytes())
	return err
}

// written are the pages written: those not removed (a blank Letter page
// if none is).
func (d *Document) written() []*Page {
	pages := make([]*Page, 0, len(d.pages))
	for _, p := range d.pages {
		if !d.removed[p] {
			pages = append(pages, p)
		}
	}
	if len(pages) == 0 {
		pages = append(pages, &Page{doc: d, W: 612, H: 792})
	}
	return pages
}

// number gives the pages, fonts, pictures and graphics states their
// objects; the graphics states' by their resource names.
func (w *writer) number(pages []*Page) map[string]int {
	d := w.d
	for _, p := range pages {
		p.obj = w.alloc()
	}
	for _, f := range d.fonts {
		f.obj = 0
		if f.used() {
			f.obj = w.alloc()
		}
	}
	for _, f := range d.stdFonts {
		f.obj = w.alloc()
	}
	for _, im := range d.images {
		im.obj = w.alloc()
	}
	gs := map[string]int{}
	for _, k := range d.gsOrder {
		gs[d.gstates[k]] = w.alloc()
	}
	return gs
}

// resources writes the fonts, pictures and graphics states.
func (w *writer) resources(gs map[string]int) error {
	d := w.d
	for _, f := range d.fonts {
		if f.obj != 0 {
			if err := f.write(w); err != nil {
				return err
			}
		}
	}
	for _, f := range d.stdFonts {
		f.write(w)
	}
	for _, im := range d.images {
		im.write(w)
	}
	for _, k := range d.gsOrder {
		w.obj(gs[d.gstates[k]], k.dict())
	}
	return nil
}

// catalog writes what the catalog refers to (outline, structure,
// metadata) and is the catalog.
func (w *writer) catalog(pages []*Page, pagesObj, structRoot int) string {
	d := w.d
	var cat strings.Builder
	fmt.Fprintf(&cat, "<< /Type /Catalog /Pages %s", ref(pagesObj))
	mode := d.PageMode
	if o := w.outlines(pages); o != 0 {
		fmt.Fprintf(&cat, " /Outlines %s", ref(o))
		if mode == "" {
			mode = "UseOutlines"
		}
	}
	for _, e := range []struct{ k, v string }{{"PageMode", mode}, {"PageLayout", d.PageLayout}} {
		if e.v != "" {
			fmt.Fprintf(&cat, " /%s /%s", e.k, e.v)
		}
	}
	if l := w.pageLabels(pages); l != "" {
		fmt.Fprintf(&cat, " /PageLabels %s", l)
	}
	if d.Lang != "" {
		fmt.Fprintf(&cat, " /Lang %s", textString(d.Lang))
	}
	if d.structs != nil {
		d.structs.write(w, structRoot, pages)
		fmt.Fprintf(&cat, " /StructTreeRoot %s /MarkInfo << /Marked true >>", ref(structRoot))
	}
	if d.Info.Title != "" {
		cat.WriteString(" /ViewerPreferences << /DisplayDocTitle true >>")
	}
	if d.structs != nil || d.Info.Title != "" {
		meta := w.alloc()
		w.stream(meta, "/Type /Metadata /Subtype /XML ", d.xmp(), true)
		fmt.Fprintf(&cat, " /Metadata %s", ref(meta))
	}
	cat.WriteString(" >>")
	return cat.String()
}

func (i Info) dict() string {
	var b strings.Builder
	b.WriteString("<<")
	for _, e := range []struct{ k, v string }{
		{"Title", i.Title}, {"Author", i.Author}, {"Subject", i.Subject},
		{"Keywords", i.Keywords}, {"Creator", i.Creator}, {"Producer", i.Producer},
	} {
		if e.v != "" {
			fmt.Fprintf(&b, " /%s %s", e.k, textString(e.v))
		}
	}
	if !i.CreationDate.IsZero() {
		fmt.Fprintf(&b, " /CreationDate %s", literal(pdfDate(i.CreationDate)))
	}
	if !i.ModDate.IsZero() {
		fmt.Fprintf(&b, " /ModDate %s", literal(pdfDate(i.ModDate)))
	}
	b.WriteString(" >>")
	return b.String()
}

func pdfDate(t time.Time) string {
	s := t.Format("20060102150405")
	_, off := t.Zone()
	if off == 0 {
		return "D:" + s + "Z"
	}
	sign := '+'
	if off < 0 {
		sign, off = '-', -off
	}
	return fmt.Sprintf("D:%s%c%02d'%02d'", s, sign, off/3600, off%3600/60)
}

// xmp is the document's XMP metadata: its title and the rest, and that
// it is tagged for PDF/UA when it is.
func (d *Document) xmp() []byte {
	var b strings.Builder
	b.WriteString(`<?xpacket begin="` + "\ufeff" + `" id="W5M0MpCehiHzreSzNTczkc9d"?>` + "\n")
	b.WriteString(`<x:xmpmeta xmlns:x="adobe:ns:meta/">` +
		`<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">` + "\n")
	b.WriteString(`<rdf:Description rdf:about="" xmlns:dc="http://purl.org/dc/elements/1.1/" ` +
		`xmlns:pdf="http://ns.adobe.com/pdf/1.3/" xmlns:xmp="http://ns.adobe.com/xap/1.0/" ` +
		`xmlns:pdfuaid="http://www.aiim.org/pdfua/ns/id/">` + "\n")
	b.WriteString("<dc:format>application/pdf</dc:format>\n")
	i := d.Info
	alt := `<rdf:Alt><rdf:li xml:lang="x-default">%s</rdf:li></rdf:Alt>`
	for _, e := range []struct{ format, v string }{
		{"<dc:title>" + alt + "</dc:title>", i.Title},
		{"<dc:creator><rdf:Seq><rdf:li>%s</rdf:li></rdf:Seq></dc:creator>", i.Author},
		{"<dc:description>" + alt + "</dc:description>", i.Subject},
		{"<dc:language><rdf:Bag><rdf:li>%s</rdf:li></rdf:Bag></dc:language>", d.Lang},
		{"<pdf:Keywords>%s</pdf:Keywords>", i.Keywords},
		{"<pdf:Producer>%s</pdf:Producer>", i.Producer},
		{"<xmp:CreatorTool>%s</xmp:CreatorTool>", i.Creator},
		{"<xmp:CreateDate>%s</xmp:CreateDate>", xmpDate(i.CreationDate)},
		{"<xmp:ModifyDate>%s</xmp:ModifyDate>", xmpDate(i.ModDate)},
	} {
		if e.v != "" {
			fmt.Fprintf(&b, e.format+"\n", xmlEscape(e.v))
		}
	}
	if d.structs != nil {
		b.WriteString("<pdfuaid:part>1</pdfuaid:part>\n")
	}
	b.WriteString("</rdf:Description></rdf:RDF></x:xmpmeta>\n<?xpacket end=\"w\"?>")
	return []byte(b.String())
}

func xmpDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

func xmlEscape(s string) string {
	return strings.NewReplacer("<", "&lt;", ">", "&gt;", "&", "&amp;").Replace(s)
}

// textString is s as a PDF text string: PDFDocEncoding's ASCII as it
// is, anything else in UTF-16BE with its byte order mark.
func textString(s string) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 || s[i] < 0x20 && s[i] != '\n' && s[i] != '\t' {
			ascii = false
			break
		}
	}
	if ascii {
		return literal(s)
	}
	var b bytes.Buffer
	b.WriteString("\xfe\xff")
	for _, u := range utf16.Encode([]rune(s)) {
		b.WriteByte(byte(u >> 8))
		b.WriteByte(byte(u))
	}
	return literal(b.String())
}

// literal is s as a PDF literal string (bytes as they are).
func literal(s string) string {
	var b strings.Builder
	b.WriteByte('(')
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '(', ')', '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case '\r':
			b.WriteString(`\r`)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte(')')
	return b.String()
}

// TextString is s as a PDF text string (for marked content properties
// written as they are: Page.BeginMarked).
func TextString(s string) string { return textString(s) }

// num is a number as the PDF writes it: up to three decimals, no
// trailing zeros.
func num(f float64) string {
	s := strconv.FormatFloat(f, 'f', 3, 64)
	if strings.IndexByte(s, '.') >= 0 {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		s = "0"
	}
	return s
}

// pos is a position or length in a page's content: in hundredths of a
// point, as fixed as PDF writers have long written them.
func pos(f float64) string {
	s := strconv.FormatFloat(f, 'f', 2, 64)
	if s == "-0.00" {
		s = "0.00"
	}
	return s
}

// name is s as a PDF name.
func name(s string) string {
	var b strings.Builder
	b.WriteByte('/')
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '!' || c > '~' || strings.IndexByte("#()<>[]{}/%", c) >= 0 {
			fmt.Fprintf(&b, "#%02X", c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// gstateKey is a graphics state's settings (SetAlpha).
type gstateKey struct {
	fill, stroke float64
	blend        string
}

func (k gstateKey) dict() string {
	s := fmt.Sprintf("<< /Type /ExtGState /ca %s /CA %s", num(k.fill), num(k.stroke))
	if k.blend != "" {
		s += " /BM " + name(k.blend)
	}
	return s + " >>"
}

// gstate is the resource name of a graphics state.
func (d *Document) gstate(k gstateKey) string {
	if n, ok := d.gstates[k]; ok {
		return n
	}
	n := "GS" + strconv.Itoa(len(d.gsOrder)+1)
	d.gstates[k] = n
	d.gsOrder = append(d.gsOrder, k)
	return n
}

// sortedKeys are a map's keys in order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
