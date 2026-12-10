package pdfin

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/pdfread"

	"github.com/LaPingvino/lexington/lex"
)

// The indents of the screenplay's elements, in inches from the action's
// margin, with some room on both sides: Final Draft, Highland, Fade In
// and Lexington put dialogue at 1", parentheticals at 1.5-1.6", names at
// 2-2.2". A name in capitals over its speech counts from cueFrom: the
// margin is found to a tenth of an inch, and a typescript's names stand
// 1.8" in, or less on a page printed smaller (its parentheticals as deep
// stay parentheticals: they start with "(").
const (
	dialogueFrom = 0.6
	parenFrom    = 1.3
	nameFrom     = 1.8
	cueFrom      = nameFrom - 0.05
	nameTo       = 3.2
)

// classify turns the pages' lines into a screenplay, with the readings
// in doubt recorded by row (doubts.go), and names the revision sets: the
// title page's list, the pages' headers (taken out of the text), and the
// set of each line with a mark (its page's header's, else the latest
// set; when the PDF names none, the first after White in the order seq).
// merge is when a parenthetical centred across a speech's two columns
// goes to both sides (translationBlock). w is the PDF's writer,
// evidence of how its dates are written (readDateOrder). Each page's
// facts come with it (PrintedPage).
//
//nolint:gocyclo,funlen // long-standing; its scene pattern became a parameter
func classify(pages [][]line, width float64, scene *regexp.Regexp, exts []string,
	seq lex.RevisionSequence, merge lex.ParenMerge, w writer) (lex.Screenplay, doubts, []lex.RevisionSet, []PrintedPage) {
	var out lex.Screenplay
	ds := doubts{}
	sets := revisionSets{seq: seq}
	sh := newSheets(pages)
	start, titles := 0, 0           // (the title page's rows)
	var dateTexts, headers []string // the title page's and the headers': the evidence of the dates' order
	// (a page whose revision header has a page number on it is a revised
	// page, the first of revised pages only, never a title page)
	first, _, isHeader := pageHeader(pages[0], newRevisionWords(seq.Colors...))
	if title, ok := titlePage(pages[0], width, scene, seq.Colors...); ok && (!isHeader || first.label == "") {
		out = append(out, title...)
		start, titles = 1, len(title)
		sh.pages[0].Title = true
		rw := newRevisionWords(seq.Colors...)
		for _, l := range title {
			dateTexts = append(dateTexts, l.Contents)
			if l.Type == revisionsKey {
				if s, date, ok := rw.listed(l.Contents, true); ok {
					sets.addDated(s, date)
				}
			}
		}
	}
	names := slices.Clone(seq.Colors) // an order's own colours (Puce)
	for _, s := range sets.sets {
		names = append(names, s.Name)
	}
	rw := newRevisionWords(names...)
	pageSets := make([]string, len(pages)-start)
	pageDates := make([]string, len(pages)-start)
	bodyPages := make([][]line, len(pages)-start)
	for i, p := range pages[start:] {
		if h, rest, ok := pageHeader(p, rw); ok {
			pageSets[i], pageDates[i], p = sets.addDated(h.set, h.date), h.date, rest
			sh.pages[start+i].Label, sh.pages[start+i].Set.Name = h.label, pageSets[i]
			dateTexts, headers = append(dateTexts, h.text), append(headers, h.text)
		}
		bodyPages[i] = p
	}
	order := readDateOrder(dateTexts, sets.written(), seq, w.creatorOf(headers))
	sets.dated(order)
	for i, d := range pageDates {
		sh.pages[start+i].Set.Date = order.date(d)
	}
	sets.ordered()
	fallback := cmp.Or(sets.latest(), seq.Name(1))
	running := runningLines(bodyPages)
	marks := marginMarks(bodyPages, width)
	var body []line
	inked := false // a set named by its marked lines' colour
	for i, p := range bodyPages {
		clean, label := cleanPage(p, running, marks, scene, width)
		pg := &sh.pages[start+i]
		pg.Label, pg.Omitted = cmp.Or(pg.Label, label), omittedPage(clean)
		for _, l := range joinSplitLines(clean) {
			if l.revised {
				if pageSets[i] == "" {
					if s := revisionByInk(l, seq.Colors); s != "" {
						pageSets[i], inked = sets.add(lex.RevisionSet{Name: s}), true
						pg.Set.Name = pageSets[i]
					}
				}
				l.set = cmp.Or(pageSets[i], fallback)
			}
			body = append(body, l)
		}
	}
	if inked {
		sets.ordered()
	}
	if len(body) == 0 {
		used := sets.used(out)
		sh.empty(out, titles)
		sh.dates(used)
		return out, ds, used, sh.pages
	}
	// a scan's pages level with each other
	body = levelPages(body)
	step := lineStep(body)
	margin := speechMargin(body, step, headingMargin(body, scene, actionMargin(body)))
	// a screenplay printed as a book: its names and speech at the margin,
	// its directions further in
	bk := bookOf(body, margin, step)
	var lay layout
	if bk.on() {
		body = bk.prepare(body, margin, step, width)
	} else {
		// a script whose own columns stand outside the usual windows (or
		// a stretch of its pages, set out apart): its lines moved to where
		// they expect them
		body = learnStretches(body, margin, step, scene)
		lay = layoutOf(body, margin, step, scene)
	}
	// a narrated script: the narrator's paragraphs at the speech's indent,
	// no name over them
	var nr narration
	if !bk.on() && !lay.flush {
		nr = narrationOf(body, margin, step)
	}
	edges := rightEdges(body, step)
	// how far the action's lines reach: the right margin a line wraps at
	right := lineReach(body).of(margin)
	// heading lines that may have wrapped, kept apart: the heading's line
	// and the next, by their index in body (wrapNoteDoubts)
	var wrapNotes [][2]int
	// the step between two lines: a speech's own, where its lines are set
	// further apart than the action's
	sstep := speechStep(body, margin, step)
	stepOf := func(a, b line) float64 {
		if d := a.x() - margin; sstep > 0 && math.Abs(a.x()-b.x()) <= 0.05 && d >= dialogueFrom && d < parenFrom {
			return sstep
		}
		return step
	}
	bottom, top := 0.0, math.Inf(1) // how low the text goes on a full page, how high
	for _, l := range body {
		bottom, top = math.Max(bottom, l.Y), math.Min(top, l.Y)
	}
	// the lines a speech in two columns starts at (translationBlock)
	pg := page{margin: margin, width: width, step: step, speech: speechIndent(body, margin), dialog: dialogIndent(body, margin)}
	pg.cols = columnBins(body, pg)
	typedColumns(body, pg)
	for i := range body {
		_, body[i].columns = columnStart(body, i, pg)
		body[i].note = marginNote(body, i, margin, step)
	}
	// a parenthetical right over the columns (each line of it): its
	// column's label, over the right one as far in as it stands
	for i := len(body) - 2; i >= 0; i-- {
		l, n := body[i], body[i+1]
		if t := l.text(); (parenStart(t) || parenPiece(t)) && (n.columns || n.label) &&
			n.Page == l.Page && n.Y-l.Y <= 1.5*step {
			body[i].label = true
		}
	}
	pg.paren = parenIndent(body, margin)
	if boldCentredNames(body, margin, width, step) {
		for i := range body {
			body[i].cue = cueCandidate(body, i, margin, width, step) && !cueCaps(body[i].text())
		}
	}

	var prevType lex.ElementType
	var prev *line
	// parentheticals in small capitals, in capitals of any kind, and all
	// of them (parenCaseDoubts)
	smallParens, capsParens, parens := 0, 0, 0
	resume := false // the speech goes on after NAME (CONT'D) on a new page
	// dual dialogue goes on after its NAME (CONT'D) at a page's top: its
	// columns' first lines go on their rows (the page broke within them)
	goesOn := false
	// and where it goes on in one column only (the other ended before):
	// that side (-1 both) and where its column starts
	goesSide, goesX := -1, 0.0
	// the elements a line with a revision's mark went to: those it added
	// from revFrom on, or the one it joined
	revFrom, revSet := 0, ""
	markRevised := func() {
		if revSet == "" || len(out) == 0 {
			return
		}
		from := min(revFrom, len(out)-1)
		for k := from; k < len(out); k++ {
			switch out[k].Type {
			case lex.TypeEmpty, lex.TypeNewPage, lex.TypeDualOpen, lex.TypeDualNext, lex.TypeDualClose:
			default:
				out[k].Revision = revSet
			}
		}
	}
	// the element each line goes into, for its colour (colourScenes)
	owner := make([]int, len(body))
	assigned := 0
	own := func(upTo int) {
		for ; assigned < upTo; assigned++ {
			owner[assigned] = len(out) - 1
		}
	}
	for i := 0; i < len(body); i++ {
		if i > 0 && body[i].Page != body[i-1].Page {
			goesOn, goesSide = false, -1
		}
		own(i)
		markRevised()
		l := body[i]
		revFrom, revSet = len(out), l.set
		// dual dialogue going on at a page's top: its name again with
		// (CONT'D) (once, or over each column) and what of its head it
		// printed again, its columns after them (read on as its own below)
		if prev != nil && l.Page != prev.Page && i > 0 {
			if j, side, x := dualGoesOn(body, i, out, owner[:i], pg); j > i {
				i, goesOn, goesSide, goesX = j-1, true, side, x // (prev stays on the page before: the columns go on from it)
				continue
			}
		}
		// a speech continued on the next page: NAME (CONT'D) after (MORE)
		if prev != nil && l.Page != prev.Page && (prevType == lex.TypeDialog || prevType == lex.TypeParen) &&
			strings.Contains(strings.ToUpper(l.text()), "CONT") && l.x()-margin >= nameFrom && l.x()-margin < nameTo {
			if name := speakerBefore(out); name != "" && name == baseName(contd.ReplaceAllString(l.text(), "")) {
				prev, resume = &body[i], true
				// the speech after it as after a name, a blank line between or
				// not (a parenthetical still open goes on as it was)
				if prevType == lex.TypeDialog || strings.HasSuffix(out[len(out)-1].Contents, ")") {
					prevType = lex.TypeSpeaker
				}
				continue
			}
		}
		// a blank line where the gap is more than a line (not across pages:
		// there the elements' own spacing is lost, so judge by type)
		// a paragraph of action or speech the page break may have cut
		// (pageCut): its element before the break
		cut, cutType, cutNote := -1, prevType, false
		if prev != nil && l.Page != prev.Page && len(out) > 0 && (prevType == lex.TypeAction || prevType == lex.TypeDialog) {
			cut = len(out) - 1
		}
		// a page that ends well before the others: a forced page break
		if prev != nil && l.Page != prev.Page && prev.Y < bottom-2.5 && bottom > 7 {
			out = append(out, lex.Line{Type: lex.TypeEmpty}, lex.Line{Type: lex.TypeNewPage})
			prevType, prev = lex.TypeEmpty, nil
		}
		if prev != nil {
			gap := l.Y - prev.Y
			// a blank line between a name and its speech (some scripts set
			// one) is not the speech's end: elementOf read the name as a cue
			// for the speech after it
			afterCue := prevType == lex.TypeSpeaker ||
				prevType == lex.TypeParen && len(out) >= 2 && out[len(out)-2].Type == lex.TypeSpeaker ||
				// (or under more than one parenthetical)
				prevType == lex.TypeParen && speechHead(out) >= 0
			cueGap := afterCue && l.Page == prev.Page && gap <= 2.6*step
			// nor a blank line before a parenthetical between two lines of a
			// speech at its indent ("And..." / "(DREAMY)" / "Astrid.")
			if d := l.x() - margin; prevType == lex.TypeDialog && l.Page == prev.Page && gap <= 2.6*step &&
				parenLine(l.text()) && d >= dialogueFrom && d < nameTo && i+1 < len(body) &&
				body[i+1].Page == l.Page && math.Abs(body[i+1].x()-prev.x()) < 0.05 && body[i+1].Y-l.Y <= 1.5*step {
				cueGap = true
			}
			if !cueGap && ((l.Page == prev.Page && gap > 1.5*stepOf(*prev, l)) ||
				(l.Page != prev.Page && blankAcrossPages(prevType, l, margin))) {
				out = append(out, lex.Line{Type: lex.TypeEmpty})
				prevType = lex.TypeEmpty
			}
		}
		// two columns at a page's top, the page before ending with dual
		// dialogue: both its sides go on, without their names again
		// (or one of them, after its NAME (CONT'D), the other ended)
		if (l.columns || goesOn && goesSide >= 0) && prev != nil && l.Page != prev.Page {
			if open, next, end := dualAt(out, owner[i-1]); end >= 0 {
				b, ok := translationBlock(body, i, pg, merge)
				if goesOn && goesSide >= 0 {
					b = colBlock{sides: [2]side{newSide(), newSide()}}
					b.end, b.sides[goesSide] = oneColumn(body, i, goesX, pg)
					ok = b.end > i
				}
				if ok {
					j := b.end
					for _, d := range body[i:j] {
						revSet = cmp.Or(d.set, revSet)
					}
					out = out[:end+1] // (the blank line across the pages is none)
					out = continueSide(out, next, b.sides[0], goesOn, owner, ds)
					out = continueSide(out, len(out)-1, b.sides[1], goesOn, owner, ds)
					for ; assigned < j; assigned++ {
						owner[assigned] = open + 1 // its name, whose speech a colour goes on
					}
					revFrom = open // (a revision's mark on the rows: the dual dialogue's)
					prevType, prev, i = lex.TypeDialog, &body[j-1], j-1
					continue
				}
			}
		}
		// a speech in two columns under its name (a translation beside it)
		if k := speechHead(out); k >= 0 && l.columns && prev != nil && (l.Page == prev.Page && l.Y-prev.Y <= 2.6*step ||
			l.Page != prev.Page && (prevType == lex.TypeSpeaker || prevType == lex.TypeParen)) {
			if b, ok := translationBlock(body, i, pg, merge); ok {
				j, sides, cols := b.end, b.lines(), b.cols
				for _, d := range body[i:j] {
					revSet = cmp.Or(d.set, revSet)
				}
				head := slices.Clone(out[k:])
				// each parenthetical under the name on the side it sits
				// over, by its printed lines
				place := make([]int, len(head))
				for e := range head {
					if head[e].Type != lex.TypeParen {
						continue
					}
					var src []line
					for a := 0; a < i; a++ {
						if owner[a] == k+e {
							src = append(src, body[a])
						}
					}
					place[e] = openerSide(src, cols, pg)
				}
				head, place, lab := columnLabels(head, place, k, owner[:i], body, cols)
				rowsInserted(owner, ds, k, 1) // its open mark goes before the name
				out = append(out[:k], translationDual(head, sides, place, lab.exts, ds, k)...)
				labelDoubts(out, k, lab, ds)
				speechStarts(out, k, b, ds)
				for ; assigned < j; assigned++ {
					owner[assigned] = k + 1 // its name, whose speech a colour goes on
				}
				prevType, prev, i = lex.TypeDialog, &body[j-1], j-1
				continue
			}
		}
		// dual dialogue: two names side by side
		if j, dual := dualBlock(body, i, margin, width); dual != nil && !bk.on() {
			for _, d := range body[i:j] {
				revSet = cmp.Or(d.set, revSet)
			}
			out = append(out, dual...)
			prevType, prev, i = lex.TypeDialog, &body[j-1], j-1
			continue
		}
		var next, after *line // the next line, and the next after one blank line
		if i+1 < len(body) && body[i+1].Page == l.Page && body[i+1].Y-l.Y <= 1.5*stepOf(l, body[i+1]) {
			next = &body[i+1]
		} else if i+1 < len(body) && body[i+1].Page == l.Page && body[i+1].Y-l.Y <= 2.6*step {
			after = &body[i+1]
		} else if i+1 < len(body) && body[i+1].Page != l.Page && l.Y > bottom-1.0 && body[i+1].Y < top+0.5 &&
			(parenStart(body[i+1].text()) || body[i+1].columns) {
			// a name at a page's foot, its parenthetical (or its speech in
			// two columns) at the next one's top
			after = &body[i+1]
		}
		t, text := elementOf(l, next, after, margin, width, prevType, scene, pg.dialog-margin)
		// a parenthetical closed on its line: the line after it, deep as it
		// stands (a speech 1.3" in), is speech, not its second line
		if t == lex.TypeParen && prevType == lex.TypeParen && !parenStart(text) && len(out) > 0 &&
			strings.HasSuffix(out[len(out)-1].Contents, ")") {
			t = lex.TypeDialog
		}
		if lay.flush {
			t, text = lay.element(l, next, prevType, margin, scene, t, text)
		}
		if nr.on() && t != lex.TypeSpeaker && nr.footName(body, i, margin) {
			t, text = lex.TypeSpeaker, contd.ReplaceAllString(text, "")
		}
		if nr.on() && t == lex.TypeDialog && nr.name(l, next, margin) {
			t, text = lex.TypeSpeaker, contd.ReplaceAllString(text, "")
		}
		if nr.on() && prevType != lex.TypeParen {
			if name, paren, ok := nr.openName(body, i, margin, step); ok {
				out = append(out, lex.Line{Type: lex.TypeSpeaker, Contents: name})
				t, text, prevType = lex.TypeParen, paren, lex.TypeSpeaker
			}
		}
		// the parenthetical's next lines at the speech's indent, until it
		// closes
		if nr.on() && prevType == lex.TypeParen && t == lex.TypeDialog && len(out) > 0 &&
			openParen(out[len(out)-1].Contents) && nr.atSpeech(l, margin) {
			t = lex.TypeParen
		}
		if nr.on() {
			if name, more, ok := nr.paragraph(body, i, out, prevType, margin, step); ok {
				if more { // the speech before goes on, the blank line between gone
					if len(out) > 0 && out[len(out)-1].Type == lex.TypeEmpty {
						out = out[:len(out)-1]
					}
					prevType = lex.TypeDialog
				} else {
					out = append(out, lex.Line{Type: lex.TypeSpeaker, Contents: name})
					prevType = lex.TypeSpeaker
				}
				t, text = lex.TypeDialog, l.text()
			}
		}
		if bk.on() {
			t, text = bk.element(l, prevType, len(out) > 0 && openParen(out[len(out)-1].Contents), margin)
		}
		// a parenthetical not closed yet goes on, at the margin too, where
		// a layout puts it under the name ("(A BIT DISTRAUGHT AND PUT" /
		// "DOWN, HE KEEPS TRYING)")
		// (or a second parenthetical under it: "(To AMOS, who is still
		// collecting her things)" / "(no caption)")
		if t == lex.TypeAction && prevType == lex.TypeParen && prev != nil && l.Page == prev.Page &&
			math.Abs(l.x()-prev.x()) < 0.05 && len(out) > 0 &&
			(l.Y-prev.Y <= 1.5*step && openParen(out[len(out)-1].Contents) ||
				l.Y-prev.Y <= 2.6*step && parenStart(text) && speechHead(out) >= 0) {
			t = lex.TypeParen
		}
		// a short note at the margin right under a name, its speech under
		// it at the speech's indent, where a layout sets parentheticals
		// at the margin: the name's parenthetical, without its brackets
		// ("FUHRMANN" / "No caption." / "(In German) Take off..."); or
		// under the name's parenthetical, the speech after a blank line (not
		// on a scan, whose text layer's gaps say little)
		if t == lex.TypeAction && l.note && prev != nil && l.Page == prev.Page && l.Y-prev.Y <= 1.5*step &&
			(prevType == lex.TypeSpeaker || prevType == lex.TypeParen && speechHead(out) >= 0 && !l.scanned && !l.ocr) {
			t, text = lex.TypeParen, "("+text+")"
		}
		// a parenthetical in small capitals is read as typed ("(smiles)"),
		// a note offering the capitals it shows (parenCaseDoubts); so is
		// one that opens a speech inline
		if t == lex.TypeParen || t == lex.TypeDialog && strings.HasPrefix(text, "(") {
			parens++
			if l.smallCaps() {
				smallParens++
			}
			if l.smallCaps() || l.upper() {
				capsParens++
			}
		}
		// a name with its extension on its line: JONAS (V.O.), as OCR
		// misreads it too: JONAS (V.0O.)
		if t == lex.TypeSpeaker {
			if m := gluedCue.FindStringSubmatch(text); m != nil {
				if ext := snapExtension(m[2], exts, l.ocr); ext != "" {
					if l.ocr { // put right; a printed one stays as printed
						text = contd.ReplaceAllString(strings.TrimSpace(m[1])+" ("+ext+")", "")
					}
					m = nil
				} else if l.x()-margin >= nameFrom-0.2 && strings.Contains(text, " (") {
					// apart from the name, where names stand: whatever it says,
					// the name's extension, not a parenthetical
					m = nil
				}
				if m == nil || extension.MatchString(m[2]) {
					out = append(out, lex.Line{Type: t, Contents: text})
					prevType, prev = t, &body[i]
					continue
				}
			}
		}
		// a name glued to its parenthetical: THE WOMAN(very calmly)
		if t == lex.TypeSpeaker {
			if m := gluedCue.FindStringSubmatch(text); m != nil && !contd.MatchString(text) && !extension.MatchString(m[2]) {
				out = append(out, lex.Line{Type: lex.TypeSpeaker, Contents: strings.TrimSpace(m[1])}, lex.Line{Type: lex.TypeParen, Contents: "(" + m[2] + ")"})
				prevType, prev = lex.TypeSpeaker, &body[i] // the speech after it as after a name
				continue
			}
		}
		if resume && t == lex.TypeDialog && len(out) > 0 && out[len(out)-1].Type == lex.TypeDialog {
			out[len(out)-1].Contents += " " + text
			resume, prevType, prev = false, t, &body[i]
			continue
		}
		resume = false
		near := prev != nil && l.Page == prev.Page && l.Y-prev.Y <= 1.5*step && len(out) > 0
		// a name's (CONT'D) wrapped onto the line under it
		if near && prevType == lex.TypeSpeaker && contdAlone.MatchString(text) {
			prev = &body[i]
			continue
		}
		// a name too long for its line, wrapped at the right margin (a
		// narrow page's: "CHIEF OF TRANSLATION" / "SECTOR"; its first line
		// read as a name or, with no speech right under it, as action)
		if near && t == lex.TypeSpeaker && math.Abs(l.x()-prev.x()) < 0.1 &&
			wrapped(*prev, text, right) && prev.end() >= right-0.6 && len(strings.Fields(text)) <= 3 && !sentenceIn(text) &&
			(prevType == lex.TypeSpeaker ||
				prevType == lex.TypeAction && prev.upper() && out[len(out)-1].Contents == prev.text()) {
			out[len(out)-1].Type = lex.TypeSpeaker
			out[len(out)-1].Contents += " " + text
			prevType, prev = lex.TypeSpeaker, &body[i]
			continue
		}
		// a scene heading wrapped after a comma or dash: "… - DAY," / "1935";
		// or where its next word would not have fitted on its line (a
		// narrow page's: "… FROM DOMINIK AND" / "ZAMENHOF"), the line under
		// it read as action or as a heading of no scene word of its own
		if near && prevType == lex.TypeScene && math.Abs(l.x()-prev.x()) < 0.1 && text == strings.ToUpper(text) &&
			(t == lex.TypeAction || t == lex.TypeScene && !scene.MatchString(text) && !l.numbered) {
			h := out[len(out)-1].Contents
			num := ""
			if k := strings.LastIndex(h, " #"); k >= 0 && strings.HasSuffix(h, "#") {
				h, num = h[:k], h[k:]
			}
			// (not after "--": a shot's words running on; nor a "(" after a
			// ")"); where the next word would not have fitted, only with the
			// evidence of a wrap (headingWrap), a note offering the join
			// where some of it lacks
			wrap, doubtful := false, false
			apart := strings.HasSuffix(h, "--") || strings.HasSuffix(h, ")") && strings.HasPrefix(text, "(")
			if !apart && wrapped(*prev, text, right) {
				wrap, doubtful = headingWrap(body, i, *prev, text, right, step)
			}
			if doubtful {
				wrapNotes = append(wrapNotes, [2]int{i - 1, i})
			}
			if strings.HasSuffix(h, ",") || strings.HasSuffix(h, " -") || strings.HasSuffix(h, " –") || wrap {
				if num != "" { // the scene number in the margin of the line it wrapped to
					text = strings.TrimSuffix(text, " "+strings.Trim(num, " #"))
				}
				out[len(out)-1].Contents = h + " " + text + num
				prev = &body[i]
				continue
			}
		}
		// a scene number on the line above its heading: "3." / "EXT. …"
		if t == lex.TypeScene && prevType == lex.TypeAction && prev != nil && l.Y-prev.Y <= 1.5*step && len(out) > 0 &&
			sceneNumber.MatchString(out[len(out)-1].Contents) && !strings.HasSuffix(text, "#") {
			text += " #" + strings.TrimSuffix(out[len(out)-1].Contents, ".") + "#"
			out = out[:len(out)-1]
		}
		// a paragraph cut by the page break: joined where it clearly goes
		// on, in doubt where it may
		// (not after a forced page break: prev is none)
		if cut >= 0 && cut < len(out) && t == cutType && out[cut].Type == t &&
			(len(out) == cut+1 || len(out) == cut+2 && out[cut+1].Type == lex.TypeEmpty) &&
			prev != nil && math.Abs(l.x()-prev.x()) < 0.1 && !bk.on() && !nr.on() && !lay.flush {
			switch pageCut(out[cut].Contents, text, *prev, edges.of(prev.x())) {
			case cutJoin:
				out = out[:cut+1]
				out[cut].Contents = joinWrapped(out[cut].Contents, text)
				prevType, prev = t, &body[i]
				continue
			case cutDoubt:
				if !strings.ContainsFunc(text, unicode.IsLower) || markedStart(text) {
					break // (a line Fountain forces: its mark would stand between)
				}
				cutNote = true
			}
		}
		// a speech or paragraph wrapped over several lines is one element
		if (t == lex.TypeDialog || t == lex.TypeAction || t == lex.TypeParen) && t == prevType && prev != nil &&
			l.Y-prev.Y <= 1.5*stepOf(*prev, l) && l.Page == prev.Page && math.Abs(l.x()-prev.x()) < 0.35 &&
			len(out) > 0 &&
			!(t == lex.TypeParen && strings.HasSuffix(out[len(out)-1].Contents, ")")) && !hardBreak(t, *prev, l) &&
			!keptBreak(t, *prev, l, edges.of(prev.x()), out[len(out)-1].Contents) {
			out[len(out)-1].Contents = joinWrapped(out[len(out)-1].Contents, text)
			prev = &body[i]
			continue
		}
		out = append(out, lex.Line{Type: t, Contents: text})
		if cutNote {
			ds.add(len(out)-1, lex.Doubt{Kind: lex.DoubtPageJoin, Reading: "\n", Alternatives: []string{" "},
				Reason: "a paragraph cut at a page's foot without a sentence's end; it may go on here"})
		}
		prevType, prev = t, &body[i]
	}
	markRevised()
	own(len(body))
	out = muteCues(out, body, owner, margin, width-1.0, pg.paren, ds)
	out = colourScenes(dehyphenate(out), body, owner)
	wrapNoteDoubts(out, owner, wrapNotes, ds)
	known := namesOf(out, body, owner)
	properDoubts(out, known, body, owner, ds)
	sentenceDoubts(out, body, owner, ds)
	parenCaseDoubts(out, known, smallParens, 2*capsParens > parens, ds)
	parenOpenDoubts(out, ds)
	twoSpeakers(out, ds)
	nameVariants(out, ds)
	blank := blankAfterSpeech
	if bk.on() {
		blank = bookBlank
	}
	var at []int
	out, at = blanksBefore(out, ds, blank)
	used := sets.used(out)
	sh.rows(out, body, owner, at, titles)
	sh.dates(used)
	return out, ds, used, sh.pages
}

