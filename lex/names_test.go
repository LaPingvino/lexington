package lex

import (
	"strings"
	"testing"
)

// namesScript is a small screenplay in Lexington's own lines.
func namesScript(lines ...string) Screenplay {
	return Parse(strings.NewReader(strings.Join(lines, "\n") + "\n"))
}

func TestNamesEvidence(t *testing.T) {
	s := namesScript(
		"action: Morning. Old Tobias walks in with Mirela, and greets Brannock.",
		"empty: ",
		"speaker: MIRELA",
		"dialog: Did you see Brannock today? Tobias says Brannock left early.",
		"empty: ",
		"speaker: GUARD",
		"dialog: Nobody leaves. Speak German or Danish, not both.",
		"empty: ",
		"action: The guard sits down. Mirela waits by the door, and the Door opens.",
	)
	n := NamesOf(s)
	for w, want := range map[string]string{
		"brannock": "the script writes Brannock elsewhere",
		"tobias":   "", // once inside a sentence ("Old Tobias" starts one)
		"mirela":   "", // once inside a sentence; a cue is no evidence
		"guard":    "", // a cue, and written in lower case
		"door":     "", // "the Door" once, "the door" too
		"german":   "a name of a language, people or faith, a month or a day",
		"morning":  "",
	} {
		g, ok := n.Guess(w)
		if ok != (want != "") || ok && g.Reason != want {
			t.Errorf("%s: got %+v %v, want %q", w, g, ok, want)
		}
	}
}

// A word whose case small capitals hide is a name when it is paired
// with one, set off from the sentence: "his daughters, Lidia and zofia,".
func TestNamesPaired(t *testing.T) {
	n := NewNames()
	n.Add(CaseSpan{Text: "Ilse sings. Later Ilse dances, and the crowd loves Ilse."})
	n.Add(CaseSpan{Text: "His two sisters, Ilse and vreni, sang there. The door opens and Ilse walks away.", Hidden: true})
	n.Add(CaseSpan{Text: "Next, Ilse and grete. Then walks and Ilse.", Hidden: true})
	n.Add(CaseSpan{Text: "Ilse, pale and trembling, waits.", Hidden: true})
	n.Add(CaseSpan{Text: "Later: Ilse & marta.", Hidden: true})
	if g, ok := n.Guess("marta"); !ok || !strings.Contains(g.Reason, "“Ilse & marta”") {
		t.Errorf("marta: %+v %v", g, ok)
	}
	g, ok := n.Guess("vreni")
	if !ok || g.Spelling != "Vreni" || !strings.Contains(g.Reason, "“Ilse and vreni”") ||
		!strings.Contains(g.Reason, "writes Ilse elsewhere") {
		t.Errorf("vreni: %+v %v", g, ok)
	}
	if g, ok := n.Guess("grete"); !ok {
		t.Errorf("grete: %+v %v", g, ok)
	}
	for _, w := range []string{"opens", "walks", "pale", "trembling"} {
		if g, ok := n.Guess(w); ok {
			t.Errorf("%s: %+v", w, g)
		}
	}
	// a pair with a word the script writes in lower case where it shows
	n.Add(CaseSpan{Text: "We met vreni there."})
	if g, ok := n.Guess("vreni"); ok {
		t.Errorf("vreni in lower case: %+v", g)
	}
}

// Small capitals: a word in lower case in them is no evidence against a
// name; a capital shown in them is evidence for one.
func TestNamesHidden(t *testing.T) {
	n := NewNames()
	n.Add(CaseSpan{Text: "they cross to warsaw, and then to Warsaw again past Warsaw.", Hidden: true})
	if g, ok := n.Guess("warsaw"); !ok || g.Spelling != "Warsaw" {
		t.Errorf("warsaw: %+v %v", g, ok)
	}
	n.Add(CaseSpan{Text: "the trip to warsaw"})
	if _, ok := n.Guess("warsaw"); ok {
		t.Error("warsaw in lower case where it shows is no name")
	}
}

// A name with no speech is a character's when introduced in capitals in
// the action, or when its words are names or speaking characters'.
func TestNamesCharacter(t *testing.T) {
	s := namesScript(
		"action: Dinner at the farm. ANNA'S AUNT carries the soup.",
		"empty: ",
		"speaker: ANNA",
		"dialog: Thanks.",
		"empty: ",
		"action: Everyone eats. Ben looks at Anna, and Ben smiles, then Ben eats.",
		"empty: ",
		"center: FINAL CREDITS",
	)
	n := NamesOf(s)
	for name, want := range map[string]bool{
		"ANNA'S AUNT":     true,  // introduced
		"ANNA (V.O.)":     true,  // a speaking character
		"YOUNG ANNA":      false, // "young": no evidence
		"BEN":             true,  // a name (Ben, twice inside a sentence)
		"FINAL CREDITS":   false,
		"INTERMISSION":    false,
		"ANNA'S AUNT ^":   true,
		"BEN (CONT'D)":    true,
		"OLD MAN'S VOICE": false,
	} {
		if why, ok := n.Character(name); ok != want {
			t.Errorf("%s: %v (%s), want %v", name, ok, why, want)
		}
	}
}

func TestRecase(t *testing.T) {
	s := namesScript(
		"action: Ships leave Ireland daily. Lidia meets McDonald, and McDonald greets Lidia in Ireland.",
		"empty: ",
		"speaker: LIDIA",
		"dialog: Hello, Lidia.",
	)
	n := NamesOf(s)
	text := "I'M SURE LIDIA'S BOAT LEFT FOR IRELAND. AND MCDONALD? HE'S OF THE SEA, I THINK."
	for c, want := range map[Case]string{
		CaseSentence: "I'm sure Lidia's boat left for Ireland. And McDonald? He's of the sea, I think.",
		CaseTitle:    "I'm Sure Lidia's Boat Left for Ireland. And McDonald? He's of the Sea, I Think.",
		CaseLower:    strings.ToLower(text),
		CaseUpper:    text,
	} {
		if got := n.Recase(text, c); got != want {
			t.Errorf("case %d:\n got %s\nwant %s", c, got, want)
		}
	}
	got := n.Recase("LIDIA WAVES [[Keep THIS]] TO MCDONALD.", CaseSentence)
	if got != "Lidia waves [[Keep THIS]] to McDonald." {
		t.Errorf("with a note: %s", got)
	}
	var none *Names
	if got := none.Recase("lidia and i", CaseSentence); got != "Lidia and I" {
		t.Errorf("no names: %s", got)
	}
}
