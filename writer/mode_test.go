// SPDX-License-Identifier: MIT

package writer

import "testing"

func TestParseMode(t *testing.T) {
	for in, want := range map[string]Mode{"": Roundtrip, "roundtrip": Roundtrip, "clean": Clean} {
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
	for _, k := range []string{FeatEmphasis, FeatDual, FeatNotes, FeatCentred, FeatTitlePage, FeatTransitions,
		FeatOutline, FeatActs, FeatLyrics, FeatBoneyard} {
		if FeatureNames[k] == "" {
			t.Errorf("%s has no name", k)
		}
	}
}