// openParen: text has a parenthesis not closed yet.
func openParen(text string) bool {
	return strings.Count(text, "(") > strings.Count(text, ")")
}

// marginNote: line i is a short line at the margin, not in capitals,
// words and not a stray mark, with a line at the speech's indent right
// under it or after a blank line ("No caption."): under a name, its
// parenthetical.
func marginNote(ls []line, i int, margin, step float64) bool {
	l := ls[i]
	if l.x()-margin >= 0.3 || len(strings.Fields(l.text())) > 4 || l.upper() || strings.HasPrefix(l.text(), "(") ||
		len(l.Runs) > 1 || l.columns || letters(l.text()) < 4 || i+1 >= len(ls) {
		return false
	}
	n := ls[i+1]
	d := n.x() - margin
	return n.Page == l.Page && n.Y-l.Y <= 2.6*step && d >= dialogueFrom && d < nameFrom
}

// cueCandidate: line i is set as names are in a word processor's layout,
// bold and centred, short, with a speech (or its parenthetical, or two
// columns) under it.
func cueCandidate(ls []line, i int, margin, width, step float64) bool {
	l := ls[i]
	t := l.text()
	if !l.bold() || !centred(l, margin, width-1.0) || len(strings.Fields(cueBase(t))) > 4 || inSpeechEnd(t) ||
		letters(t) < 2 || parenStart(t) || i+1 >= len(ls) {
		return false
	}
	n := ls[i+1]
	d := n.x() - margin
	return n.Page == l.Page && n.Y-l.Y <= 2.6*step &&
		(d >= dialogueFrom && d < nameFrom || parenStart(n.text()) || n.columns || n.note)
}

