// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package pdfw

import (
	"fmt"
	"strings"
)

type outlineItem struct {
	title string
	level int
	dest  *Dest
}

// AddOutline adds an entry to the document's outline (its bookmarks), at
// a level (0 the top; an entry is under the last one before it of a
// lower level), going to dest.
func (d *Document) AddOutline(title string, level int, dest *Dest) {
	d.outline = append(d.outline, outlineItem{title, max(level, 0), dest})
}

type outlineNode struct {
	item     outlineItem
	obj      int
	parent   *outlineNode
	children []*outlineNode
}

// outlines writes the outline; its root's object, 0 if it has none.
func (w *writer) outlines(pages []*Page) int {
	root := &outlineNode{item: outlineItem{level: -1}}
	stack := []*outlineNode{root}
	for _, it := range w.d.outline {
		if w.destArray(it.dest) == "" {
			continue
		}
		for len(stack) > 1 && stack[len(stack)-1].item.level >= it.level {
			stack = stack[:len(stack)-1]
		}
		parent := stack[len(stack)-1]
		n := &outlineNode{item: it, parent: parent}
		parent.children = append(parent.children, n)
		stack = append(stack, n)
	}
	if len(root.children) == 0 {
		return 0
	}
	var number func(n *outlineNode) int
	number = func(n *outlineNode) int {
		n.obj = w.alloc()
		count := len(n.children)
		for _, c := range n.children {
			count += number(c)
		}
		return count
	}
	total := number(root) - len(root.children) + len(root.children)
	var write func(n *outlineNode)
	write = func(n *outlineNode) {
		for i, c := range n.children {
			var b strings.Builder
			fmt.Fprintf(&b, "<< /Title %s /Parent %s /Dest %s", textString(c.item.title), ref(n.obj), w.destArray(c.item.dest))
			if i > 0 {
				fmt.Fprintf(&b, " /Prev %s", ref(n.children[i-1].obj))
			}
			if i+1 < len(n.children) {
				fmt.Fprintf(&b, " /Next %s", ref(n.children[i+1].obj))
			}
			if len(c.children) > 0 {
				fmt.Fprintf(&b, " /First %s /Last %s /Count %d", ref(c.children[0].obj), ref(c.children[len(c.children)-1].obj), len(c.children))
			}
			b.WriteString(" >>")
			w.obj(c.obj, b.String())
			write(c)
		}
	}
	write(root)
	w.obj(root.obj, fmt.Sprintf("<< /Type /Outlines /First %s /Last %s /Count %d >>",
		ref(root.children[0].obj), ref(root.children[len(root.children)-1].obj), total))
	return root.obj
}

// PageLabel is how pages are numbered in a viewer from a page on: Style
// "D" (1, 2, 3), "R" (I, II), "r" (i, ii), "A" (A, B), "a" (a, b) or ""
// (the prefix alone); Prefix before the number; First the first page's
// number (0 is 1).
type PageLabel struct {
	Page   *Page
	Style  string
	Prefix string
	First  int
}

// SetPageLabel numbers the pages from l.Page on as l says.
func (d *Document) SetPageLabel(l PageLabel) { d.labels = append(d.labels, l) }

func (w *writer) pageLabels(pages []*Page) string {
	if len(w.d.labels) == 0 {
		return ""
	}
	at := map[*Page]int{}
	for i, p := range pages {
		at[p] = i
	}
	var b strings.Builder
	b.WriteString("<< /Nums [")
	seen := map[int]bool{}
	var nums []int
	byNum := map[int]PageLabel{}
	for _, l := range w.d.labels {
		i, ok := at[l.Page]
		if !ok {
			continue
		}
		if !seen[i] {
			nums = append(nums, i)
		}
		seen[i] = true
		byNum[i] = l
	}
	if len(nums) == 0 {
		return ""
	}
	if nums[0] != 0 {
		b.WriteString(" 0 << /S /D >>")
	}
	for _, i := range sortedInts(nums) {
		l := byNum[i]
		fmt.Fprintf(&b, " %d <<", i)
		if l.Style != "" {
			fmt.Fprintf(&b, " /S /%s", l.Style)
		}
		if l.Prefix != "" {
			fmt.Fprintf(&b, " /P %s", textString(l.Prefix))
		}
		if l.First > 1 {
			fmt.Fprintf(&b, " /St %d", l.First)
		}
		b.WriteString(" >>")
	}
	b.WriteString(" ] >>")
	return b.String()
}

func sortedInts(s []int) []int {
	out := append([]int(nil), s...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}
