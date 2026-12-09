//go:build !js

package sysfont

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/image/font/sfnt"
)

// The fonts on the computer, for the characters a document's fonts
// lack. First the operating system's own fallback is asked,
// with the script's language (fallbackLang): fontconfig on Linux and the
// BSDs (sysfont_fc.go), CoreText on macOS (sysfont_darwin.go, where cgo
// is; without it, fontconfig if installed), DirectWrite on Windows
// (sysfont_windows.go). Its answer is a ranking of faces for each
// character, the best fit first, and each character is taken from the
// first of its faces that has it: the system's order is the answer. A
// Han face is taken in its language's design (regionalSibling). What
// the system places nowhere is looked for, last, among all the faces of
// the system's and the user's font folders: the face that has the most of
// the characters still wanted first, then the one with the most of the
// rest, and so on (cover), a face of the language's region before
// another. A font is read when it is first asked about, and kept; its
// file is open while it is read from, a few dozen at a time (lazyFile).
// Each character's answer is kept, by language, the "none" too, as it
// comes from asking every font.

var sys = struct {
	mu       sync.Mutex
	files    map[string]*sysFile  // a font file's path: it read, nil if unreadable
	found    map[sysKey]Glyph     // a character's glyph, the zero one if no font has it
	walk     []string             // the faces of the font folders, once listed
	regional map[[2]string]string // a face and language: the face of its collection taken for it (regional)
}{files: map[string]*sysFile{}, found: map[sysKey]Glyph{}, regional: map[[2]string]string{}}

// sysFile is a font file read: its collection (one font if not one) and
// the faces of it opened, by index.
type sysFile struct {
	src      *lazyFile
	c        *sfnt.Collection
	faces    map[int]*sfnt.Font
	families []string // its faces' family names, by index, once read
}

// lazyFile is a file read from where it is, open while it is read: at
// most maxOpen of them are at a time, the one opened first closed for
// another (opened again when next read). A computer's fonts are hundreds
// of files; each stays read (sys), not open.
type lazyFile struct {
	path string
	fh   *os.File
}

const maxOpen = 64

var lazy struct {
	mu   sync.Mutex
	open []*lazyFile
}

func (l *lazyFile) ReadAt(p []byte, off int64) (int, error) {
	lazy.mu.Lock()
	defer lazy.mu.Unlock()
	if l.fh == nil {
		fh, err := os.Open(l.path)
		if err != nil {
			return 0, err
		}
		l.fh = fh
		lazy.open = append(lazy.open, l)
		if len(lazy.open) > maxOpen {
			lazy.open[0].fh.Close()
			lazy.open[0].fh = nil
			lazy.open = lazy.open[1:]
		}
	}
	return l.fh.ReadAt(p, off)
}

// close closes the file if open.
func (l *lazyFile) close() {
	lazy.mu.Lock()
	defer lazy.mu.Unlock()
	if l.fh != nil {
		l.fh.Close()
		l.fh = nil
		lazy.open = slices.DeleteFunc(lazy.open, func(o *lazyFile) bool { return o == l })
	}
}

type sysKey struct {
	r    rune
	bold bool
	lang string // fallbackLang.tag
}

// systemFallback is the operating system's ranking of font faces
// ("path#index") for each of runes, in a language, the best fit first;
// nil where it has none, or none for them. (A variable: the tests
// replace it.)
var systemFallback = osFallback

// Trace, set by PDFW_FONT_TRACE, writes each font looked in and
// what it gave to standard error.
var Trace = os.Getenv("PDFW_FONT_TRACE") != ""

