package rules

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/lexington/lex"
)

// Revision orders are configured as element sets are: the built-in ones
// (lex.RevisionSequences: wga, tan, finaldraft, double, ivory, bbc) are
// known in every configuration, and [RevisionOrders.name] tables add
// one's own, one named as a built-in taking its place. RevisionOrder
// picks one; [RevisionColours] gives the paper and ink of colours of
// one's own.
//
//	RevisionOrder = "studio"
//
//	[RevisionOrders.studio]
//	Name = "Our studio"
//	Colours = ["White", "Pink", "Blue", "Yellow", "Green", "Puce"]
//	Next = "Double"
//
//	[RevisionColours]
//	Puce = "#CC8899"
//	Mauve = { Paper = "#E0B0FF", Ink = "#7A3D99" }

// RevisionOrder is an order of the revision colours ([RevisionOrders.name]).
type RevisionOrder struct {
	Name        string `toml:"Name,omitempty"`
	Description string `toml:"Description,omitempty"`
	// Colours are the first round's, White (the first issue) first.
	Colours []string `toml:"Colours"`
	// Next is how the rounds after the first are named: Second (Second
	// Blue, Third Blue …, the default), 2nd (2nd Blue, 3rd Blue …) or
	// Double (Double Blue, Triple Blue, 4th Blue …).
	Next string `toml:"Next,omitempty"`
	// WhiteAgain: the later rounds start with White (2nd White), else
	// with the colour after it (Second Blue).
	WhiteAgain bool `toml:"WhiteAgain,omitempty"`
}

// RevisionColour is a colour of one's own ([RevisionColours]): its paper
// and the ink its marks are shown in, as #rrggbb; Puce = "#CC8899" is its
// paper alone (the ink the paper, darker).
type RevisionColour struct {
	Paper string `toml:"Paper"`
	Ink   string `toml:"Ink,omitempty"`
}

// UnmarshalTOML reads a colour as "#rrggbb" (its paper) or as a table.
func (c *RevisionColour) UnmarshalTOML(v any) error {
	switch v := v.(type) {
	case string:
		*c = RevisionColour{Paper: v}
	case map[string]any:
		*c = RevisionColour{}
		for k, x := range v {
			s, ok := x.(string)
			switch {
			case !ok:
				return fmt.Errorf("revision colour: %s is not text", k)
			case strings.EqualFold(k, "Paper"):
				c.Paper = s
			case strings.EqualFold(k, "Ink"):
				c.Ink = s
			default:
				return fmt.Errorf("revision colour: no field %s (Paper, Ink)", k)
			}
		}
	default:
		return fmt.Errorf("revision colour: \"#rrggbb\" or { Paper = …, Ink = … }")
	}
	return nil
}

// RevisionOrderPresets are the built-in orders as configuration tables.
func RevisionOrderPresets() map[string]RevisionOrder {
	out := map[string]RevisionOrder{}
	for _, q := range lex.RevisionSequences {
		next := ""
		for w, rounds := range lex.RoundWords {
			if len(q.Rounds) > 0 && len(rounds) > 0 && q.Rounds[0] == rounds[0] {
				next = w
			}
		}
		out[q.Key] = RevisionOrder{Name: q.Title, Description: q.Source, Colours: slices.Clone(q.Colors),
			Next: next, WhiteAgain: q.WhiteAgain}
	}
	return out
}

func (o RevisionOrder) clone() RevisionOrder {
	o.Colours = slices.Clone(o.Colours)
	return o
}

