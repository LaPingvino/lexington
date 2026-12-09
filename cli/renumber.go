package cli

import (
	"errors"
	"fmt"
	"io"
	"log"
	"strconv"
	"strings"

	"github.com/LaPingvino/lexington/bundle"
	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// -renumber: a Fountain script's scenes numbered again, by the strategy
// Accolade's Renumber Scenes… and :renumber take (lex.PlanRenumber,
// fountain.RenumberText): clean (every scene 1…n, A-numbers folded,
// OMITTED scenes dropped and their gaps closed), or as words, keep LIST
// or only LIST, from A to B, fold or letters, omitted drop|keep|runs.
// The rest of the run reads the renumbered text; Fountain out is the
// text with only its headings and its production block changed.
// -dryrun says what would change.

// renumberClean is -renumber's word for the clean strategy.
const renumberClean = "clean"

// renumberStrategy reads -renumber's value against the script's scene
// numbers (labels, in order): a range's ends are scene numbers, or (3)
// for the third scene.
func renumberStrategy(value string, labels []string) (lex.RenumberStrategy, error) {
	if strings.EqualFold(strings.TrimSpace(value), renumberClean) {
		value = ""
	}
	typed, err := lex.ParseRenumberWords(value)
	if err != nil {
		var we *lex.RenumberWordError
		if errors.As(err, &we) && we.Problem == lex.WordUnknown {
			return typed.Strategy, fmt.Errorf("-renumber does not know %q: give clean, or keep LIST, only LIST, "+
				"from A, to B, fold, letters, omitted drop|keep|runs", we.Word)
		}
		return typed.Strategy, fmt.Errorf("-%v", err)
	}
	s := typed.Strategy
	if typed.FromScene == "" && typed.ToScene == "" {
		return s, nil
	}
	scene := func(ref string, or int) (int, error) {
		if ref == "" {
			return or, nil
		}
		if n, ok := strings.CutPrefix(ref, "("); ok {
			if i, err := strconv.Atoi(strings.TrimSuffix(n, ")")); err == nil && i >= 1 && i <= len(labels) {
				return i - 1, nil
			}
			return 0, fmt.Errorf("-renumber: no scene %s (the script has %d)", ref, len(labels))
		}
		for i, l := range labels {
			if l == ref {
				return i, nil
			}
		}
		return 0, fmt.Errorf("-renumber: no scene numbered %s (give (3) for the third scene)", ref)
	}
	var errFrom, errTo error
	s.Scope = lex.RenumberRange
	s.From, errFrom = scene(typed.FromScene, 0)
	s.To, errTo = scene(typed.ToScene, len(labels)-1)
	return s, errors.Join(errFrom, errTo)
}

// renumberInput is the Fountain input renumbered as o.Renumber says;
// done when -dryrun said what would change instead.
func renumberInput(o Options, conf rules.TOMLConf, in io.Reader) (text string, done bool, err error) {
	if o.From != internal.FormatFountain {
		return "", false, fmt.Errorf("-renumber reads Fountain, not %s", o.From)
	}
	data, err := io.ReadAll(in)
	if err != nil {
		return "", false, err
	}
	text = string(data)
	crlf := strings.Contains(text, "\r\n")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lang := conf.Language(o.SceneIn)
	_, body := fountain.EndBlocks(text)
	heads := fountain.SceneHeads(text[:body], lang)
	labels := make([]string, len(heads))
	for i, h := range heads {
		labels[i] = h.Number
	}
	s, err := renumberStrategy(o.Renumber, labels)
	if err != nil {
		return "", false, err
	}
	res, bad := fountain.RenumberText(text, lang, s)
	if len(bad) > 0 {
		return "", false, fmt.Errorf("-renumber: not renumbered: %s", strings.Join(bad, "; "))
	}
	if o.DryRun {
		w := fixOut(o)
		fmt.Fprintf(w, "%s: renumbered (%s):\n", o.Input, cmpOr(strings.TrimSpace(o.Renumber), renumberClean))
		for i, h := range res.Heads {
			if !res.Plan.Changed(res.Scenes, i) {
				continue
			}
			was, now := cmpOr(h.Number, "–"), cmpOr(res.Plan.Numbers[i], "none")
			if res.Plan.Drop[i] {
				now = "gone (its scene kept as boneyard)"
			}
			heading, _ := lex.SceneNumber(strings.TrimSpace(h.Text))
			fmt.Fprintf(w, "  %6s → %-6s %s\n", was, now, strings.TrimPrefix(strings.TrimSpace(heading), "."))
		}
		for _, l := range productionChanges(text, res.Text) {
			fmt.Fprintf(w, "  production block: %s\n", l)
		}
		fmt.Fprintln(w, renumberSummary(res))
		return "", true, nil
	}
	log.Print(renumberSummary(res))
	text = res.Text
	if crlf {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	return text, false, nil
}

// renumberSummary says what renumbering changed.
func renumberSummary(res fountain.Renumbered) string {
	changed, dropped := 0, 0
	for i := range res.Heads {
		if res.Plan.Changed(res.Scenes, i) {
			changed++
		}
		if res.Plan.Drop[i] {
			dropped++
		}
	}
	msg := fmt.Sprintf("Scenes renumbered: %d of %d headings changed", changed, len(res.Heads))
	if dropped > 0 {
		msg += fmt.Sprintf("; %d OMITTED scenes kept as boneyard", dropped)
	}
	return msg
}

// productionChanges are the production block's lines that renumbering
// changed or added.
func productionChanges(before, after string) []string {
	inside := func(text string) string {
		blocks, _ := fountain.EndBlocks(text)
		for _, b := range blocks {
			if b.Name == fountain.EndProduction {
				return b.Inside
			}
		}
		return ""
	}
	was := map[string]bool{}
	for l := range strings.SplitSeq(inside(before), "\n") {
		was[l] = true
	}
	var out []string
	for l := range strings.SplitSeq(inside(after), "\n") {
		if l != "" && !was[l] {
			out = append(out, strings.TrimSpace(l))
		}
	}
	return out
}

// extrasFollowingNumbers are the files of an Accolade bundle that name
// scenes by their numbers' places (its breakdown and schedule), which
// Accolade's Renumber keeps in step and -renumber cannot.
var extrasFollowingNumbers = []string{"assets/production/breakdown.json", "assets/production/schedule.json"}

// renumberIntoBundle refuses to renumber into a bundle whose breakdown
// or schedule would no longer match its scenes.
func renumberIntoBundle(base *bundle.Bundle) error {
	if base == nil {
		return nil
	}
	for _, name := range extrasFollowingNumbers {
		if _, err := base.ReadFile(name); err == nil {
			return fmt.Errorf("-renumber: %s has a breakdown or schedule (%s), which would no longer match its scenes: "+
				"renumber it in Accolade, which keeps them in step", base.Path, name)
		}
	}
	return nil
}