// systemGlyphs are the glyphs on the computer for runes in a language
// (a BCP 47 tag, "" for the system's default; bold if asked, where a bold
// font has them); a character no font has is not in it.
func Glyphs(runes []rune, bold bool, lang string) map[rune]Glyph {
	l := langFor(lang)
	sys.mu.Lock()
	defer sys.mu.Unlock()
	out := map[rune]Glyph{}
	var ask []rune
	for _, r := range runes {
		if g, ok := sys.found[sysKey{r, bold, l.tag}]; ok {
			if g.Font != nil {
				out[r] = g
			}
		} else if !slices.Contains(ask, r) {
			ask = append(ask, r)
		}
	}
	if len(ask) == 0 {
		return out
	}
	// the system's ranking, asked again for what is still wanted while it
	// gives some
	for round := 0; round < 4 && len(ask) > 0; round++ {
		before := len(ask)
		ask = lookRanked(systemFallback(ask, bold, l), ask, bold, l, out)
		if len(ask) == before {
			break
		}
	}
	if len(ask) > 0 {
		if sys.walk == nil {
			sys.walk = folderFonts(fontDirs(runtime.GOOS, "", homeDir(), os.Getenv))
		}
		walk := slices.Clone(sys.walk)
		if len(l.regions) > 0 { // of faces that have as many, the language's region's
			rank := map[string]int{}
			for _, face := range walk {
				rank[face] = regionRank(familyOf(face), l)
			}
			slices.SortStableFunc(walk, func(a, b string) int { return rank[a] - rank[b] })
		}
		if bold { // the bold ones first, then any
			ask = lookIn(slices.DeleteFunc(slices.Clone(walk), func(f string) bool { return !boldName(f) }), ask, bold, l, out)
			ask = lookIn(walk, ask, bold, l, out)
		} else { // of fonts that have as many, a regular one's
			slices.SortStableFunc(walk, func(a, b string) int { return cmpBool(weighted(a), weighted(b)) })
			ask = lookIn(walk, ask, bold, l, out)
		}
	}
	for _, r := range ask {
		sys.found[sysKey{r, bold, l.tag}] = Glyph{}
	}
	return out
}

// lookRanked takes glyphs for runes from the system's ranking of faces
// for each (rank), the first of a rune's faces that has it, into out (and
// sys.found); those none of their faces has are left. A Han face is
// taken in the language's design (regional).
func lookRanked(rank map[rune][]string, runes []rune, bold bool, l fallbackLang, out map[rune]Glyph) []rune {
	if len(rank) == 0 {
		if Trace {
			fmt.Fprintf(os.Stderr, "sysfont: %s (language %q) gave nothing for %d characters\n",
				osFallbackName, l.tag, len(runes))
		}
		return runes
	}
	var buf sfnt.Buffer
	var left []rune
	given := map[string]int{}
	var order []string
	for _, r := range runes {
		took := false
		for _, face := range rank[r] {
			face = regional(face, l)
			f := openFont(face)
			if f == nil {
				continue
			}
			g, err := f.GlyphIndex(&buf, r)
			if err != nil || g == 0 || !outlined(f, g) {
				continue
			}
			out[r] = Glyph{Font: f, GID: g, Face: face}
			sys.found[sysKey{r, bold, l.tag}] = out[r]
			if given[face] == 0 {
				order = append(order, face)
			}
			given[face]++
			took = true
			break
		}
		if !took {
			left = append(left, r)
		}
	}
	if Trace {
		for _, face := range order {
			fmt.Fprintf(os.Stderr, "sysfont: %s (%s, language %q) gives %d\n", face, osFallbackName, l.tag, given[face])
		}
		fmt.Fprintf(os.Stderr, "sysfont: %s placed %d of %d characters\n", osFallbackName, len(runes)-len(left), len(runes))
	}
	return left
}

// regional is a face, or the face beside it in its collection that is
// its design for the language's region (regionalSibling).
func regional(face string, l fallbackLang) string {
	if len(l.regions) == 0 {
		return face
	}
	k := [2]string{face, l.tag}
	if r, ok := sys.regional[k]; ok {
		return r
	}
	r := face
	path, index := SplitFace(face)
	if fams := families(path); fams != nil {
		if i := regionalSibling(fams, index, l); i != index {
			r = fmt.Sprintf("%s#%d", path, i)
		}
	}
	sys.regional[k] = r
	return r
}

// families are the family names of a font file's faces, by index (the
// typographic family where there is one: "Noto Sans CJK JP" for its
// Medium too); nil if it cannot be read (sys.mu held).
func families(path string) []string {
	if openFont(path+"#0") == nil {
		return nil
	}
	sf := sys.files[path]
	if sf.families == nil {
		var buf sfnt.Buffer
		sf.families = make([]string, sf.c.NumFonts())
		for i := range sf.families {
			if f := openFont(fmt.Sprintf("%s#%d", path, i)); f != nil {
				name, err := f.Name(&buf, sfnt.NameIDTypographicFamily)
				if err != nil || name == "" {
					if fam, ferr := f.Name(&buf, sfnt.NameIDFamily); ferr == nil {
						name = fam
					}
				}
				sf.families[i] = name
			}
		}
	}
	return sf.families
}

// familyOf is a face's family name; "" if unreadable (sys.mu held).
func familyOf(face string) string {
	path, index := SplitFace(face)
	if fams := families(path); index >= 0 && index < len(fams) {
		return fams[index]
	}
	return ""
}