// Sequence is the order as lex has it, with what is wrong with it: no
// colours, a colour twice in a round, a Next Lexington does not know.
func (o RevisionOrder) Sequence(key string) (lex.RevisionSequence, error) {
	q := lex.RevisionSequence{Key: key, Title: o.Name, Source: o.Description, WhiteAgain: o.WhiteAgain}
	for _, c := range o.Colours {
		q.Colors = append(q.Colors, strings.TrimSpace(c))
	}
	next := cmpOr(strings.TrimSpace(o.Next), "Second")
	for w, rounds := range lex.RoundWords {
		if strings.EqualFold(w, next) {
			q.Rounds = rounds
		}
	}
	if q.Rounds == nil {
		return q, fmt.Errorf("revision order %q: Next %q is none of %s", key, o.Next, strings.Join(slices.Sorted(maps.Keys(lex.RoundWords)), ", "))
	}
	return q, q.Check()
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// RevisionSequence is the revision order named key: one of c's own, else
// a built-in; "" is c's RevisionOrder, else the WGA's. The error says
// what is wrong with one of c's own, or that there is none of that name.
func (c TOMLConf) RevisionSequence(key string) (lex.RevisionSequence, error) {
	key = cmpOr(strings.TrimSpace(key), cmpOr(c.RevisionOrder, lex.DefaultRevisionSequence))
	if o, ok := c.RevisionOrders[key]; ok {
		return o.Sequence(key)
	}
	for k, o := range c.RevisionOrders {
		if strings.EqualFold(k, key) {
			return o.Sequence(k)
		}
	}
	if q, ok := lex.RevisionSequenceOf(key); ok {
		return q, nil
	}
	return lex.RevisionSequence{}, fmt.Errorf("no revision order %q (%s)", key, strings.Join(c.RevisionOrderNames(), ", "))
}

// RevisionSequences are c's own revision orders by key, those that are
// right; the error names the first that is not.
func (c TOMLConf) RevisionSequences() (map[string]lex.RevisionSequence, error) {
	out := map[string]lex.RevisionSequence{}
	var first error
	for _, k := range slices.Sorted(maps.Keys(c.RevisionOrders)) {
		q, err := c.RevisionOrders[k].Sequence(k)
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		out[k] = q
	}
	return out, first
}

// RevisionOrderNames are the orders c knows: the built-ins in their order
// (the WGA's first), then c's own in name order.
func (c TOMLConf) RevisionOrderNames() []string {
	var out []string
	for _, q := range lex.RevisionSequences {
		out = append(out, q.Key)
	}
	for _, k := range slices.Sorted(maps.Keys(c.RevisionOrders)) {
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// RevisionOrderName is the name a list shows for the order key.
func (c TOMLConf) RevisionOrderName(key string) string {
	if o, ok := c.RevisionOrders[key]; ok && o.Name != "" {
		return o.Name
	}
	if q, ok := lex.RevisionSequenceOf(key); ok && q.Key == key {
		return q.Title
	}
	return key
}

// RevisionShades are c's [RevisionColours] as lex has them
// (lex.Revisions.Colours); the error names a colour that is not #rrggbb.
func (c TOMLConf) RevisionShades() (map[string]lex.RevisionShade, error) {
	if len(c.RevisionColours) == 0 {
		return nil, nil
	}
	out := map[string]lex.RevisionShade{}
	for _, k := range slices.Sorted(maps.Keys(c.RevisionColours)) {
		v := c.RevisionColours[k]
		paper, err := hexColour(v.Paper)
		if err != nil {
			return nil, fmt.Errorf("revision colour %q: paper: %w", k, err)
		}
		sh := lex.RevisionShade{Paper: paper}
		if v.Ink != "" {
			if sh.Ink, err = hexColour(v.Ink); err != nil {
				return nil, fmt.Errorf("revision colour %q: ink: %w", k, err)
			}
			sh.HasInk = true
		}
		out[k] = sh
	}
	return out, nil
}

// hexColour reads #rrggbb.
func hexColour(s string) ([3]uint8, error) {
	var rgb [3]uint8
	t := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(t) != 6 {
		return rgb, fmt.Errorf("%q is not #rrggbb", s)
	}
	for i := range rgb {
		n, err := strconv.ParseUint(t[2*i:2*i+2], 16, 8)
		if err != nil {
			return rgb, fmt.Errorf("%q is not #rrggbb", s)
		}
		rgb[i] = uint8(n)
	}
	return rgb, nil
}