// boldCentredNames: the script sets its names bold and centred (most of
// the lines so set over a speech are names in capitals, and there are
// many): a name so set in other case is one too ("Dr. Javal").
func boldCentredNames(ls []line, margin, width, step float64) bool {
	n, caps := 0, 0
	for i := range ls {
		if cueCandidate(ls, i, margin, width, step) {
			n++
			if cueCaps(ls[i].text()) {
				caps++
			}
		}
	}
	return n >= 20 && caps*10 >= n*9
}

// hardBreak: a line of action much shorter than the one after it, which
// goes on at the same indent without a gap, ends where the printed line
// was broken on purpose (a name above its speech in a book's layout, a
// list): the break is kept, not the line joined to the next.
func hardBreak(t lex.ElementType, prev, l line) bool {
	if t != lex.TypeAction {
		return false
	}
	p, n := prev.end()-prev.x(), l.end()-l.x()
	return n > 2.5 && p < 0.55*n && !strings.HasSuffix(prev.text(), "-")
}

// englishExtensions are a cue's extensions in English, as Lexington's
// settings have them (rules: the English language's Extensions).
var englishExtensions = []string{"V.O.", "O.S.", "O.C.", "CONT'D"}

// snapExtension is the extension of exts (the script language's; English
// ones too) that text, a cue's parenthetical without its brackets, is:
// the same but for dots, spaces and case; read by OCR (ocr), also once
// its digits read as the letters they look like and a letter read twice
// as one ("V.0O." for "V.O."). "" for none.
func snapExtension(text string, exts []string, ocr bool) string {
	key := func(s string, ocr bool) string {
		s = strings.ToUpper(s)
		if ocr {
			s = strings.NewReplacer("0", "O", "5", "S").Replace(s)
		}
		var b strings.Builder
		var last rune
		for _, r := range s {
			if r == '.' || r == ' ' || r == '\'' || r == '’' || ocr && r == ',' {
				continue
			}
			if ocr && r == last {
				continue // a letter read twice
			}
			b.WriteRune(r)
			last = r
		}
		return b.String()
	}
	all := append(append([]string(nil), exts...), englishExtensions...)
	for _, e := range all {
		if key(e, false) == key(text, false) || ocr && key(e, true) == key(text, true) {
			return e
		}
	}
	return ""
}

// keptBreak: a line of action or speech that ends well before its right
// margin (where the next line's first word would have fitted, with room
// to spare), or before a list's next item, ends where
// the line was broken on purpose (a list, a speech's two lines): the
// break is kept, the next line one of the paragraph's lines of its own.
// right is where the lines at its indent end at most (the element's right
// margin, or short of it); before is the paragraph's line before it, so
// far.
func keptBreak(t lex.ElementType, prev, l line, right float64, before string) bool {
	if t != lex.TypeAction && t != lex.TypeDialog {
		return false
	}
	if m := listMarker(l.text()); m != "" {
		// (an item after an item: "1945." at the start of a wrapped line
		// is none; a glued item after a line that is none is measured as
		// any line is)
		if listMarker(before) == m {
			return true
		}
		if !strings.HasSuffix(m, "x") {
			return false
		}
	}
	text := l.text()
	if r, _ := utf8.DecodeRuneInString(text); unicode.IsLower(r) || strings.HasSuffix(prev.text(), "-") {
		return false // a sentence going on, a word broken at the line's end
	}
	first := l.Runs[0]
	n := len([]rune(first.Text))
	if n == 0 {
		return false
	}
	cw := (first.End - first.X) / float64(n) // a character's width
	word, _, _ := strings.Cut(first.Text, " ")
	// well before the margin, not only a word short of it: a PDF's widths
	// and margins are not exact enough for that (a wrap would read as a
	// break)
	return prev.end()+cw+cw*float64(len([]rune(word))) <= right-cw/2 && right-prev.end() >= 0.4*(right-prev.x())
}

// listMarker is the kind of the list marker a line starts with ("-",
// "*", "•", "1" for "1." and "1)"), "" for none.
func listMarker(text string) string {
	head, rest, ok := strings.Cut(strings.TrimSpace(text), " ")
	if !ok || strings.TrimSpace(rest) == "" {
		return ""
	}
	switch head {
	case "-", "*", "•":
		return head
	}
	// a dash glued to the item's first word, a capital: "-Polishing the brass"
	// (a kind of its own: an item only after one so glued)
	if r, n := utf8.DecodeRuneInString(head); (r == '-' || r == '•') && unicode.IsUpper(firstRune(head[n:])) {
		return string(r) + "x"
	}
	if n := strings.TrimRight(head, ".)"); n != head && len(head)-len(n) == 1 && n != "" && len(n) <= 3 &&
		strings.Trim(n, "0123456789") == "" {
		return "1"
	}
	return ""
}

// edgeMap is where a paragraph's lines at each indent end before the
// next line goes on (the right margin, as most such lines are wrapped
// there), by the indent in tenths of an inch.
type edgeMap map[int]float64

// rightEdges are the ends of the lines with the paragraph's next line
// right under them, at each indent: the middle one, so that the lines
// broken on purpose and other elements at the indent (a lyric, a wide
// line in the margin) do not move it.
func rightEdges(ls []line, step float64) edgeMap {
	ends := map[int][]float64{}
	for i := 0; i+1 < len(ls); i++ {
		l, n := ls[i], ls[i+1]
		if n.Page == l.Page && n.Y-l.Y <= 1.5*step && math.Abs(n.x()-l.x()) < 0.35 {
			k := int(math.Round(l.x() * 10))
			ends[k] = append(ends[k], l.end())
		}
	}
	m := edgeMap{}
	for k, es := range ends {
		sort.Float64s(es)
		m[k] = es[len(es)/2]
	}
	return m
}

// lineReach is how far the lines at each indent reach: nearly the
// longest of them (one in twenty may go further: a wide line in the
// margin), where five or more stand there.
func lineReach(ls []line) edgeMap {
	ends := map[int][]float64{}
	for _, l := range ls {
		k := int(math.Round(l.x() * 10))
		ends[k] = append(ends[k], l.end())
	}
	m := edgeMap{}
	for k, es := range ends {
		if len(es) >= 5 {
			sort.Float64s(es)
			m[k] = es[len(es)*19/20]
		}
	}
	return m
}

// of is where the lines at indent x (a tenth either way) end at most.
func (m edgeMap) of(x float64) float64 {
	k := int(math.Round(x * 10))
	return math.Max(m[k], math.Max(m[k-1], m[k+1]))
}

// wrapped: text's first word would not have fitted at the end of line
// prev, the lines reaching right at most (lineReach), so the line
// wrapped to text.
func wrapped(prev line, text string, right float64) bool {
	n := 0 // (not a scene number's mark, of no width)
	for _, r := range prev.Runs {
		if r.End > r.X {
			n += utf8.RuneCountInString(r.Text)
		}
	}
	w := 0
	if f := strings.Fields(text); len(f) > 0 {
		w = utf8.RuneCountInString(f[0])
	}
	if right <= 0 || n == 0 || w == 0 {
		return false
	}
	cw := (prev.end() - prev.x()) / float64(n) // a character's width
	return prev.end()+cw*float64(1+w) > right+cw/2
}

// headingWrap is whether line i, under the heading's line prev whose
// next word it starts would not have fitted there, is the heading's
// wrapped rest. Never where the heading's line stops short of the margin
// (right), line i is a number of its own, or line i is itself full with
// a line in capitals under it (a paragraph in capitals going on: a shot's
// action). Joined (wrap) where line i is short (three words or fewer, or
// half its length) or plainly going on ("- DAY", "POLAND - AFTERNOON"),
// with no sentence of its own; else in doubt (doubtful: kept apart, a
// note offers the join).
func headingWrap(body []line, i int, prev line, text string, right, step float64) (wrap, doubtful bool) {
	if letters(text) < 2 && !yearLine.MatchString(text) {
		return false, false // (a number of its own: a scene's, a page's; a year goes on: "(1955)")
	}
	if capsGoOn(body, i, right, step) {
		return false, false
	}
	if prev.end() < right-0.6 {
		return false, false // (a line short of the margin did not wrap)
	}
	goesOn := strings.HasPrefix(text, "-") || strings.HasPrefix(text, "–") || timeOfDay.MatchString(text)
	ws := 0 // (words, not dashes)
	for _, w := range strings.Fields(text) {
		if letters(w) > 0 {
			ws++
		}
	}
	short := ws <= 3 || 2*utf8.RuneCountInString(text) <= utf8.RuneCountInString(prev.text())
	if (short || goesOn) && !sentenceIn(text) {
		return true, false
	}
	return false, true
}

// capsGoOn: line i of body is full to the margin (right) and a line in
// capitals goes on under it, at its indent: a paragraph in capitals (a
// shot's action).
func capsGoOn(body []line, i int, right, step float64) bool {
	if i+1 >= len(body) {
		return false
	}
	l, n := body[i], body[i+1]
	return n.Page == l.Page && n.Y-l.Y <= 1.5*step && math.Abs(n.x()-l.x()) < 0.1 && n.upper() && l.end() >= right-0.6
}

// yearLine is a line of a year only: "1973", "(1955)".
var yearLine = regexp.MustCompile(`^\(?\d{4}\)?$`)

// timeOfDay is a heading's time after a dash ("POLAND - AFTERNOON",
// "- DAY (1940)").
var timeOfDay = regexp.MustCompile(`(^|\s)[-–—]+\s*` + timesOfDay + `\b`)

// timesOfDay are the words of a heading's time of day.
const timesOfDay = `(DAY|NIGHT|MORNING|AFTERNOON|EVENING|DUSK|DAWN|SUNSET|SUNRISE|LATER|CONTINUOUS|` +
	`(A FEW )?MOMENTS LATER)`

// timeAlone is a heading's time of day on its own: a run set apart at
// the right of the heading's line, as a format that places the
// heading's parts apart prints it.
var timeAlone = regexp.MustCompile(`^` + timesOfDay + `$`)

// sentenceIn: text has a sentence of its own: a word and a full stop, a
// question or exclamation mark, followed by more ("RAMBO. IS IT") or at
// the end of three words or more ("HOLDING A MOP."); not an abbreviation
// ("ST. LOUIS").
func sentenceIn(text string) bool {
	ws := strings.Fields(text)
	for k, w := range ws {
		r, _ := utf8.DecodeLastRuneInString(w)
		if !strings.ContainsRune(".!?", r) || letters(w) < 2 {
			continue
		}
		if r != '.' || k == len(ws)-1 && len(ws) >= 3 || k < len(ws)-1 && letters(w) >= 4 {
			return true
		}
	}
	return false
}

// wrapNoteDoubts records on each heading kept apart from a line under it
// that may be its wrapped rest (headingWrap's doubtful; pairs of body
// lines) a note offering the two as one heading.
func wrapNoteDoubts(out lex.Screenplay, owner []int, pairs [][2]int, ds doubts) {
	for _, p := range pairs {
		k, j := owner[p[0]], owner[p[1]]
		if j != k+1 || j >= len(out) || out[k].Type != lex.TypeScene ||
			out[j].Type != lex.TypeAction && out[j].Type != lex.TypeScene || p[1]+1 < len(owner) && owner[p[1]+1] == j {
			continue // (the line went into a row with more)
		}
		ds.rows(k, 2, lex.DoubtWrapJoin, "a heading's line full to the margin; the line under it may be its rest",
			lex.Screenplay{{Type: lex.TypeScene, Contents: joinHeading(out[k].Contents, out[j].Contents)}})
	}
}

// joinHeading is heading h with text after its words: before its scene
// number and its notes and colour ("INT. HALL - #3# [[Blue]]").
func joinHeading(h, text string) string {
	core, tail := h, ""
	if m := headingTail.FindStringIndex(h); m != nil {
		core, tail = h[:m[0]], h[m[0]:]
	}
	return core + " " + strings.TrimSpace(text) + tail
}

