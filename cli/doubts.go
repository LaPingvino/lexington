package cli

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// An importer's notes on the command line (-doubts): a Fountain script
// read with -importnotes has its readings in doubt as notes
// (fountain.Doubts). -doubts list lists them by group (lex.Doubt.Group),
// each with its number; -doubts 3,7:2 takes those by number (from 1; :2
// the second alternative, the first by default), and only those, and
// writes the script; with -dryrun it says what each would change
// instead. A group is never taken as a whole: its numbers are named.

// doubtsCommand does what -doubts asks of the Fountain input in.
func doubtsCommand(o Options, conf rules.TOMLConf, in io.Reader) error {
	if o.From != internal.FormatFountain {
		return errors.New("-doubts reads the import notes of a Fountain script (read a PDF with -importnotes first)")
	}
	data, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	text := string(data)
	ds := fountain.Doubts(text)
	if o.Doubts == "list" {
		return listDoubts(fixOut(o), o.Input, ds)
	}
	take, err := doubtPicks(o.Doubts, ds)
	if err != nil {
		return err
	}
	lang := conf.Language(o.SceneIn)
	if o.DryRun {
		w := fixOut(o)
		for _, k := range sortedKeys(take) {
			d := ds[k]
			fmt.Fprintf(w, "%d. line %d, %s: %s\n", k+1, d.Line, d.Group(), change(d.Reading, d.Alternatives[take[k]]))
			if _, applyErr := fountain.ApplyDoubt(text, lang, d, take[k]); applyErr != nil {
				fmt.Fprintf(w, "   (cannot: %v)\n", applyErr)
			}
		}
		return nil
	}
	at := map[int]int{}
	for k, a := range take {
		at[ds[k].At] = a
	}
	out, err := fountain.ApplyDoubts(text, lang, at)
	if err != nil {
		return err
	}
	o.To = internal.FormatFountain
	return writeFixed(o, out)
}

// listDoubts writes the doubts ds by group: for each its number, line,
// reading and alternatives.
func listDoubts(w io.Writer, name string, ds []lex.Doubt) error {
	keys, groups := fountain.DoubtGroups(ds)
	fmt.Fprintf(w, "%s: %d import notes in %d groups\n", name, len(ds), len(keys))
	num := map[int]int{}
	for k, d := range ds {
		num[d.At] = k + 1
	}
	for _, g := range keys {
		fmt.Fprintf(w, "\n%s (%d): %s\n", g, len(groups[g]), groups[g][0].Reason)
		for _, d := range groups[g] {
			alts := make([]string, len(d.Alternatives))
			for a, alt := range d.Alternatives {
				alts[a] = change(d.Reading, alt)
			}
			if _, err := fmt.Fprintf(w, "  %d. line %d: %s\n", num[d.At], d.Line, strings.Join(alts, " | ")); err != nil {
				return err
			}
		}
	}
	return nil
}

// change says in one line what taking alt for reading does.
func change(reading, alt string) string {
	return strconv.Quote(reading) + " → " + strconv.Quote(alt)
}

// doubtPicks reads -doubts' numbers ("3,7:2") against the doubts ds: by
// index in ds, the alternative to take.
func doubtPicks(s string, ds []lex.Doubt) (map[int]int, error) {
	take := map[int]int{}
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		n, alt, _ := strings.Cut(p, ":")
		k, err := strconv.Atoi(n)
		if err != nil || k < 1 || k > len(ds) {
			return nil, fmt.Errorf("-doubts: no import note %q (there are %d: -doubts list)", n, len(ds))
		}
		a := 1
		if alt != "" {
			if a, err = strconv.Atoi(alt); err != nil || a < 1 || a > len(ds[k-1].Alternatives) {
				return nil, fmt.Errorf("-doubts: note %d has no alternative %q", k, alt)
			}
		}
		take[k-1] = a - 1
	}
	if len(take) == 0 {
		return nil, errors.New("-doubts: list, or the numbers of the notes to take (3,7:2)")
	}
	return take, nil
}

func sortedKeys(m map[int]int) []int {
	var ks []int
	for k := range m {
		ks = append(ks, k)
	}
	for i := 1; i < len(ks); i++ {
		for j := i; j > 0 && ks[j] < ks[j-1]; j-- {
			ks[j], ks[j-1] = ks[j-1], ks[j]
		}
	}
	return ks
}
