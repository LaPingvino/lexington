package rules

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

type TOMLConf struct {
	Elements map[string]Set `toml:"Elements,omitempty"`
	// Languages are, by language ("en", "eo", "zh"), how its scripts are
	// written: scene words, cue and transition rules, title keys,
	// direction (language.go). A file named script.eo.fountain is read
	// with Esperanto's.
	Languages map[string]Language `toml:"Languages,omitempty"`
	// Standard is the language whose Scenes are standard Fountain's: what
	// other Fountain apps read. A script in another language is a dialect
	// of Fountain, written for them with fountain.Force.
	Standard string `toml:"Standard,omitempty"`
	// Extensions are file extensions (without the dot) whose files are in
	// a language: [Extensions] hekaya = "hekaya" reads film.hekaya with
	// Hekaya's rules, as film.ar.fountain is read with Arabic's. The
	// default's (DefaultExtensions) are known in every configuration; one
	// of one's own adds to them or changes one.
	Extensions map[string]string `toml:"Extensions,omitempty"`
	// TitlePages are title page templates of one's own, by name
	// (titlepage.go): one named as a preset (standard, bold, poster)
	// takes its place.
	TitlePages map[string]TitlePage `toml:"TitlePages,omitempty"`
	// RevisionOrder is the order of the revision colours the command line
	// takes when -revisionorder is not given: a key of RevisionOrders
	// (revisions.go), "" the WGA's.
	RevisionOrder string `toml:"RevisionOrder,omitempty"`
	// RevisionOrders are orders of the revision colours of one's own, by
	// name; the built-in ones (wga, tan, finaldraft, double, ivory, bbc)
	// are known without being written, and one of one's own named so
	// takes its place.
	RevisionOrders map[string]RevisionOrder `toml:"RevisionOrders,omitempty"`
	// RevisionColours are the paper and ink of colours of one's own, by
	// name: Puce = "#CC8899", or { Paper = "#…", Ink = "#…" }.
	RevisionColours map[string]RevisionColour `toml:"RevisionColours,omitempty"`
	// DualNames prints dual dialogue whose sides have the same name (a
	// speech and its translation) with the name once in the PDF, HTML,
	// DOCX and ODT, as -dualnames does.
	DualNames bool `toml:"DualNames,omitempty"`
	// ParenMerge is when a parenthetical both sides of dual dialogue have
	// at the same place is one across both columns (lex.ParenMerge:
	// never, speaker, always), as -parenmerge says when it is not given;
	// "" never.
	ParenMerge string `toml:"ParenMerge,omitempty"`
	// SideParen keeps an opening parenthetical only one side of dual
	// dialogue with the name once has over that side's column, as
	// -sideparen does; by default it prints once in the middle, under
	// the name.
	SideParen bool `toml:"SideParen,omitempty"`
	// DualContd is what a dual dialogue broken over pages has again over
	// its columns' rest under NAME (CONT'D) (lex.DualContd: name, labels,
	// parens), as -dualcontd says when it is not given; "" labels.
	DualContd string `toml:"DualContd,omitempty"`
	// Corrections are corrections of one's own, by key (corrections.go):
	// rules that set an imported script right, applied with -fix. One
	// with a preset's key takes its place.
	Corrections map[string]Correction `toml:"Corrections,omitempty"`
	// The tables of configuration files from before Languages: by
	// language its scene words, its matchup and its direction. Reading a
	// file moves them into Languages (normalized); they are never
	// written.
	LegacyScenes     map[string][]string `toml:"Scenes,omitempty"`
	LegacyMatchups   map[string][]string `toml:"Matchups,omitempty"`
	LegacyDirections map[string]string   `toml:"Directions,omitempty"`
	metadata         toml.MetaData
}

func ReadFile(file string) (TOMLConf, error) {
	var r TOMLConf

	// Check if file exists first
	if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
		return r, fmt.Errorf("configuration file %s not found: %w", file, err)
	}

	m, err := toml.DecodeFile(file, &r)
	if err != nil {
		return r, fmt.Errorf("failed to parse TOML file %s: %w", file, err)
	}

	r.metadata = m
	return r.normalized(), nil
}

// DefaultConfigName is the settings file's name when none is given
// (-config's default): looked for in several places (FindConf).
const DefaultConfigName = "lexington.toml"

// FindConf is the settings file of the default name to read: in the
// working folder, else in lexington/ in $XDG_CONFIG_HOME, else in the
// computer's folder of settings (os.UserConfigDir: ~/.config,
// %AppData%, ~/Library/Application Support); false if there is none.
func FindConf() (string, bool) {
	places := []string{DefaultConfigName}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(xdg) {
		places = append(places, filepath.Join(xdg, "lexington", DefaultConfigName))
	}
	if dir, err := os.UserConfigDir(); err == nil {
		places = append(places, filepath.Join(dir, "lexington", DefaultConfigName))
	}
	for _, p := range places {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, true
		}
	}
	return "", false
}

// GetConf is the settings in file, with the presets; for file "" or
// DefaultConfigName the one FindConf finds, and with none the defaults,
// silently. A file named that cannot be read is said, and the defaults
// taken.
func GetConf(file string) TOMLConf {
	if file == "" || file == DefaultConfigName {
		found, ok := FindConf()
		if !ok {
			return DefaultConf().withPresets()
		}
		file = found
	}
	c, err := ReadFile(file)
	if err != nil {
		log.Printf("Error loading configuration file: %v, using defaults", err)
		return DefaultConf().withPresets()
	}
	log.Printf("Configuration loaded from %s", file)
	if _, err := c.RevisionSequences(); err != nil {
		log.Printf("%s: %v", file, err)
	}
	if _, err := c.RevisionShades(); err != nil {
		log.Printf("%s: %v", file, err)
	}
	return c.withPresets()
}

func DefaultConf() TOMLConf {
	return TOMLConf{
		Elements: map[string]Set{
			"default": Default,
		},
		Languages:  defaultLanguages(),
		Standard:   "en",
		Extensions: DefaultExtensions(),
	}
}

// StandardLanguage is the configured Standard, the default's if none.
func (c TOMLConf) StandardLanguage() string {
	if c.Standard != "" {
		return c.Standard
	}
	return DefaultConf().Standard
}

// RTL tells whether lang's text runs right to left (its Direction is
// "rtl"): what a line of a script in lang with no direction of its own
// takes. A language c does not name has the default's direction, so a
// configuration written before directions existed reads Arabic and
// Hebrew right to left too ("ltr" turns one around).
func (c TOMLConf) RTL(lang string) bool { return c.Language(lang).RTL() }

// Direction is the way lang's text runs as c reads it: "rtl" or "ltr".
func (c TOMLConf) Direction(lang string) string {
	if c.RTL(lang) {
		return "rtl"
	}
	return "ltr"
}

func Dump(file string) error {
	f, err := os.Create(file)
	if err != nil {
		return fmt.Errorf("failed to create configuration file %s: %w", file, err)
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil {
			log.Printf("Error closing configuration file: %v", closeErr)
		}
	}()

	if err := toml.NewEncoder(f).Encode(DefaultConf()); err != nil {
		return fmt.Errorf("failed to encode configuration to %s: %w", file, err)
	}

	return nil
}
