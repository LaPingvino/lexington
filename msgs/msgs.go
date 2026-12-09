// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

// Package msgs is how Lexington's packages that Accolade shows the
// messages of (versions, mddoc) make them: in English here, translated
// in Accolade, which sets Translate and TranslateN to its own. Each such
// package calls them through its own T, TN and TL, which Accolade's
// i18n reads as its own keys.
package msgs

import "fmt"

// Translate makes a message from its English: a format and its
// arguments, as fmt.Sprintf; the format as it is without them.
var Translate = func(format string, args ...any) string {
	if len(args) == 0 {
		return format
	}
	return fmt.Sprintf(format, args...)
}

// TranslateN is Translate for a count: one's English or other's (n ==
// 1: one), with the arguments a, n alone if none.
var TranslateN = func(n int, one, other string, a ...any) string {
	if len(a) == 0 {
		a = []any{n}
	}
	if n == 1 {
		return fmt.Sprintf(one, a...)
	}
	return fmt.Sprintf(other, a...)
}