// headingTail is what follows a heading's words: its scene number and
// notes.
var headingTail = regexp.MustCompile(`(\s+#[^#\s]+#)?(\s*\[\[[^\]]*\]\])*\s*$`)

// wrapMark stands where a word broken at a line's end ("sol-" / "diers")
// was joined, until dehyphenate sees the whole script.
const wrapMark = "\x00"

// joinWrapped joins a wrapped line to the text before it: with a space,
// or a word broken with a hyphen marked for dehyphenate.
func joinWrapped(before, text string) string {
	if r, _ := utf8.DecodeRuneInString(text); unicode.IsLower(r) && brokenEnd.MatchString(before) {
		return before + wrapMark + text
	}
	// a dash of hyphens broken at the line's end ("Friends. -" / "--
	// welcome"): one dash; not hyphens set apart ("roar - -" / "- -
	// of")
	if b, t := strings.Fields(before), strings.Fields(text); len(b) > 0 && len(t) > 0 &&
		dashes(b[len(b)-1]) && dashes(t[0]) && (len(b) < 2 || !dashes(b[len(b)-2])) && (len(t) < 2 || !dashes(t[1])) {
		return before + text
	}
	return before + " " + text
}

// dashes: w is hyphens only.
func dashes(w string) bool {
	return w != "" && strings.Trim(w, "-") == ""
}

// brokenEnd is a word broken with a hyphen at a line's end.
var brokenEnd = regexp.MustCompile(`\p{L}-$`)

// dehyphenate joins the words broken at line ends where the script has
// the whole word elsewhere ("sol-" "diers" and "soldiers"), keeps the
// compounds whole ("smoke-filled", with both words in the script); the
// rest are left as printed, with a space ("sol- diers"), never guessed.
func dehyphenate(s lex.Screenplay) lex.Screenplay {
	marked := false
	words := map[string]bool{}
	for _, l := range s {
		if strings.Contains(l.Contents, wrapMark) {
			marked = true
		}
		for _, w := range wordRe.FindAllString(strings.ReplaceAll(l.Contents, wrapMark, " "), -1) {
			words[strings.ToLower(w)] = true
		}
	}
	if !marked {
		return s
	}
	for i, l := range s {
		if !strings.Contains(l.Contents, wrapMark) {
			continue
		}
		parts := strings.Split(l.Contents, wrapMark)
		var b strings.Builder
		b.WriteString(parts[0])
		for _, p := range parts[1:] {
			head := wordRe.FindString(b.String()[strings.LastIndexAny(b.String(), " \t")+1:])
			tail := wordRe.FindString(p)
			if whole := strings.ToLower(strings.TrimSuffix(head, "-") + tail); head != "" && tail != "" && words[whole] {
				b.WriteString("\x01") // the hyphen goes
			} else if head != "" && tail != "" && (words[strings.ToLower(head+tail)] ||
				words[strings.ToLower(strings.TrimSuffix(head, "-"))] && words[strings.ToLower(tail)]) {
				// a compound: written whole elsewhere, or both its words are
				// the script's ("smoke-" "filled"); the hyphen stays
			} else {
				b.WriteString(" ")
			}
			b.WriteString(p)
		}
		s[i].Contents = strings.ReplaceAll(b.String(), "-\x01", "")
	}
	return s
}

// wordRe is a word: letters, with hyphens inside or at its end.
var wordRe = regexp.MustCompile(`\p{L}+(?:-\p{L}*)*`)

// blankAcrossPages: whether a blank line separates the last element of a
// page from the first of the next.
func blankAcrossPages(prev lex.ElementType, l line, margin float64) bool {
	d := l.x() - margin
	if prev == lex.TypeDialog || prev == lex.TypeParen || prev == lex.TypeSpeaker {
		// a speech goes on, unless the new page starts something else (a
		// name's parenthetical at the margin, where a layout sets it, is
		// no other thing)
		if prev == lex.TypeSpeaker && parenStart(l.text()) {
			return false
		}
		return d < dialogueFrom-0.1 || (d >= nameFrom && d < nameTo)
	}
	return true
}

// speakerBefore is the name of the last speaker in out.
func speakerBefore(out lex.Screenplay) string {
	for i := len(out) - 1; i >= 0; i-- {
		switch out[i].Type {
		case lex.TypeSpeaker:
			return baseName(out[i].Contents)
		case lex.TypeEmpty, lex.TypeScene, lex.TypeAction:
			return ""
		}
	}
	return ""
}

// baseName is a character's name without (V.O.), (CONT'D) and the like.
func baseName(s string) string {
	if i := strings.Index(s, "("); i > 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// layout is a script's own indents, where they are not a screenplay's
// usual ones: names at the margin (with a colon or not), each with its
// speech on the next line a little in, the action further in (a stage
// play's layout, and some programs' "alternative" screenplay one).
type layout struct {
	flush          bool    // names at the margin
	speech, action float64 // the speech's and the action's indents from the margin
}

// layoutOf finds a script's layout: names at the margin when many lines
// at it are names with a speech under them at one indent, and few names
// stand where a screenplay's do.
func layoutOf(ls []line, margin, step float64, scene *regexp.Regexp) layout {
	speech := map[float64]int{}
	flushNames, usual := 0, 0
	for i := 0; i+1 < len(ls); i++ {
		l, n := ls[i], ls[i+1]
		if n.Page != l.Page || n.Y-l.Y > 1.5*step || !l.upper() || n.upper() {
			continue
		}
		d := l.x() - margin
		switch {
		case d >= nameFrom && d < nameTo:
			usual++
		case d < 0.15 && nameLike(cueName(l.text())) && !scene.MatchString(l.text()):
			if in := n.x() - margin; in >= 0.1 && in < 1.0 {
				speech[math.Round(in*20)/20]++
				flushNames++
			}
		}
	}
	// enough of them, and often: a book's or a paper's headings in capitals
	// over indented paragraphs are a few
	if flushNames < 8 || flushNames*25 < len(ls) || usual*3 > flushNames {
		return layout{}
	}
	lay := layout{flush: true}
	best := 0
	for in, c := range speech {
		if c > best || c == best && in < lay.speech {
			lay.speech, best = in, c
		}
	}
	// the action: the most common indent of the lines that are neither
	// at the margin nor at the speech's
	other := map[float64]int{}
	for _, l := range ls {
		if d := l.x() - margin; d >= 0.1 && math.Abs(d-lay.speech) > 0.1 && d < 2 {
			other[math.Round(d*20)/20]++
		}
	}
	lay.action = -1
	best = 0
	for in, c := range other {
		if c > best {
			lay.action, best = in, c
		}
	}
	return lay
}

// element is a line's type and text in a layout with names at the
// margin: a name over its speech, the speech's lines, the action at its
// indent; else as elementOf read it (t, text).
func (lay layout) element(l line, next *line, prev lex.ElementType, margin float64, scene *regexp.Regexp,
	t lex.ElementType, text string) (lex.ElementType, string) {
	d := l.x() - margin
	inSpeech := prev == lex.TypeSpeaker || prev == lex.TypeParen || prev == lex.TypeDialog
	atSpeech := func(n *line) bool { return n != nil && math.Abs(n.x()-margin-lay.speech) < 0.15 }
	switch {
	case d < 0.15 && l.upper() && nameLike(cueName(l.text())) && !scene.MatchString(l.text()) && atSpeech(next) &&
		(!next.upper() || parenLine(next.text())) && t != lex.TypeTrans:
		// (a name in bold, which elementOf takes for a heading, too)
		return lex.TypeSpeaker, contd.ReplaceAllString(cueName(l.text()), "")
	case t == lex.TypeScene || t == lex.TypeTrans:
		return t, text
	case inSpeech && atSpeech(&l) && strings.HasPrefix(l.text(), "("):
		return lex.TypeParen, l.text()
	case inSpeech && prev == lex.TypeParen && atSpeech(&l) && !strings.HasSuffix(l.text(), ")") && t == lex.TypeParen:
		return lex.TypeParen, l.text()
	case inSpeech && atSpeech(&l):
		return lex.TypeDialog, l.text()
	case lay.action >= 0 && math.Abs(d-lay.action) < 0.1 && (t == lex.TypeCenter || t == lex.TypeDialog || t == lex.TypeParen):
		return lex.TypeAction, l.text() // the action's indent, not a centred line
	}
	return t, text
}

// cueAt: a line d in from the margin stands where a name can, after a
// line of type prev: from nameFrom, or a little short of it (cueFrom)
// unless it goes on from a parenthetical, whose words in capitals stand
// there too ("(with a nod to" / " THE DOOR)").
func cueAt(d float64, prev lex.ElementType) bool {
	return d < nameTo && (d >= nameFrom || d >= cueFrom && prev != lex.TypeParen)
}

// cueName is a name at the margin without the colon a stage play's
// names have ("EDWARD:").
func cueName(text string) string {
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text), ":"))
}

// elementOf is the type and the text of a line, by its indent.
//
//nolint:gocyclo // long-standing; its scene pattern became a parameter
func elementOf(l line, next, after *line, margin, width float64, prev lex.ElementType,
	scene *regexp.Regexp, dialog float64) (lex.ElementType, string) {
	text := l.text()
	d := l.x() - margin
	right := width - 1.0 // the right margin of the text
	inSpeech := prev == lex.TypeSpeaker || prev == lex.TypeParen || prev == lex.TypeDialog
	// speechLow is where a speech under a name may start: halfway
	// between the action's margin and the script's own dialogue indent,
	// so the wiggle room grows with the distance between those two
	// natural indents (a speech a little short of its column still
	// counts, an action line at the margin never does). dialog <= 0
	// keeps the old fixed dialogueFrom.
	speechLow := dialogueFrom
	if dialog > 0 {
		speechLow = dialog / 2
	}
	// the line under a name: its speech (or a parenthetical), at the
	// speech's indent
	speechUnder := func(n *line) bool {
		return n != nil && (n.x()-margin >= speechLow && n.x()-margin < nameFrom ||
			// a short speech centred under its name (in capitals, as a
			// sentence: "JAMIE!!!")
			n.x()-margin >= speechLow && centred(*n, margin, right) &&
				(!n.upper() || parenLine(n.text()) || inSpeechEnd(n.text())) ||
			// a parenthetical under the name, wherever it stands, on one
			// line or more ("(A BIT DISTRAUGHT AND" at the margin)
			n.x()-margin < nameTo && (parenLine(n.text()) || parenStart(n.text())) ||
			// a speech in two columns, or a label over them
			n.columns || n.label ||
			// a note at the margin, the speech under it, under a name in
			// bold (a word processor's)
			n.note && l.bold())
	}
	switch {
	case d < dialogueFrom && sceneWord.MatchString(text):
		// "Scene 12 - int. kitchen, day -": the number kept as the scene's
		m := sceneWord.FindStringSubmatch(text)
		return lex.TypeScene, strings.ToUpper(strings.Trim(m[3], " -–—:")) + " #" + m[2] + "#"
	case d < dialogueFrom && l.ocr && ocrSceneWord(text) != "":
		return lex.TypeScene, ocrSceneWord(text)
	case prev == lex.TypeSpeaker && (d < nameTo || l.label) && (parenLine(text) || parenStart(text)),
		// or in the speech, as deep as the names ("(DREAMY)")
		inSpeech && d >= speechLow && d < nameTo && parenLine(text):
		return lex.TypeParen, text // under its name, centred or not
	case d < 0.3 && marginCue(text) && (speechUnder(next) || next == nil && speechUnder(after)),
		d < 0.3 && nameLike(text) && !scene.MatchString(text) && parenUnder(cmp.Or(next, after), margin):
		// a name at the margin, which its extension says it is ("HICCUP
		// (CONT'D)"), over its speech or parenthetical; or any name over a
		// parenthetical ("STOICK" / "(RELIEVED)")
		return lex.TypeSpeaker, contd.ReplaceAllString(text, "")
	case prev == lex.TypeParen && d >= nameFrom && d < nameTo && !strings.Contains(text, "(") &&
		strings.HasSuffix(text, ")"):
		// a parenthetical's last line as far in as the names, its first
		// line deep, as typescripts set them: "(turning to the" / " window)"
		return lex.TypeParen, text
	case endMark.MatchString(text):
		// the script's last line, numbered as a scene's or not
		return lex.TypeCenter, endMark.FindStringSubmatch(text)[1]
	case fadeOut.MatchString(text):
		return lex.TypeTrans, strings.TrimSpace(strings.Split(text, "#")[0])
	case l.numbered && (d < 0.3 || strings.HasPrefix(text, "#")),
		d < 0.3 && l.upper() && (scene.MatchString(text) || (l.bold() && len(text) < 60)),
		// its scene word and the next word in capitals, the rest not
		// ("EXT – STREET in OLD WARSAW – DAY")
		d < 0.3 && scene.MatchString(text) && upperStart(text, 2),
		// a scene number before a heading's words, wherever they stand
		// (some scripts indent them both)
		l.numberAt > 0 && scene.MatchString(text):
		return lex.TypeScene, ocrComma.ReplaceAllString(text, "$1.")
	case l.upper() && d > 2.5 && (transition.MatchString(text) || l.end() > right-0.4):
		return lex.TypeTrans, text
	case l.cue && !scene.MatchString(text):
		// a name in other case where the script sets its names bold and
		// centred
		return lex.TypeSpeaker, contd.ReplaceAllString(text, "")
	case cueAt(d, prev) && (cueCaps(text) || numberCue(text, next)) && !inSpeechEnd(text) && speechUnder(next),
		// or centred and bold, a long one further left ("ZAMENHOF
		// (voice-over)(con't)")
		d >= dialogueFrom && l.bold() && centred(l, margin, right) && centredName(text) && speechUnder(next):
		// a name, with its speech on the next line
		return lex.TypeSpeaker, contd.ReplaceAllString(text, "")
	case (cueAt(d, prev) || d >= dialogueFrom && l.bold() && centred(l, margin, right) && centredName(text)) &&
		cueCaps(text) && !inSpeechEnd(text) && len([]rune(text)) <= 40 && speechUnder(after) && (!after.upper() || strings.HasPrefix(after.text(), "(") || inSpeechEnd(after.text())):
		// a name with a blank line before its speech, as some scripts set them
		return lex.TypeSpeaker, contd.ReplaceAllString(text, "")
	case !inSpeech && d >= dialogueFrom && d < nameTo && nameLike(text) && next != nil &&
		math.Abs(next.x()-l.x()) < 0.35 && !next.upper() && !strings.HasPrefix(next.text(), "(") &&
		!startsDash(next.text()):
		// (not a shot's words going on: "A RED FLAG" / "—waving")
		// a name at its speech's indent (a typescript's), glued to its
		// parenthetical or not
		return lex.TypeSpeaker, contd.ReplaceAllString(text, "")
	case parenStart(text) && d >= speechLow && d < nameFrom && (inSpeech || prev == ""):
		// (not "(IN GERMAN) Imagine, sir": speech that opens with its
		// parenthetical inline)
		return lex.TypeParen, text
	case prev == lex.TypeParen && d >= parenFrom && d < nameFrom && inSpeech:
		return lex.TypeParen, text // a parenthetical's second line
	case d >= speechLow && d < nameFrom && inSpeech:
		return lex.TypeDialog, text
	case inSpeech && d >= speechLow && centred(l, margin, right) && (!l.upper() || inSpeechEnd(text)):
		return lex.TypeDialog, text // a short speech centred under its name
	case d > 0.5 && centred(l, margin, right) && !(l.typed && next != nil && math.Abs(next.x()-l.x()) < 0.05):
		// (not a typed paragraph's line, indented, the next line in under
		// it as far: a typist centres each line on its own)
		return lex.TypeCenter, text
	}
	return lex.TypeAction, text
}

