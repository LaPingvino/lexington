// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package pdfw

import (
	"fmt"
	"strconv"
	"strings"
)

// Tagged PDF. A tagged document carries, beside how its pages look, the
// structure of what is on them: a tree of elements (a heading, a
// paragraph, a list and its items, a table and its cells, a figure with
// the text that describes it) whose order is the reading order and
// whose content is marked on the pages (Page.BeginContent). A screen
// reader (and a braille display) reads the tree, not the page; what is
// on a page that is no part of the text (page numbers, running headers,
// rules) is marked as an artifact (Page.BeginArtifact) and skipped.
//
// The element types are the PDF's standard ones: Document, Part, Sect,
// Div, H1–H6, P, L, LI, Lbl, LBody, Table, THead, TBody, TFoot, TR, TH,
// TD, Figure, Caption, Note, Reference, Link, Quote, BlockQuote, Code,
// Span, TOC, TOCI.

// StructTree is a tagged document's structure.
type StructTree struct {
	root        *StructElem
	all         []*StructElem
	pageParents map[*Page]int
	annots      map[int]*Annot
	nextParent  int
}

// StructElem is an element of the structure.
type StructElem struct {
	// Type is the element's type ("P", "H1", "Figure", …).
	Type string
	// Alt is a figure's (or formula's) alternative text; ActualText the
	// text that replaces the element's content; Lang its language where
	// it is not the document's; Title a title of its own.
	Alt, ActualText, Lang, Title string
	// Attrs are its attributes as a dictionary written as it is ("<< /O
	// /Table /Scope /Column >>"); "" none.
	Attrs string

	parent  *StructElem
	treeRef *StructTree // the root's
	kids    []structKid
	obj     int
}

type structKid struct {
	elem  *StructElem
	page  *Page
	mcid  int
	annot *Annot
}

// Tag makes the document tagged, if it is not yet, and is its structure's
// root element (a Document).
func (d *Document) Tag() *StructElem {
	if d.structs == nil {
		root := &StructElem{Type: "Document"}
		d.structs = &StructTree{root: root, all: []*StructElem{root}, pageParents: map[*Page]int{}, annots: map[int]*Annot{}}
		root.treeRef = d.structs
	}
	return d.structs.root
}

// Tagged reports whether the document is tagged.
func (d *Document) Tagged() bool { return d.structs != nil }

// Add adds an element of type typ to e, after its other kids.
func (e *StructElem) Add(typ string) *StructElem {
	k := &StructElem{Type: typ, parent: e}
	e.kids = append(e.kids, structKid{elem: k})
	if t := e.tree(); t != nil {
		t.all = append(t.all, k)
	}
	return k
}

// Parent is the element's parent; nil for the root.
func (e *StructElem) Parent() *StructElem { return e.parent }

func (e *StructElem) tree() *StructTree {
	r := e
	for r.parent != nil {
		r = r.parent
	}
	return r.treeRef
}

// SetStruct makes the link a's part of the structure: its element (a
// Link) gets it as a kid, after its content.
func (a *Annot) SetStruct(e *StructElem) {
	a.elem = e
	e.kids = append(e.kids, structKid{annot: a})
}

func (t *StructTree) pageParent(p *Page) int {
	if n, ok := t.pageParents[p]; ok {
		return n
	}
	n := t.nextParent
	t.nextParent++
	t.pageParents[p] = n
	return n
}

func (t *StructTree) annotParent(a *Annot) int {
	n := t.nextParent
	t.nextParent++
	t.annots[n] = a
	return n
}

// number gives the elements their objects.
func (t *StructTree) number(w *writer) {
	for _, e := range t.all {
		e.obj = w.alloc()
	}
}

// write writes the tree: its root (root) and elements, and the parent
// tree that maps the pages' marked content back to them.
//
//nolint:gocyclo,funlen // the elements, their kids of three kinds, and the parent tree in one walk
func (t *StructTree) write(w *writer, root int, pages []*Page) {
	written := map[*Page]bool{}
	for _, p := range pages {
		written[p] = true
	}
	for _, e := range t.all {
		var b strings.Builder
		parent := root
		if e.parent != nil {
			parent = e.parent.obj
		}
		fmt.Fprintf(&b, "<< /Type /StructElem /S %s /P %s", name(e.Type), ref(parent))
		var kids []string
		for _, k := range e.kids {
			switch {
			case k.elem != nil:
				kids = append(kids, ref(k.elem.obj))
			case k.annot != nil:
				if k.annot.obj != 0 {
					kids = append(kids, fmt.Sprintf("<< /Type /OBJR /Obj %s >>", ref(k.annot.obj)))
				}
			case k.page != nil && written[k.page]:
				kids = append(kids, fmt.Sprintf("<< /Type /MCR /Pg %s /MCID %d >>", ref(k.page.obj), k.mcid))
			}
		}
		if len(kids) > 0 {
			fmt.Fprintf(&b, " /K [%s]", strings.Join(kids, " "))
		}
		texts := []struct{ k, v string }{{"Alt", e.Alt}, {"ActualText", e.ActualText}, {"Lang", e.Lang}, {"T", e.Title}}
		for _, a := range texts {
			if a.v != "" {
				fmt.Fprintf(&b, " /%s %s", a.k, textString(a.v))
			}
		}
		if e.Attrs != "" {
			fmt.Fprintf(&b, " /A %s", e.Attrs)
		}
		b.WriteString(" >>")
		w.obj(e.obj, b.String())
	}
	// the parent tree
	type entry struct {
		n   int
		val string
	}
	var nums []entry
	for _, p := range pages {
		n, ok := t.pageParents[p]
		if !ok {
			continue
		}
		refs := make([]string, len(p.mcids))
		for i, e := range p.mcids {
			refs[i] = ref(e.obj)
		}
		nums = append(nums, entry{n, "[" + strings.Join(refs, " ") + "]"})
	}
	for n, a := range t.annots {
		if a.obj != 0 && a.elem != nil {
			nums = append(nums, entry{n, ref(a.elem.obj)})
		}
	}
	for i := 1; i < len(nums); i++ {
		for j := i; j > 0 && nums[j].n < nums[j-1].n; j-- {
			nums[j], nums[j-1] = nums[j-1], nums[j]
		}
	}
	parentTree := w.alloc()
	var pt strings.Builder
	pt.WriteString("<< /Nums [")
	for _, e := range nums {
		pt.WriteString(" " + strconv.Itoa(e.n) + " " + e.val)
	}
	pt.WriteString(" ] >>")
	w.obj(parentTree, pt.String())
	w.obj(root, fmt.Sprintf("<< /Type /StructTreeRoot /K [%s] /ParentTree %s /ParentTreeNextKey %d >>",
		ref(t.root.obj), ref(parentTree), t.nextParent))
}