// lookIn takes glyphs for runes from faces, by cover, into out (and
// sys.found); those none of them has are left.
//
//nolint:gocyclo // moved from pdf as it was: one pass, the cover then each character's face
func lookIn(faces []string, runes []rune, bold bool, l fallbackLang, out map[rune]Glyph) []rune {
	if len(runes) == 0 || len(faces) == 0 {
		return runes
	}
	var buf sfnt.Buffer
	type face struct {
		name string
		f    *sfnt.Font
		bad  map[rune]bool // has a glyph for it, but no outline (a colour emoji's picture)
	}
	var fonts []*face
	var has []func(rune) bool
	for _, name := range faces {
		f := openFont(name)
		if f == nil {
			if Trace {
				fmt.Fprintf(os.Stderr, "sysfont: %s unreadable\n", name)
			}
			continue
		}
		fc := &face{name, f, map[rune]bool{}}
		fonts = append(fonts, fc)
		has = append(has, func(r rune) bool {
			g, err := fc.f.GlyphIndex(&buf, r)
			return err == nil && g != 0 && !fc.bad[r]
		})
	}
	for len(runes) > 0 {
		pick := cover(has, runes)
		if len(pick) == 0 {
			break
		}
		left := runes[:0]
		for _, r := range runes {
			i, ok := pick[r]
			if !ok {
				left = append(left, r)
				continue
			}
			g, gerr := fonts[i].f.GlyphIndex(&buf, r)
			if gerr != nil || !outlined(fonts[i].f, g) {
				fonts[i].bad[r] = true // asked of the others next round
				left = append(left, r)
				continue
			}
			out[r] = Glyph{Font: fonts[i].f, GID: g, Face: fonts[i].name}
			sys.found[sysKey{r, bold, l.tag}] = out[r]
		}
		runes = left
	}
	if Trace {
		n := map[int]int{}
		for _, r := range out {
			for i, fc := range fonts {
				if fc.f == r.Font {
					n[i]++
				}
			}
		}
		for i, fc := range fonts {
			if n[i] > 0 {
				fmt.Fprintf(os.Stderr, "sysfont: %s (font folders, language %q) gives %d\n", fc.name, l.tag, n[i])
			}
		}
		fmt.Fprintf(os.Stderr, "sysfont: %d faces looked in, %d characters left\n", len(fonts), len(runes))
	}
	return runes
}

// cover is which font (an index of fonts, each a glyph test) each of
// runes is taken from: the font that has the most of runes first, then
// the one that has the most of the rest, and so on (the earlier of two
// that have as many), until none has any of those left. A rune no font
// has is not in it.
func cover(fonts []func(rune) bool, runes []rune) map[rune]int {
	out := map[rune]int{}
	// what each font has of runes
	sets := make([][]rune, len(fonts))
	for i, has := range fonts {
		for _, r := range runes {
			if has(r) {
				sets[i] = append(sets[i], r)
			}
		}
	}
	for {
		best, most := -1, 0
		for i, set := range sets {
			n := 0
			for _, r := range set {
				if _, taken := out[r]; !taken {
					n++
				}
			}
			if n > most {
				best, most = i, n
			}
		}
		if best < 0 {
			return out
		}
		for _, r := range sets[best] {
			if _, taken := out[r]; !taken {
				out[r] = best
			}
		}
		sets[best] = nil
	}
}

// outlined tells whether a glyph is drawn by an outline (not a colour
// emoji's picture).
func outlined(f *sfnt.Font, g sfnt.GlyphIndex) bool {
	var buf sfnt.Buffer
	_, err := f.LoadGlyph(&buf, g, 64*64, nil)
	return err == nil
}

// systemHas tells whether a font on the computer has a glyph for r.
func Has(runes []rune) map[rune]bool {
	found := Glyphs(runes, false, "")
	out := map[rune]bool{}
	for r := range found {
		out[r] = true
	}
	return out
}

// splitFace is a face's file and index in it ("path#index"; 0 if none).
func SplitFace(face string) (string, int) {
	if i := strings.LastIndex(face, "#"); i > 0 {
		if n, err := strconv.Atoi(face[i+1:]); err == nil {
			return face[:i], n
		}
	}
	return face, 0
}