var (
	// honorific is a title before a name in capitals: "Dr. JAVAL"
	honorific = regexp.MustCompile(`^(Dr|Mr|Mrs|Ms|St)\. `)
	// trailingParen is a parenthetical a line ends with
	trailingParen = regexp.MustCompile(`\s*\([^()]*\)\s*$`)
	// sceneWord is a heading numbered with a word: "Scene 12 - int. day -"
	sceneWord = regexp.MustCompile(`^(?i)(scene|sc\.)\s*(\d+[A-Za-z]?)\s*[-–—:.]\s*(\S.*)$`)
	// ocrScene is such a heading as OCR misreads it where it is underlined:
	// "Scene. 54 -", "Scens 105 -", "Scene 58 ~ int.", "Scene B2 -", "Scene
	// 30 int."
	ocrScene = regexp.MustCompile(`^(?i)(scene|scens|sc[eé]ne)\.?\s*([0-9BOSl%]{1,3}[A-Za-z]?)(\s*[-–—:.~=]+\s*|\s+)(\S.*)$`)
	// intExt: words that start with INT or EXT
	intExt = regexp.MustCompile(`^(?i)(int|ext)\b`)
	// ocrDigits are the letters OCR reads a number's digits as
	ocrDigits = strings.NewReplacer("B", "8", "O", "0", "S", "5", "l", "1", "%", "9")
	// gluedCue is a name with its parenthetical: "THE WOMAN(very calmly)"
	gluedCue = regexp.MustCompile(`^([^()]*\S)\s*\(([^()]+)\)$`)
	// extension is a parenthetical that goes with the name: (V.O.)
	extension = regexp.MustCompile(`^(?i)(v\.?\s?o\.?|o\.?\s?s\.?|o\.?\s?c\.?|cont['’]?d\.?|cont\.?|off|filtered)$`)
)

// cueCaps: a name in capitals, its parenthetical on its line in any case
// ("MIRA (on phone)").
func cueCaps(text string) bool {
	if parenthetical(text) { // in capitals: "(DREAMY)"
		return false
	}
	name := cueBase(text)
	return name == strings.ToUpper(name) && hasLetter(name)
}

// centredName: a centred line that is a name in capitals, with letters
// (not a garbled font's signs).
func centredName(text string) bool {
	n := 0
	for _, r := range cueBase(text) {
		if unicode.IsLetter(r) {
			n++
		}
	}
	return n >= 2 && nameLike(text) && cueCaps(text)
}

// cueBase is a name without the parentheticals on its line, one or more:
// "ZAMENHOF (voice-over)(con't)" is ZAMENHOF.
func cueBase(text string) string {
	text = honorific.ReplaceAllString(text, "")
	for {
		k := trailingParen.FindStringIndex(text)
		if k == nil || k[0] == 0 {
			return text
		}
		text = text[:k[0]]
	}
}

// parenthetical: a line that starts as a parenthetical does, not a
// name's extension alone ("(CONT'D)", "(V.O.)", where a name's line
// went on or its name was lost).
func parenthetical(text string) bool {
	if !strings.HasPrefix(text, "(") {
		return false
	}
	inner, _, _ := strings.Cut(strings.TrimPrefix(text, "("), ")")
	return !extension.MatchString(strings.TrimSpace(inner))
}

// parenUnder: n is a parenthetical, as deep as a speech or deeper.
func parenUnder(n *line, margin float64) bool {
	return n != nil && parenLine(n.text()) && n.x()-margin >= dialogueFrom
}

// marginCue: a name in capitals with its extension, (CONT'D), (V.O.) or
// (O.S.), which no heading or line of action has.
func marginCue(text string) bool {
	m := gluedCue.FindStringSubmatch(text)
	return m != nil && nameLike(text) && extension.MatchString(m[2])
}

// numberCue: a name that is a number ("22", "22 (V.O.)", as a character
// may be called), with a speech at the speech's indent under it (the
// caller's speechUnder): no page or scene number has one there.
// (Not one of ones and noughts: an OCR layer reads a revision's bar as
// "1", "11".)
func numberCue(text string, next *line) bool {
	m := numberName.FindStringSubmatch(text)
	return next != nil && m != nil && strings.ContainsAny(m[1], "23456789")
}

var numberName = regexp.MustCompile(`^([0-9]{1,3})( \([^()]+\))?$`)

// startsDash: the text starts with a dash (a shot's words going on).
func startsDash(text string) bool {
	r, _ := utf8.DecodeRuneInString(text)
	return r == '-' || r == '—' || r == '–'
}

// parenLine: a whole line in parentheses, or in more than one pair
// ("(To Amos)(no caption)").
func parenLine(text string) bool {
	return strings.HasPrefix(text, "(") && strings.HasSuffix(text, ")") &&
		(strings.Count(text, "(") == 1 || parenStart(text))
}

// upperStart: the text's first n words are in capitals.
func upperStart(text string, n int) bool {
	ws := strings.Fields(text)
	if len(ws) < n {
		return false
	}
	for _, w := range ws[:n] {
		if w != strings.ToUpper(w) {
			return false
		}
	}
	return true
}

// nameLike: a name in capitals, short, before a parenthetical or not.
func nameLike(text string) bool {
	name := strings.TrimSpace(cueBase(text))
	return !parenthetical(text) && name != "" && name == strings.ToUpper(name) && hasLetter(name) &&
		len([]rune(name)) <= 30 && len(strings.Fields(name)) <= 4 && !inSpeechEnd(name) &&
		!strings.ContainsAny(name[len(name)-1:], ",;:-") &&
		!strings.HasSuffix(name, "—") && !strings.HasSuffix(name, "–")
}

// inSpeechEnd: a line that looks like a name but ends a sentence ("NO!"),
// not on initials' full stop ("J.D.", "VOICE OVER P.A.").
func inSpeechEnd(text string) bool {
	if f := strings.Fields(text); len(f) > 0 && len(f) <= 4 && initials.MatchString(f[len(f)-1]) &&
		f[len(f)-1] != "P.O.V." {
		return false
	}
	return stopped(text)
}

// stopped: the text ends as a sentence does, on initials' stop too.
func stopped(text string) bool {
	return strings.HasSuffix(text, "!") || strings.HasSuffix(text, "?") || strings.HasSuffix(text, ".")
}

var initials = regexp.MustCompile(`^(\p{Lu}\.){2,}$`)

func centred(l line, left, right float64) bool {
	return math.Abs((l.x()-left)-(right-l.end())) < 0.3
}

// headingMargin is the action's margin where the scene headings say it is
// further left than margin (the leftmost indent with a seventh of the
// lines): in a script mostly talk, the action is less than that, and the
// dialogue's indent was taken for the margin, every speech read as action.
// Headings stand at the action's margin; where most of them stand, with
// lines enough there, is the margin.
func headingMargin(ls []line, scene *regexp.Regexp, margin float64) float64 {
	heads := map[float64]int{}
	n := 0
	for _, l := range ls {
		if scene.MatchString(l.text()) {
			x := l.x()
			if l.wordsAt > 0 {
				x = l.wordsAt
			}
			heads[math.Round(x*10)/10]++
			n++
		}
	}
	best, c := 0.0, 0
	for x, k := range heads {
		if k > c || k == c && x < best {
			best, c = x, k
		}
	}
	// or, where no tenth has half of them, with the tenths beside it (a
	// scan's margin wanders: 1.3 and 1.4)
	near := 0.05
	if c*2 < n {
		near = 0.15
		for x, own := range heads {
			k := heads[math.Round((x-0.1)*10)/10] + own + heads[math.Round((x+0.1)*10)/10]
			if k > c || k == c && (own > heads[best] || own == heads[best] && x < best) {
				best, c = x, k
			}
		}
	}
	if n < 5 || c*2 < n || best > margin-0.3 {
		return margin
	}
	// and action there: lines in lower case, not headings (a typescript's
	// scene numbers before its headings and shots stand left of the action)
	at := 0
	for _, l := range ls {
		if t, d := l.text(), math.Round(l.x()*10)/10-best; math.Abs(d) < near && !scene.MatchString(t) &&
			strings.ToUpper(t) != t {
			at++
		}
	}
	if at < max(5, len(ls)/40) {
		return margin
	}
	return best
}

// speechMargin is the action's margin where the lines at margin are all
// speech: a scene of talk and no action (or too little of it to count),
// whose speech's indent actionMargin took for the margin, every name
// then read as action. Nearly every paragraph that starts at margin
// stands under a name in capitals further in (a parenthetical between
// them or not); the margin is then where the lines left of it stand
// (its headings, its few lines of action) an inch or so further left,
// else the usual speech's indent (speechAt) left of it.
func speechMargin(ls []line, step, margin float64) float64 {
	if !speechAtMargin(ls, step, margin) {
		return margin
	}
	left := map[float64]int{}
	for _, l := range ls {
		x := l.x()
		if l.wordsAt > 0 {
			x = l.wordsAt
		}
		if d := margin - x; d >= speechAt-0.5 && d <= speechAt+0.5 {
			left[math.Round(x*10)/10]++
		}
	}
	best, c := margin-speechAt, 0
	for x, k := range left {
		if k > c || k == c && x < best {
			best, c = x, k
		}
	}
	return best
}

// speechAtMargin: nearly every paragraph that starts at margin (three
// or more) stands under a name in capitals further in, a
// parenthetical between them or not.
func speechAtMargin(ls []line, step, margin float64) bool {
	at := func(l line) bool { return math.Abs(l.x()-margin) < 0.1 }
	starts, under := 0, 0
	for i, l := range ls {
		if !at(l) {
			continue
		}
		if lineAbove(ls, i-1, step) && at(ls[i-1]) {
			continue // the paragraph goes on
		}
		starts++
		if underName(ls, i, step, margin) {
			under++
		}
	}
	return starts >= 3 && under*10 >= starts*9
}

// lineAbove: line j is right above the next, on its page.
func lineAbove(ls []line, j int, step float64) bool {
	return j >= 0 && ls[j].Page == ls[j+1].Page && ls[j+1].Y-ls[j].Y <= 1.5*step
}

// underName: line i stands under a name in capitals further in than
// margin, a parenthetical (a few lines) between them or not.
func underName(ls []line, i int, step, margin float64) bool {
	for j := i - 1; lineAbove(ls, j, step) && j >= i-4 && ls[j].x()-margin > 0.3; j-- {
		t := ls[j].text()
		if ls[j].upper() && !parenLine(t) && nameLike(cueName(t)) {
			return true
		}
		if !parenStart(t) && !strings.HasSuffix(t, ")") {
			return false
		}
	}
	return false
}

// actionMargin is the leftmost indent that many lines have: the action's.
func actionMargin(ls []line) float64 {
	counts := map[float64]int{}
	for _, l := range ls {
		counts[math.Round(l.x()*10)/10]++
	}
	var xs []float64
	for x := range counts {
		xs = append(xs, x)
	}
	sort.Float64s(xs)
	bin := func(x float64) int { return counts[math.Round(x*10)/10] }
	for _, x := range xs {
		// enough lines that stray marks in the margin (an OCR layer's
		// noise, line numbers) are not taken for it; a scan's margin
		// wanders, over two tenths (0.7 and 0.8)
		if counts[x] >= max(2, len(ls)/7) {
			return x
		}
		if up := math.Round((x+0.1)*10) / 10; counts[x]+bin(up) >= max(2, len(ls)/7) && counts[x] >= max(2, len(ls)/30) {
			return x
		}
	}
	return xs[0]
}

