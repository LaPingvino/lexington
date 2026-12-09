package cff

import "errors"

// Subroutines. A CJK font's subroutines are most of its size, so the
// kept glyphs' charstrings are flattened: each call replaced by what it
// calls, and the subroutines dropped. Calls are followed by running the
// charstrings as far as the calls go: the stack of numbers (a call's
// number is the number pushed just before it) and the hints declared (a
// hintmask's bytes are as many as the stems need). A font whose calls
// cannot be followed so keeps its subroutines, those no kept glyph calls
// emptied (pruneSubrs) if that can be told.

// errArith is a charstring doing arithmetic: its calls cannot be
// followed without a full interpreter, so all subroutines are kept.
var errArith = errors.New("cff: charstring arithmetic")

type subrUse struct {
	global     [][]byte
	local      [][][]byte // by FD
	usedGlobal []bool
	usedLocal  [][]bool
	stack      []float64
	stems      int
	depth      int
	// flat: the charstring written without calls (out), lastNum where
	// in it the last number pushed starts (-1: an operator since)
	flat    bool
	out     []byte
	lastNum int
}

// numLen is the length of a charstring number starting with c, 0 if c
// starts none.
func numLen(c byte) int {
	switch {
	case c == 28:
		return 3
	case c >= 32 && c <= 246:
		return 1
	case c >= 247 && c <= 254:
		return 2
	case c == 255:
		return 5
	}
	return 0
}

// flatten is each charstring without calls (nil if their calls cannot
// be followed).
func (f *font) flatten(gsubrs [][]byte, local [][][]byte) [][]byte {
	u := &subrUse{global: gsubrs, local: local, usedGlobal: make([]bool, len(gsubrs)), flat: true}
	for _, l := range local {
		u.usedLocal = append(u.usedLocal, make([]bool, len(l)))
	}
	out := make([][]byte, len(f.charstrings))
	for g, cs := range f.charstrings {
		if len(cs) == 1 && cs[0] == 14 {
			out[g] = cs
			continue
		}
		fd := 0
		if f.fdSelect != nil {
			fd = int(f.fdSelect[g])
		}
		u.stack, u.stems, u.depth, u.out, u.lastNum = u.stack[:0], 0, 0, nil, -1
		if _, err := u.run(cs, fd); err != nil {
			return nil
		}
		out[g] = u.out
	}
	return out
}

func bias(n int) int {
	switch {
	case n < 1240:
		return 107
	case n < 33900:
		return 1131
	}
	return 32768
}

// run runs a charstring (a glyph's or a subroutine's); done is true at
// endchar.
func (u *subrUse) run(cs []byte, fd int) (done bool, err error) {
	u.depth++
	defer func() { u.depth-- }()
	if u.depth > 12 {
		return false, errors.New("cff: subroutines nested too deep")
	}
	for i := 0; i < len(cs); {
		if n := numLen(cs[i]); n > 0 {
			if i+n > len(cs) {
				return false, errors.New("cff: truncated charstring")
			}
			if u.flat {
				u.lastNum = len(u.out)
				u.out = append(u.out, cs[i:i+n]...)
			}
			u.stack = append(u.stack, number(cs[i:i+n]))
			i += n
			continue
		}
		var end int
		end, done, err = u.op(cs, i, fd)
		if done || err != nil || end < 0 {
			return done, err
		}
		i = end
	}
	return false, nil
}

// number is the charstring number b.
func number(b []byte) float64 {
	c := b[0]
	switch {
	case c == 28:
		return float64(int16(uint16(b[1])<<8 | uint16(b[2])))
	case c >= 32 && c <= 246:
		return float64(int(c) - 139)
	case c >= 247 && c <= 250:
		return float64((int(c)-247)*256 + int(b[1]) + 108)
	case c >= 251 && c <= 254:
		return float64(-(int(c)-251)*256 - int(b[1]) - 108)
	}
	return float64(int32(uint32(b[1])<<24|uint32(b[2])<<16|uint32(b[3])<<8|uint32(b[4]))) / 65536
}

// op runs the operator at cs[start]: end is where the next starts (-1:
// the charstring returns), done is true at endchar.
func (u *subrUse) op(cs []byte, start, fd int) (end int, done bool, err error) {
	c := cs[start]
	i := start + 1
	emit := func() {
		if u.flat {
			u.out = append(u.out, cs[start:i]...)
			u.lastNum = -1
		}
	}
	switch c {
	case 1, 3, 18, 23: // hstem, vstem, hstemhm, vstemhm
		u.stems += len(u.stack) / 2
	case 19, 20: // hintmask, cntrmask
		u.stems += len(u.stack) / 2 // an implied vstem
		i += (u.stems + 7) / 8
		if i > len(cs) {
			return 0, false, errors.New("cff: truncated hintmask")
		}
	case 10, 29: // callsubr, callgsubr
		done, err = u.call(c == 10, fd)
		if done || err != nil {
			return 0, done, err
		}
		return i, false, nil
	case 11: // return
		return -1, false, nil
	case 14: // endchar
		emit()
		return 0, true, nil
	case 12:
		if i >= len(cs) {
			return 0, false, errors.New("cff: truncated charstring")
		}
		i++
		if cs[i-1] < 34 { // and, or, ..., roll: arithmetic and storage
			return 0, false, errArith
		}
	}
	u.stack = u.stack[:0]
	emit()
	return i, false, nil
}

// call runs the subroutine whose number is on the stack.
func (u *subrUse) call(local bool, fd int) (done bool, err error) {
	if len(u.stack) == 0 {
		return false, errors.New("cff: call without a number")
	}
	n := int(u.stack[len(u.stack)-1])
	u.stack = u.stack[:len(u.stack)-1]
	if u.flat {
		if u.lastNum < 0 {
			return false, errArith // the number not pushed just before
		}
		u.out = u.out[:u.lastNum]
		u.lastNum = -1
	}
	subrs, used := u.global, u.usedGlobal
	if local {
		if fd >= len(u.local) {
			return false, errors.New("cff: no local subroutines")
		}
		subrs, used = u.local[fd], u.usedLocal[fd]
	}
	n += bias(len(subrs))
	if n < 0 || n >= len(subrs) {
		return false, errors.New("cff: subroutine out of range")
	}
	used[n] = true
	return u.run(subrs[n], fd)
}

// pruneSubrs empties the subroutines no kept glyph calls (f's
// charstrings already emptied where not kept); it leaves them all if
// their calls cannot be followed.
func (f *font) pruneSubrs(gsubrs [][]byte, local [][][]byte) (newG [][]byte, newL [][][]byte) {
	u := &subrUse{global: gsubrs, local: local, usedGlobal: make([]bool, len(gsubrs))}
	for _, l := range local {
		u.usedLocal = append(u.usedLocal, make([]bool, len(l)))
	}
	for g, cs := range f.charstrings {
		fd := 0
		if f.fdSelect != nil {
			fd = int(f.fdSelect[g])
		}
		u.stack, u.stems, u.depth = u.stack[:0], 0, 0
		if _, err := u.run(cs, fd); err != nil {
			return gsubrs, local
		}
	}
	ret := []byte{11}
	prune := func(subrs [][]byte, used []bool) [][]byte {
		out := make([][]byte, len(subrs))
		for i, s := range subrs {
			if used[i] {
				out[i] = s
			} else {
				out[i] = ret
			}
		}
		return out
	}
	newG = prune(gsubrs, u.usedGlobal)
	for i, l := range local {
		newL = append(newL, prune(l, u.usedLocal[i]))
	}
	return newG, newL
}
