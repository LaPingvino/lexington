// SPDX-License-Identifier: MIT

package writer

import "testing"

func TestParseMode(t *testing.T) {
	for in, want := range map[string]Mode{"": Roundtrip, "roundtrip": Roundtrip, "clean": Clean, "full": Full} {
		if got, err := ParseMode(in); err != nil || got != want {
			t.Errorf("ParseMode(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := ParseMode("tidy"); err == nil {
		t.Error("tidy is taken")
	}
	if Mode("").Clean() || !Clean.Clean() {
		t.Error("the zero Mode is not roundtrip")
	}
	if Full.Clean() {
		t.Error("full is clean")
	}
	for _, c := range []struct {
		m             Mode
		bones, blocks bool
	}{{Roundtrip, true, false}, {"", true, false}, {Clean, false, false}, {Full, true, true}} {
		if c.m.Boneyard(false) != c.bones || c.m.Boneyard(true) != c.blocks {
			t.Errorf("%q: the boneyard %v, an end block %v", c.m, c.m.Boneyard(false), c.m.Boneyard(true))
		}
	}
	for _, k := range []string{FeatNumbers, FeatLines, FeatEmphasis, FeatDual, FeatNotes, FeatCentred, FeatTitlePage, FeatTransitions,
		FeatOutline, FeatActs, FeatLyrics, FeatBoneyard} {
		if FeatureNames[k] == "" {
			t.Errorf("%s has no name", k)
		}
	}
}