// lineStep is the usual distance between lines (12 pt for Courier 12):
// the most common gap, or half of it if that is common too (then the
// most common gap is a blank line).
func lineStep(ls []line) float64 {
	if len(ls) > 0 && ls[0].typed {
		return textStep // a text's: known, however few its lines
	}
	counts := map[int]int{} // gaps in hundredths of an inch
	for i := 1; i < len(ls); i++ {
		if g := ls[i].Y - ls[i-1].Y; ls[i].Page == ls[i-1].Page && g > 0.08 && g < 0.6 {
			counts[int(math.Round(g*100))]++
		}
	}
	near := func(g int) int { return counts[g-1] + counts[g] + counts[g+1] }
	best, n := 0, 0
	for g := range counts {
		if c := near(g); c > n || (c == n && g < best) {
			best, n = g, c
		}
	}
	if best == 0 {
		return 1.0 / 6
	}
	// (common: more than a few, which a scan's stray marks between the
	// lines make)
	if half := (best + 1) / 2; near(half) >= max(2, n/10) && half >= 9 {
		best = half
	}
	return float64(best) / 100
}

// cleanPage leaves out what is not the script: page numbers, (MORE),
// CONTINUED; scene numbers in the margins go to the end of their heading.
// label is the page's number it left out ("12A"; "" none).
//
//nolint:gocyclo // long-standing; its scene pattern became a parameter
func cleanPage(ls []line, running map[string]bool, marks markColumns, scene *regexp.Regexp,
	width float64) (out []line, label string) {
	ls = strayNumbers(strayMarks(ls, width))
	inRunning := "" // a page number at a running line's end
	for i, l := range ls {
		// a revision's mark in the right margin, apart from the text: stars,
		// or the glyph the script sets there as its mark ("+", "#")
		if n := len(l.Runs); n >= 2 && inMarkMargin(l, width) &&
			(revisionMark.MatchString(l.Runs[n-1].Text) || marks.mark(l.Runs[n-1], l)) {
			l.Runs, l.revised = l.Runs[:n-1], true
		} else if last := l.Runs[n-1]; last.End > width-1.0 && trailingMark.MatchString(last.Text) {
			// or run into it, where the text reaches the margin
			last.Text = trailingMark.ReplaceAllString(last.Text, "")
			l.Runs = append(append([]run(nil), l.Runs[:n-1]...), last)
			l.revised = true
		} else if m := numberMark.FindStringSubmatch(last.Text); n >= 2 && m != nil && last.X > 0.75*width &&
			(m[2][0] == '*' || marks.has(m[2], l)) && numberedLine(l, m[1], scene) {
			// or run into a heading's scene number there (its stars, or the
			// script's own mark)
			last.Text = m[1]
			l.Runs = append(append([]run(nil), l.Runs[:n-1]...), last)
			l.revised = true
		}
		// or among the words, where a PDF placed it short of the margin
		// ("floor. * He slips"): one word of stars beside words is a mark,
		// not text (two are a pair around words: "* sigh *"; "* * *"
		// alone stays)
		// (not a bullet, a star starting a paragraph: "* We see them")
		bullet := revisionMark.MatchString(strings.Fields(l.text())[0]) && (i == 0 || l.Y-ls[i-1].Y > 0.25)
		if marks, words := starWords(l); marks == 1 && words > 0 && !starred(l.text()) && !bullet {
			l = withoutStars(l)
			l.revised = true
		}
		t := l.text()
		if running[runningKey(l)] {
			inRunning = cmp.Or(inRunning, runningLabel(l))
			continue
		}
		// a stray mark alone on a line (a scan's dust: "•", "'")
		if len([]rune(t)) <= 2 && !strings.ContainsFunc(t, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			continue
		}
		top := i < 2 && l.Y < 0.9
		bottom := i >= len(ls)-2 && l.nearFoot(1.0)
		// a page number a little lower (or higher), not at the margin: in
		// the right corner or the middle, where scene numbers do not stand
		top = top || i < 3 && (l.Y < 1.25 && l.x() > 0.4*width || l.Y < 1.5 && l.x() > 0.75*width)
		bottom = bottom || i >= len(ls)-3 && l.nearFoot(1.25) && l.x() > 0.4*width
		switch {
		case (top || bottom) && pageNumbers(t):
			label = cmp.Or(label, pageLabel(t))
			continue
		case more.MatchString(t), continuedLine(l), allMore(l):
			continue
		}
		// a scene number before a heading's words in one run: 12. INT. HOUSE
		if m := numberedHeading.FindStringSubmatch(l.Runs[0].Text); m != nil && scene.MatchString(m[2]) {
			first := l.Runs[0]
			// (where its words stand in the run, by its characters' width:
			// a typescript's "9    INT. KITCHEN", the heading at the
			// action's margin, its number left of it; for headingMargin)
			if n := len([]rune(first.Text)); n > 0 {
				l.wordsAt = first.X + (first.End-first.X)/float64(n)*float64(len([]rune(first.Text))-len([]rune(m[2])))
			}
			l.Runs = append([]run{{X: first.X, End: first.X, Text: m[1]}, {X: first.X, End: first.End, Text: m[2]}}, l.Runs[1:]...)
		}
		// a scene number left (and right) of a heading
		if len(l.Runs) >= 2 && sceneNumber.MatchString(l.Runs[0].Text) {
			num := strings.TrimSuffix(l.Runs[0].Text, ".")
			rest := l.Runs[1:]
			if n := len(rest); n >= 1 && strings.TrimSuffix(rest[n-1].Text, ".") == num {
				l.numbered = true
				if n == 1 { // the numbers only: a heading without words
					l.Runs = []run{{X: rest[0].X, End: rest[0].X, Text: "#" + num + "#"}}
					out = append(out, l)
					continue
				}
				rest = rest[:n-1]
			}
			if t := pdfread.JoinRuns(rest); scene.MatchString(t) || t == strings.ToUpper(t) {
				l.numberAt = l.Runs[0].X
				l.Runs = append(append([]run(nil), rest...), run{X: rest[len(rest)-1].End, End: rest[len(rest)-1].End, Text: "#" + num + "#"})
			}
		}
		l.Runs = headingTime(l.Runs, scene)
		// or only right of it
		if n := len(l.Runs); n >= 2 && sceneNumber.MatchString(l.Runs[n-1].Text) && l.Runs[n-1].X > width*6.0/8.5 &&
			!strings.HasSuffix(l.Runs[n-2].Text, "#") && scene.MatchString(pdfread.JoinRuns(l.Runs[:n-1])) {
			num := strings.TrimSuffix(l.Runs[n-1].Text, ".")
			l.Runs = append(append([]run(nil), l.Runs[:n-1]...), run{X: l.Runs[n-2].End, End: l.Runs[n-2].End, Text: "#" + num + "#"})
		} else if n >= 2 && elementNumber.MatchString(l.Runs[n-1].Text) && l.Runs[n-1].X > 0.75*width &&
			l.Runs[n-1].X-l.Runs[n-2].End > 0.3 && !scene.MatchString(pdfread.JoinRuns(l.Runs[:n-1])) &&
			strings.Fields(l.Runs[0].Text)[0] != l.Runs[n-1].Text {
			// (not a numbered shot's number, the same on the left: "20 TINA
			// rises. 20")
			// an element's number in the right margin, beside a name or a
			// line of action (an animated show's "RICK      3O"): not text,
			// not a second name beside the first
			l.Runs = l.Runs[:n-1]
		}
		out = append(out, l)
	}
	return out, cmp.Or(label, inRunning)
}

// numberedLine: l is a heading with its scene number num at its right:
// the same number at its left, or a heading's words before it (not a
// page's header with its page number, "SHOW YELLOW 3*").
func numberedLine(l line, num string, scene *regexp.Regexp) bool {
	first := strings.Fields(l.Runs[0].Text)
	return len(first) > 0 && strings.TrimSuffix(first[0], ".") == strings.TrimSuffix(num, ".") ||
		scene.MatchString(pdfread.JoinRuns(l.Runs[:len(l.Runs)-1]))
}

// continuedLine: CONTINUED, between its scene's numbers or not: 56
// CONTINUED: (2) 56.
func continuedLine(l line) bool {
	core := l.Runs
	if len(core) >= 2 && sceneNumber.MatchString(core[0].Text) {
		core = core[1:]
	}
	if len(core) >= 2 && sceneNumber.MatchString(core[len(core)-1].Text) {
		core = core[:len(core)-1]
	}
	ct := strings.ToUpper(pdfread.JoinRuns(core))
	if m := numberedHeading.FindStringSubmatch(ct); m != nil && len(core) == len(l.Runs)-1 { // 137A CONTINUED: 137A
		ct = m[2]
	}
	if continued.MatchString(ct) {
		return true
	}
	// or its scene numbers in the same run: "56 CONTINUED: (2) 56"
	f := strings.Fields(ct)
	if len(f) < 2 {
		return false
	}
	if marginNumber.MatchString(f[0]) {
		f = f[1:]
	}
	if len(f) >= 2 && marginNumber.MatchString(f[len(f)-1]) {
		f = f[:len(f)-1]
	}
	return continued.MatchString(strings.Join(f, " "))
}

// headingTime is a heading's runs with a part a format set apart at
// the right of its line put back where Fountain has it (the format's
// heading parts: rules.HeadingSlot): its time of day after a dash (INT.
// KITCHEN … DAY: one of the words of a time, or any word or two in
// capitals after a heading's words: MOVING), or its scene word before
// it (KITCHEN - DAY … INT.); its scene number (#12#) after them kept. The
// runs as they are for any other line.
func headingTime(runs []run, scene *regexp.Regexp) []run {
	n := len(runs)
	var num []run
	if n >= 3 && strings.HasPrefix(runs[n-1].Text, "#") {
		num, n = runs[n-1:], n-1
	}
	if n < 2 || runs[n-1].X-runs[n-2].End < 1.0 {
		return runs
	}
	head, part := pdfread.JoinRuns(runs[:n-1]), strings.TrimSpace(runs[n-1].Text)
	var text string
	switch {
	case !scene.MatchString(head) && len(strings.Fields(part)) == 1 && scene.MatchString(part+" ") &&
		head == strings.ToUpper(head):
		text = part + " " + head // its scene word
	case scene.MatchString(head) && (timeAlone.MatchString(part) || partAlone(part)):
		text = strings.TrimRight(head, " -–—") + " - " + part
	default:
		return runs
	}
	first, last := runs[0], runs[n-2]
	end := last.End
	if k := len([]rune(head)); k > 0 { // (where it would end, set on: by its characters' width)
		end = first.X + (last.End-first.X)/float64(k)*float64(len([]rune(text)))
	}
	joined := first // (its style the heading's)
	joined.End, joined.Text, joined.Wide = end, text, nil
	return append([]run{joined}, num...)
}

// partAlone: t, set apart at the right of a heading's line, is a part of
// the heading a format put there: a word or two in capitals, letters
// only (not a scene number, a revision's mark or a bracket's note).
func partAlone(t string) bool {
	ws := strings.Fields(t)
	if len(ws) == 0 || len(ws) > 2 || t != strings.ToUpper(t) || markGlyph(t) != "" {
		return false
	}
	for _, r := range t {
		if !unicode.IsLetter(r) && r != ' ' && r != '.' && r != '\'' && r != '-' {
			return false
		}
	}
	return true
}

// inMarkMargin: a line's last run stands in the right margin, apart from
// the text before it, where a revision's mark does.
func inMarkMargin(l line, width float64) bool {
	n := len(l.Runs)
	if n < 2 {
		return false
	}
	m := l.Runs[n-1]
	return m.X > width-1.25 && (m.X-l.Runs[n-2].End > 0.15 || m.X > width-1.0)
}

// markGlyph is the glyph a mark t is made of ("+" of "+" or "++"): one
// sign, once or a few times over; not a letter, a digit, nor what ends,
// quotes or brackets text; or an X in brackets, "(X)", as some studios
// mark. "" for none.
func markGlyph(t string) string {
	if bracketX.MatchString(t) {
		return "(X)"
	}
	rs := []rune(strings.TrimSpace(t))
	if len(rs) == 0 || len(rs) > 3 {
		return ""
	}
	for _, r := range rs[1:] {
		if r != rs[0] {
			return ""
		}
	}
	r := rs[0]
	if !unicode.IsPunct(r) && !unicode.IsSymbol(r) || strings.ContainsRune(".,:;!?-‐–—'\"‘’“”«»()[]{}/\\_`´", r) {
		return ""
	}
	return string(r)
}

var bracketX = regexp.MustCompile(`^\s*\(\s*X\s*\)\s*$`)

// numberMark is a scene number in the right margin with a revision's
// mark run into it: "83*", "39A(X)", "12A (X)".
var numberMark = regexp.MustCompile(`^([A-Z]?[0-9]+[A-Z]{0,3}\.?)\s*(\*+|\(\s*X\s*\))$`)

// markColumns are the glyphs other than stars a script sets in its right
// margin as revision marks, each with where it stands (inches from the
// page's left edge).
type markColumns map[string]float64

// mark: r, the last run of l, is one of the script's marks where it sets
// them.
func (m markColumns) mark(r run, l line) bool {
	at, ok := m[markGlyph(r.Text)]
	return ok && !l.scanned && !l.ocr && math.Abs(r.X-at) < 0.2
}

// has: t is one of the script's marks, wherever it stands.
func (m markColumns) has(t string, l line) bool {
	_, ok := m[markGlyph(t)]
	return ok && !l.scanned && !l.ocr
}