// openFont is a face's font ("path" or "path#index" in a collection),
// read once; nil if it cannot be (sys.mu held).
func openFont(face string) *sfnt.Font {
	path, index := SplitFace(face)
	sf, ok := sys.files[path]
	if !ok {
		src := &lazyFile{path: path}
		if c, err := sfnt.ParseCollectionReaderAt(src); err == nil {
			sf = &sysFile{src: src, c: c, faces: map[int]*sfnt.Font{}}
		}
		src.close()
		sys.files[path] = sf
	}
	if sf == nil || index < 0 || index >= sf.c.NumFonts() {
		return nil
	}
	f, ok := sf.faces[index]
	if !ok {
		var err error
		if f, err = sf.c.Font(index); err != nil {
			f = nil
		}
		sf.faces[index] = f
	}
	return f
}

// maxRanked is how many of fontconfig's ranking are looked in at a time.
const maxRanked = 40

// fontFile tells whether a file is of a font kind a glyph can be taken
// from (TrueType, OpenType, a collection of them).
func fontFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ttf", ".otf", ".ttc", ".otc":
		return true
	}
	return false
}

// boldName tells whether a face's file is named bold.
func boldName(face string) bool {
	path, _ := SplitFace(face)
	return strings.Contains(strings.ToLower(filepath.Base(path)), "bold")
}

// weighted tells whether a face's file is named for a weight not the
// regular one (Noto's "Black", Hiragino's "W6").
func weighted(face string) bool {
	path, _ := SplitFace(face)
	name := strings.ToLower(filepath.Base(path))
	for _, w := range []string{"thin", "light", "medium", "semi", "demi", "bold", "black", "heavy", "extra", "ultra",
		"w0", "w1", "w2", "w4", "w5", "w6", "w7", "w8", "w9"} {
		if strings.Contains(name, w) {
			return true
		}
	}
	return false
}

// cmpBool orders false before true.
func cmpBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}

// fontDirs are the system's and the user's font folders on an operating
// system (GOOS), with root before the system's (the tests' stand-in for
// "/"; "" for the computer's own). On macOS these are the system's fonts
// (Supplemental among them), the fonts macOS downloads as assets
// (PingFang and other CJK ones on recent versions), and the library's
// and the user's.
func fontDirs(goos, root, home string, getenv func(string) string) []string {
	sysDir := func(p string) string { return filepath.Join(root, p) }
	switch goos {
	case "darwin":
		dirs := []string{sysDir("/System/Library/Fonts")}
		for _, assets := range []string{"/System/Library/AssetsV2", "/System/Library/Assets"} {
			if m, err := filepath.Glob(filepath.Join(sysDir(assets), "com_apple_MobileAsset_Font*")); err == nil {
				dirs = append(dirs, m...)
			}
		}
		dirs = append(dirs, sysDir("/Library/Fonts"), sysDir("/Network/Library/Fonts"))
		if home != "" {
			dirs = append(dirs, filepath.Join(home, "Library/Fonts"))
		}
		return dirs
	case "windows":
		var dirs []string
		if w := getenv("WINDIR"); w != "" {
			dirs = append(dirs, filepath.Join(w, "Fonts"))
		} else {
			dirs = append(dirs, `C:\Windows\Fonts`)
		}
		if l := getenv("LOCALAPPDATA"); l != "" {
			dirs = append(dirs, filepath.Join(l, `Microsoft\Windows\Fonts`))
		}
		return dirs
	default:
		dirs := []string{sysDir("/usr/share/fonts"), sysDir("/usr/local/share/fonts")}
		data := getenv("XDG_DATA_HOME")
		if data == "" && home != "" {
			data = filepath.Join(home, ".local/share")
		}
		if data != "" {
			dirs = append(dirs, filepath.Join(data, "fonts"))
		}
		if home != "" {
			dirs = append(dirs, filepath.Join(home, ".fonts"))
		}
		return dirs
	}
}

// folderFonts are the faces ("path#index") of the font files in dirs and
// their folders, each collection's by index.
func folderFonts(dirs []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, d := range dirs {
		//nolint:errcheck // a folder that cannot be read has no fonts
		filepath.WalkDir(d, func(path string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() || !fontFile(path) || seen[path] {
				return nil
			}
			seen[path] = true
			n := 1
			if ext := strings.ToLower(filepath.Ext(path)); ext == ".ttc" || ext == ".otc" {
				n = 0
				if fh, err := os.Open(path); err == nil {
					if c, err := sfnt.ParseCollectionReaderAt(fh); err == nil {
						n = c.NumFonts()
					}
					fh.Close()
				}
			}
			for i := 0; i < n; i++ {
				out = append(out, fmt.Sprintf("%s#%d", path, i))
			}
			return nil
		})
	}
	return out
}
