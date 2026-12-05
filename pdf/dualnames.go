package pdf

import (
	"github.com/LaPingvino/lexington/lex"
)

// planDual is how a dual dialogue's columns print, with the name once
// where PDFWriter.DualNames and the sides' names say so (lex.PlanDual,
// which the other writers print by too).
func (t *Tree) planDual(cols [2][]lex.Line) lex.DualPlan {
	return lex.PlanDual(cols, t.dual)
}

// dualKey is the element whose format a row of dual dialogue prints in.
func dualKey(typ lex.ElementType) string {
	switch typ {
	case lex.TypeSpeaker, lex.TypeDialog, lex.TypeParen:
		return "dual" + typ
	}
	return typ
}

// printShared prints a row both columns share (the name, a parenthetical,
// with what joins it on its line) at y as a row outside the columns
// prints (pr): at the Character or Parenthetical indent its rules give.
// It returns the height it took.
func (t *Tree) printShared(row lex.Line, y float64) float64 {
	t.PDF.SetY(y)
	t.pr(row)
	return t.PDF.GetY() - y
}