// marginMarks are the glyphs other than stars ("+", "#", "•") a script
// sets in the right margin beside its lines as revision marks: one glyph,
// apart from the text, at one place on three lines or more, and less
// often in the text. A glyph there once or twice is a stray mark, not a
// revision (a coloured line beside it stays a colour, not a revised
// line). Not on scanned pages, whose specks stand there as often.
func marginMarks(pages [][]line, width float64) markColumns {
	type key struct {
		glyph string
		at    int // in tenths of an inch
	}
	count := map[key]int{}
	var text strings.Builder // the rest: where else the glyphs stand
	for _, p := range pages {
		for _, l := range p {
			runs := l.Runs
			if !l.scanned && !l.ocr && inMarkMargin(l, width) {
				last := l.Runs[len(l.Runs)-1]
				if g := markGlyph(last.Text); g != "" && g != "*" {
					count[key{g, int(math.Round(last.X * 10))}]++
					runs = runs[:len(runs)-1]
				}
			}
			text.WriteString(pdfread.JoinRuns(runs))
		}
	}
	m := markColumns{}
	best := map[string]int{}
	rest := text.String()
	for k, c := range count {
		// a column a tenth either side
		c += count[key{k.glyph, k.at - 1}] + count[key{k.glyph, k.at + 1}]
		// (not a glyph the text has more often: an OCR layer's dots read
		// as "•" after its words and among them)
		if c >= 3 && c > best[k.glyph] && strings.Count(rest, k.glyph) < c {
			m[k.glyph], best[k.glyph] = float64(k.at)/10, c
		}
	}
	return m
}

// pageNumbers: a page number, or the same one twice on its line (a
// page's number drawn twice, a little apart: "3. 3.").
func pageNumbers(t string) bool {
	f := strings.Fields(t)
	return pageNumber.MatchString(t) || len(f) == 2 && f[0] == f[1] && pageNumber.MatchString(f[0])
}

// starWords counts a line's words that are only stars, and the others.
func starWords(l line) (marks, words int) {
	for _, r := range l.Runs {
		for _, f := range strings.Fields(r.Text) {
			if revisionMark.MatchString(f) {
				marks++
			} else {
				words++
			}
		}
	}
	return marks, words
}

// starred: words between stars ("** INTERCUT **"), a decoration.
func starred(t string) bool {
	f := strings.Fields(t)
	return len(f) >= 3 && revisionMark.MatchString(f[0]) && revisionMark.MatchString(f[len(f)-1])
}

// withoutStars is the line without its words that are only stars.
func withoutStars(l line) line {
	var runs []run
	for _, r := range l.Runs {
		var keep []string
		for _, f := range strings.Fields(r.Text) {
			if !revisionMark.MatchString(f) {
				keep = append(keep, f)
			}
		}
		if len(keep) > 0 {
			r.Text = strings.Join(keep, " ")
			runs = append(runs, r)
		}
	}
	l.Runs = runs
	return l
}

// strayMarks leaves out what a scan's text layer read as a number or a
// letter where no text is: an apostrophe set a little above its line,
// read as "1", "I" or "1 1" over the words of "I m" or "didn t" (closer
// to them than any line's step, within their span); a mark at the
// paper's edge, half an inch from it or less, with no letter or digit
// but these ("0", "l~~", "1,").
func strayMarks(ls []line, width float64) []line {
	mark := func(t string) bool {
		t = strings.ReplaceAll(t, " ", "")
		return t != "" && len([]rune(t)) <= 3 && strings.Trim(t, "01Il|") == ""
	}
	over := func(l line, j int) bool {
		if j < 0 || j >= len(ls) {
			return false
		}
		n := ls[j]
		return n.Page == l.Page && math.Abs(n.Y-l.Y) < 0.08 && l.x() >= n.x() && l.end() <= n.end()+0.05 &&
			len([]rune(n.text())) > 6 && hasLetter(n.text())
	}
	var out []line
	for i, l := range ls {
		t := strings.TrimSpace(l.text())
		if mark(t) && (over(l, i-1) || over(l, i+1)) {
			continue
		}
		// (not a heading's number in its row: "14 OMITTED" / "14")
		if junk := strings.Trim(t, "01Il|,.~'`-_ "); (junk == "" || !strings.ContainsFunc(junk, isAlnum)) &&
			len([]rune(t)) <= 3 && (l.end() < 0.5 || l.x() > width-0.5) && !besideHeading(ls, i) {
			continue
		}
		out = append(out, l)
	}
	return out
}

// isAlnum: a letter or a digit.
func isAlnum(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// besideHeading: a line in capitals stands in line i's row (its scene
// number's).
func besideHeading(ls []line, i int) bool {
	for _, j := range []int{i - 2, i - 1, i + 1, i + 2} {
		if j >= 0 && j < len(ls) && ls[j].Page == ls[i].Page && math.Abs(ls[j].Y-ls[i].Y) < 0.12 && ls[j].upper() {
			return true
		}
	}
	return false
}

// strayNumbers folds a scene number that an OCR layer set a little above
// or below its line (not on its row: "1" / "ROCKY'S CORNER" / "1") into
// that line: a heading in capitals at the margin takes it as its number
// (and its twin on the other side goes); beside anything else (a name,
// CONTINUED) it stays as it was read.
func strayNumbers(ls []line) []line {
	lone := func(l line) bool { return len(l.Runs) == 1 && sceneNumber.MatchString(l.Runs[0].Text) }
	var out []line
	drop := map[int]bool{}
	for i, l := range ls {
		if !lone(l) {
			continue
		}
		near := func(j int) bool {
			return j >= 0 && j < len(ls) && j != i && ls[j].Page == l.Page && math.Abs(ls[j].Y-l.Y) < 0.12
		}
		for _, j := range []int{i - 1, i + 1, i - 2, i + 2} {
			if !near(j) || lone(ls[j]) || !hasLetter(ls[j].text()) {
				continue
			}
			n := ls[j]
			t := n.text()
			// its twin in the heading's own row, the heading in capitals:
			// "3 ROCKY'S CORNER" / "3" (it goes; the line is numbered, a
			// heading, unless it is "11 CONTINUED:")
			if num := strings.TrimSuffix(l.Runs[0].Text, "."); len(n.Runs) >= 2 && t == strings.ToUpper(t) &&
				n.Y > 1.25 && !n.nearFoot(1.25) && strings.TrimSuffix(n.Runs[0].Text, ".") == num && n.x() < 2.5 {
				if !strings.Contains(t, "CONT") {
					n.numbered = true
					ls[j] = n
				}
				drop[i] = true
				break
			}
			// (not a running header near the page's edge: "REVISED - 6/27/78")
			heading := t == strings.ToUpper(t) && n.x() < 2.5 && n.Y > 1.25 && !n.nearFoot(1.25) && !strings.HasSuffix(t, "#") &&
				!strings.Contains(t, "CONTINUED") && !strings.Contains(t, "(MORE)") &&
				!sceneNumber.MatchString(n.Runs[len(n.Runs)-1].Text) && !sceneNumber.MatchString(n.Runs[0].Text)
			if heading {
				num := strings.TrimSuffix(l.Runs[0].Text, ".")
				last := n.Runs[len(n.Runs)-1]
				n.Runs = append(append([]run(nil), n.Runs...), run{X: last.End, End: last.End, Text: "#" + num + "#"})
				n.numbered = true
				ls[j] = n
				drop[i] = true
			} else if strings.HasSuffix(t, "#") && n.numbered {
				drop[i] = true // its other number
			}
			break
		}
	}
	if len(drop) == 0 {
		return ls
	}
	for i, l := range ls {
		if !drop[i] {
			out = append(out, l)
		}
	}
	return out
}

// dualBlock reads dual dialogue starting at line i: two upper-case names
// on one line, then lines with a run in each column. It returns where the
// block ends and its lines, or nil.
func dualBlock(ls []line, i int, margin, width float64) (int, lex.Screenplay) {
	l := ls[i]
	mid := width / 2
	// (a letter, not a revision's mark beside the name: "JILLY   •")
	name := func(t string) bool {
		return t == strings.ToUpper(t) && strings.ContainsFunc(t, unicode.IsLetter) && !stopped(t)
	}
	// (not a heading and its scene number: "#78A#")
	if len(l.Runs) != 2 || l.Runs[0].X > mid || l.Runs[1].X < mid || !name(l.Runs[0].Text) || !name(l.Runs[1].Text) ||
		strings.HasPrefix(l.Runs[1].Text, "#") ||
		// (nor a heading and its number at the right: "169-B")
		sceneNumber.MatchString(l.Runs[0].Text) || sceneNumber.MatchString(l.Runs[1].Text) {
		return 0, nil
	}
	var cols [2][]string
	step := lineStep(ls)
	j := i
	for ; j < len(ls); j++ {
		if j > i && (ls[j].Page != ls[j-1].Page || ls[j].Y-ls[j-1].Y > 1.5*step) {
			break
		}
		for _, r := range ls[j].Runs {
			c := 0
			if r.X >= mid {
				c = 1
			}
			cols[c] = append(cols[c], r.Text)
		}
	}
	out := lex.Screenplay{{Type: lex.TypeDualOpen}}
	for c, col := range cols {
		if c == 1 {
			out = append(out, lex.Line{Type: lex.TypeDualNext})
		}
		for k, t := range col {
			switch {
			case k == 0:
				out = append(out, lex.Line{Type: lex.TypeSpeaker, Contents: contd.ReplaceAllString(t, "")})
			case len(out) > 0 && out[len(out)-1].Type == lex.TypeParen && wrappedParen(out[len(out)-1].Contents, col[k:]):
				// a parenthetical wrapped in its narrow column goes on
				out[len(out)-1].Contents = joinWrapped(out[len(out)-1].Contents, t)
			case strings.HasPrefix(t, "("):
				out = append(out, lex.Line{Type: lex.TypeParen, Contents: t})
			case len(out) > 0 && out[len(out)-1].Type == lex.TypeDialog:
				out[len(out)-1].Contents += " " + t
			default:
				out = append(out, lex.Line{Type: lex.TypeDialog, Contents: t})
			}
		}
	}
	return j, append(out, lex.Line{Type: lex.TypeDualClose})
}

// wrappedParen: the parenthetical p, not closed yet, goes on on the
// lines rest starts with: it has words (not a stray bracket, or an OCR's
// shreds), and one of the next few lines closes it before another opens.
func wrappedParen(p string, rest []string) bool {
	if !openParen(p) || letters(p) < 3 {
		return false
	}
	for k, t := range rest {
		switch {
		case k >= 6 || k > 0 && strings.HasPrefix(t, "("):
			return false
		case strings.Contains(t, ")"):
			return true
		}
	}
	return false
}

// titlePage reads a first page without scenes or speeches as the title
// page: the title, the credit ("Written by") and the author centred in
// the upper part, the rest (contact, draft) as details.
//
// Names are colours of a revision order of one's own, for its list.
//
//nolint:gocyclo // long-standing; its scene pattern became a parameter
func titlePage(ls []line, width float64, scene *regexp.Regexp, names ...string) (lex.Screenplay, bool) {
	if len(ls) == 0 || len(ls) > 30 {
		return nil, false
	}
	for _, l := range ls {
		for _, r := range l.Runs { // a heading, with or without a scene number
			if scene.MatchString(r.Text) {
				return nil, false
			}
		}
	}
	if speeches(ls, width) >= 2 {
		return nil, false // a page of talk, its names centred enough to pass for a title
	}
	out := lex.Screenplay{{Type: lex.TypeTitlePage}}
	// the centred lines in the upper half are the title, the credit and
	// the author, in that order; the rest are details. With a credit line
	// ("Written by", "Written and directed by"), all above it is the
	// title, a line of its own each ("STAR WARS" / "EPISODE IV" / ...).
	fields := []string{"Title", "Credit", "Author"}
	stage, meta := 0, false
	credit := hasCreditLine(ls, width)
	rw := newRevisionWords(names...)
	coloured := false // the list names a colour: a Production Draft in it is White
	for _, l := range ls {
		if _, _, ok := rw.listed(l.text(), false); ok {
			coloured = true
		}
	}
	for i, l := range ls {
		t := l.text()
		if pageNumber.MatchString(t) {
			continue
		}
		// a line of the list of the revision sets (or a column of the line:
		// "Imagine Television      Green Pages 3/26/03")
		if k := listedFrom(l, rw, coloured); stage > 0 && k >= 0 {
			meta = true
			if k > 0 {
				t = pdfread.JoinRuns(l.Runs[:k])
				out = append(out, lex.Line{Type: detailKey(t), Contents: t})
			}
			out = append(out, lex.Line{Type: revisionsKey, Contents: pdfread.JoinRuns(l.Runs[k:])})
			continue
		}
		// what the script is based on (or a detail), on its lines: "Based
		// on the novel" / "by" / "A. Writer"
		after := ""
		if i+1 < len(ls) {
			after = ls[i+1].text()
		}
		if n := len(out); n > 0 && meta && detailKeys[out[n-1].Type] && !sourceStart.MatchString(t) &&
			detailGoesOn(out[n-1].Type == sourceKey, out[n-1].Contents, t, after) {
			if strings.HasSuffix(out[n-1].Contents, ":") {
				out = append(out, lex.Line{Type: out[n-1].Type, Contents: t})
			} else {
				out[n-1].Contents += " " + t
			}
			continue
		}
		if sourceStart.MatchString(t) {
			meta = true
			out = append(out, lex.Line{Type: sourceKey, Contents: t})
			continue
		}
		isCentred := math.Abs((l.x()+l.end())/2-width/2) < 0.6
		// (a draft's date under the author is not the author's)
		if isCentred && l.Y < l.height()*7/11 && !meta && (stage < len(fields) || !draftLine(t)) {
			switch {
			case credit && stage == 1 && !creditLine.MatchString(t):
				out = append(out, lex.Line{Type: "Title", Contents: t}) // the title goes on
			case stage < len(fields):
				// no credit line ("Written by")? then the second is the author
				if stage == 1 && !creditLine.MatchString(t) && len(ls) > 0 && !hasCredit(ls, width) {
					stage = 2
				}
				out = append(out, lex.Line{Type: fields[stage], Contents: t})
				stage++
			default:
				out[len(out)-1].Contents += " " + t
			}
			continue
		}
		// (a revision's line in the page's top right corner, before the
		// title, is not yet the details under it)
		meta = meta || stage > 0 || l.Y >= 2 || l.x() < width/2 || transition.MatchString(t) || letters(t) < 3
		out = append(out, lex.Line{Type: detailKey(t), Contents: t})
	}
	if stage == 0 {
		return nil, false
	}
	return append(out, lex.Line{Type: lex.TypeNewPage}), true
}

// speeches is how many names over their speeches a page has: a short
// line in capitals, the line right under it not in capitals, not centred
// (a title's credit is) and further left by the usual step from a name
// to its speech (half an inch to two).
func speeches(ls []line, width float64) int {
	step := lineStep(ls)
	n := 0
	for i := 0; i+1 < len(ls); i++ {
		l, u := ls[i], ls[i+1]
		if u.Page != l.Page || u.Y-l.Y > 1.5*step || !l.upper() || u.upper() || !nameLike(cueName(l.text())) {
			continue
		}
		if d := l.x() - u.x(); d >= 0.5 && d <= 2.0 && math.Abs((u.x()+u.end())/2-width/2) >= 0.6 {
			n++
		}
	}
	return n
}

// sourceKey is the title page's key of what the script is based on.
const sourceKey = "Source"

// detailKeys are the title page's keys of its details.
var detailKeys = map[lex.ElementType]bool{sourceKey: true, "Contact": true, "Draft date": true}

// detailGoesOn: a title page's detail (src so far: what the script is
// based on, a source, or a draft) goes on on its next line t (after: the
// line after it): src ends at "by" or, a source, a colon ("Based on:"),
// or t starts with "by", or the line after it does and src has none
// ("adapted from the book" / "A TITLE" / "by"); not a draft's date.
func detailGoesOn(source bool, src, t, after string) bool {
	if dateLike.MatchString(t) && !byStart.MatchString(t) || utf8.RuneCountInString(t) > 40 {
		return false // (nor a long line: a notice's sentence going on "by any means")
	}
	return byEnd.MatchString(src) || source && strings.HasSuffix(src, ":") || byStart.MatchString(t) ||
		!byWord.MatchString(src) && byStart.MatchString(after)
}

// draftLine: a title page's line is a draft's name or date ("FIRST
// DRAFT", "June 1, 1999"), not a credit ("Revisions by").
func draftLine(t string) bool {
	return dateLike.MatchString(t) && !byWord.MatchString(t)
}

var (
	byEnd   = regexp.MustCompile(`(?i)\bby$`)
	byStart = regexp.MustCompile(`(?i)^by\b`)
	byWord  = regexp.MustCompile(`(?i)\bby\b`)
)

// detailKey is the title page's key of a line below the title and author.
func detailKey(t string) string {
	switch {
	case sourceStart.MatchString(t):
		return sourceKey
	case dateLike.MatchString(t):
		return "Draft date"
	}
	return "Contact"
}

// revisionsKey is the title page's key of the list of the revision sets.
const revisionsKey = "Revisions"

// listedFrom is the run from which a title page's line is one of the
// revision sets' list, -1 if it is none.
func listedFrom(l line, rw revisionWords, original bool) int {
	for k := range l.Runs {
		if _, _, ok := rw.listed(pdfread.JoinRuns(l.Runs[k:]), original); ok {
			return k
		}
	}
	return -1
}

// hasCreditLine: whether one of the title page's centred lines in its
// upper part is a credit line ("Written by").
func hasCreditLine(ls []line, width float64) bool {
	for _, l := range ls {
		if math.Abs((l.x()+l.end())/2-width/2) < 0.6 && l.Y < l.height()*7/11 && creditLine.MatchString(l.text()) {
			return true
		}
	}
	return false
}

// hasCredit: whether the title page's centred lines are three or more
// (title, credit, author) or one of them is a credit line.
func hasCredit(ls []line, width float64) bool {
	n := 0
	for _, l := range ls {
		if math.Abs((l.x()+l.end())/2-width/2) < 0.6 && l.Y < l.height()*7/11 {
			n++
			if creditLine.MatchString(l.text()) {
				return true
			}
		}
	}
	return n >= 3
}

// runningKey is a line near the top or bottom of the page without its
// numbers, to find running headers and footers ("BLUE DRAFT 4.28.11 3.").
func runningKey(l line) string {
	// (a long line a little lower or higher too: "Title - Shooting
	// Script - date", not a name with its (CONT'D) on every other page)
	near := (l.Y < 1.25 || l.nearFoot(1.25)) && len(l.text()) >= 24 && !strings.Contains(strings.ToUpper(l.text()), "CONT")
	if l.Y > 1.0 && !l.nearFoot(1.0) && !near {
		return ""
	}
	k := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r == ' ' || r == '.' {
			return -1
		}
		return r
	}, strings.ToUpper(l.text()))
	if k == "" {
		return ""
	}
	return k
}

// runningLines are the running headers and footers: lines at the top or
// bottom that come back on a third of the pages or more.
//
// On small pages (a book's, its text 8" high or less) only a page's first
// and last line: the top and foot an 11" page's furniture is looked for
// in are a book page's text ("Bobby" over his speech, high on a third of
// the pages).
func runningLines(pages [][]line) map[string]bool {
	counts := map[string]int{}
	bottom := 0.0
	for _, p := range pages {
		for _, l := range p {
			bottom = math.Max(bottom, l.Y)
		}
	}
	small := bottom > 0 && bottom < 8
	for _, p := range pages {
		seen := map[string]bool{}
		for i, l := range p {
			if small && i > 0 && i < len(p)-1 {
				continue
			}
			if k := runningKey(l); k != "" && !seen[k] {
				seen[k] = true
				counts[k]++
			}
		}
	}
	out := map[string]bool{}
	for k, n := range counts {
		if n >= 3 && n*3 >= len(pages) {
			out[k] = true
		}
	}
	return out
}

// firstRune is s's first rune (0 for none).
func firstRune(s string) rune {
	r, _ := utf8.DecodeRuneInString(s)
	return r
}

// ocrSceneWord is an OCR line's heading numbered with a word, as
// sceneWord reads one ("" for none): its number's misread digits put
// right; without a dash, its words start with INT or EXT.
func ocrSceneWord(text string) string {
	m := ocrScene.FindStringSubmatch(text)
	if m == nil {
		return ""
	}
	rest := strings.Trim(m[4], " -–—:~=")
	if strings.TrimSpace(m[3]) == "" && !intExt.MatchString(rest) {
		return ""
	}
	// (a letter after a digit is the scene's own: 12B, 12A)
	num := m[2]
	if k := len(num) - 1; k > 0 && unicode.IsLetter(rune(num[k])) && unicode.IsDigit(rune(num[k-1])) {
		num = ocrDigits.Replace(num[:k]) + num[k:]
	} else {
		num = ocrDigits.Replace(num)
	}
	if num[0] < '0' || num[0] > '9' {
		return ""
	}
	return strings.ToUpper(rest) + " #" + num + "#"
}

// muteCues reads a name with no speech after it, and none anywhere in
// the script, as what it is printed as: a heading over a passage
// ("CREDITS", "BEFORE FINAL CREDITS" / "(To filmed images …)"), or a
// shot ("SCULLY'S POV"); centred where its lines are, else action, and
// the parentheticals under it too, in the case they are printed in.
// Only where the passage shows it is no speech: a "parenthetical" under
// it that is a paragraph of action (lines from the margin to the right
// one); or no speech after it (the script's end, a scene, a transition,
// a paragraph of action) and its parentheticals, if any, centred under
// it, not where the script's stand. A character's beat ("MIKE" /
// "(excited laugh)", at the parentheticals' indent), a name over a
// short note or a speech in a paragraph of its own ("FURHMANN" /
// "(SHOUTS …)" / "No caption." / "(In German) He's all yours!"), a name
// with its extension ("VOICE (OVER)") or with a parenthetical never
// closed (its speech misread), and a name in dual dialogue (one side may
// have no speech) stay names. A blank line goes after the passage's
// heading, where a name had none before what came next. owner (each of
// body's lines' element) is kept up to date; right is the text's right
// margin, paren where its parentheticals stand (0 not known).
func muteCues(out lex.Screenplay, body []line, owner []int, margin, right, paren float64, ds doubts) lex.Screenplay {
	ps := passages{src: map[int][]line{}, margin: margin, right: right, paren: paren}
	for a, k := range owner {
		ps.src[k] = append(ps.src[k], body[a])
	}
	speaks := speakers(out)
	names := namesOf(out, body, owner)
	dual := false
	var blanks []int // where a blank line goes in
	for k := 0; k < len(out); k++ {
		switch out[k].Type {
		case lex.TypeDualOpen:
			dual = true
		case lex.TypeDualClose:
			dual = false
		}
		if out[k].Type != lex.TypeSpeaker || dual || speaks[strings.ToUpper(baseName(out[k].Contents))] {
			continue
		}
		e, mute := ps.mute(out, k)
		if !mute {
			continue
		}
		was := slices.Clone(out[k:e])
		ps.heading(out, k, e)
		as := "action"
		if out[k].Type == lex.TypeCenter {
			as = "a heading"
		}
		if why, ok := names.Character(was[0].Contents); ok {
			ds.rows(k, e-k, lex.DoubtHeading,
				"a name with no speech under it, read as "+as+"; it may be a character's: "+why, was)
		}
		if e < len(out) && out[e].Type != lex.TypeEmpty && out[e].Type != lex.TypeNewPage {
			blanks = append(blanks, e)
		}
		k = e - 1
	}
	for b := len(blanks) - 1; b >= 0; b-- {
		e := blanks[b]
		out = slices.Insert(out, e, lex.Line{Type: lex.TypeEmpty})
		rowsInserted(owner, ds, e, 1)
	}
	return out
}

// speakers are the names that have a speech somewhere in the script,
// in capitals.
func speakers(out lex.Screenplay) map[string]bool {
	speaks := map[string]bool{}
	name := ""
	for _, l := range out {
		switch l.Type {
		case lex.TypeSpeaker:
			name = strings.ToUpper(baseName(l.Contents))
		case lex.TypeDialog:
			if name != "" {
				speaks[name] = true
			}
		case lex.TypeParen, lex.TypeEmpty, lex.TypeNewPage:
		default:
			name = ""
		}
	}
	return speaks
}

// passages are the elements' printed lines (src, by element), for
// muteCues, with the action's margin and the text's right margin.
type passages struct {
	src           map[int][]line
	margin, right float64
	paren         float64 // where the script's parentheticals stand (0 not known)
}

// full: a line of a paragraph of action, from the margin nearly to the
// right one.
func (ps passages) full(l line) bool {
	return math.Abs(l.x()-ps.margin) < 0.1 && l.end()-l.x() >= 0.75*(ps.right-ps.margin)
}

// mute: the name at k has no speech after it (see muteCues); e is where
// its parentheticals end.
func (ps passages) mute(out lex.Screenplay, k int) (e int, mute bool) {
	e, paragraph, apart, closed := ps.parens(out, k)
	// (a name with its extension, "VOICE (OVER)", is one; a
	// parenthetical not closed is a speech misread)
	if strings.Contains(out[k].Contents, "(") || !closed || len(ps.src[k]) == 0 {
		return e, false
	}
	if paragraph {
		return e, true
	}
	n := e
	for n < len(out) && (out[n].Type == lex.TypeEmpty || out[n].Type == lex.TypeNewPage) {
		n++
	}
	// what comes next is no speech: the script's end, a scene, a
	// transition, a paragraph of action
	next := n == len(out) || out[n].Type == lex.TypeScene || out[n].Type == lex.TypeTrans ||
		out[n].Type == lex.TypeAction && len(ps.src[n]) > 0 && ps.full(ps.src[n][0])
	return e, next && apart
}

// parens are the parentheticals after the name at k: where they end;
// whether one is a paragraph of action; whether all stand apart from
// where the script's parentheticals do (centred under the name, as a
// heading's note, not at the parentheticals' indent; none counts);
// and whether all are closed.
func (ps passages) parens(out lex.Screenplay, k int) (e int, paragraph, apart, closed bool) {
	apart, closed = true, true
	for e = k + 1; e < len(out) && out[e].Type == lex.TypeParen; e++ {
		ls := ps.src[e]
		paragraph = paragraph || len(ls) >= 2 && ps.full(ls[0]) && ps.full(ls[1])
		closed = closed && strings.HasSuffix(strings.TrimSpace(out[e].Contents), ")")
		for _, l := range ls {
			apart = apart && centred(l, ps.margin, ps.right) && (ps.paren == 0 || math.Abs(l.x()-ps.paren) >= 0.1)
		}
	}
	return e, paragraph, apart, closed
}

// heading makes the name at k and its parentheticals (to e) what they
// are printed as: centred, or action.
func (ps passages) heading(out lex.Screenplay, k, e int) {
	as := func(k int) lex.ElementType {
		ls := ps.src[k]
		if len(ls) == 0 {
			return lex.TypeAction
		}
		for _, l := range ls {
			if !centred(l, ps.margin, ps.right) || ps.full(l) {
				return lex.TypeAction
			}
		}
		return lex.TypeCenter
	}
	out[k].Type = as(k)
	for p := k + 1; p < e; p++ {
		out[p].Type = as(p)
		if ls := ps.src[p]; len(ls) > 0 {
			text := ls[0].text()
			for _, l := range ls[1:] {
				text = joinWrapped(text, l.text())
			}
			out[p].Contents = text
		}
	}
}

// capitalFirst: text with its first letter a capital (a paragraph that
// starts with a sentence; small caps showed none).
func capitalFirst(text string) string {
	for k, r := range text {
		if unicode.IsLetter(r) {
			return text[:k] + string(unicode.ToUpper(r)) + text[k+utf8.RuneLen(r):]
		}
	}
	return text
}
