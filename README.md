# Lexington v1.0 - Professional Screenplay Formatter

[![CI](https://github.com/LaPingvino/lexington/actions/workflows/ci.yml/badge.svg)](https://github.com/LaPingvino/lexington/actions/workflows/ci.yml)
[![Release](https://github.com/LaPingvino/lexington/actions/workflows/release.yml/badge.svg)](https://github.com/LaPingvino/lexington/actions/workflows/release.yml)
[![License](https://img.shields.io/github/license/lapingvino/lexington)](LICENSE)

**Lexington** is a professional command-line tool for screenwriters that converts between multiple screenplay formats with industry-standard formatting. Built with modern Go and featuring comprehensive dual dialogue support.


**Try it in your browser:** [lapingvino.github.io/lexington](https://lapingvino.github.io/lexington/) converts a screenplay without installing anything; your script stays on your computer.

## 🎯 Key Features

- **✅ Dual Dialogue Support**: Perfect side-by-side formatting in PDF and HTML
- **📄 Multiple Formats**: Fountain, FDX (Final Draft), LEX, PDF, HTML, LaTeX, EPUB; Final Draft 5–7's old `.fdr`
- **🎨 Professional Output**: Industry-standard margins and typography
- **⚙️ Highly Configurable**: Customize fonts, margins, and styling
- **🌍 International**: Multi-language scene heading support
- **🚀 Modern Codebase**: Built with Go 1.24, featuring generics and robust error handling

## Installation

Make sure to have Go installed first and then run:

```bash
go install github.com/lapingvino/lexington@latest
```

This installs Lexington to your go/bin directory. If this directory is in your execution path, you can then run it directly.

## Basic Usage

`lexington -h` shows the common uses and the help's topics; `lexington help
TOPIC` (or `-h TOPIC`) a topic's flags: files, formats, batch, settings,
page, revisions, colors, sides, dual, fountain, language, fix, import,
reports. `lexington help FLAG` is one flag (`help colorstyle`, `help -page`
for the flag where a topic has its name), `lexington help all` every flag,
and `lexington help settings KEY` what a key of the settings file is
(`help settings DualNames`).

Convert a Fountain screenplay to PDF (multiple options):
```bash
# Direct PDF generation (built-in, supports dual dialogue); the shortest form,
# each format told by the file's name (else the input's content)
lexington inputfile.fountain outputfile.pdf
# the same with -i and -o (not mixed with plain files)
lexington -i inputfile.fountain -o outputfile.pdf -to pdf

# HTML to PDF (requires wkhtmltopdf, preserves CSS styling)
lexington -i inputfile.fountain -o outputfile.pdf -to htmlpdf

# LaTeX to PDF (requires LaTeX, high-quality typesetting)
lexington -i inputfile.fountain -o outputfile.pdf -to latexpdf
```

Convert to HTML with custom configuration:
```bash
lexington -i script.fountain -o script.html -to html -config custom.toml
```

### Many files at once: an archive

A folder, a glob or several inputs convert in one run, each file with the same options:

```bash
# every file in old/ Lexington reads, into fountain/ (made if missing)
lexington -i old -o fountain -to fountain
# its subfolders too, mirrored under fountain/
lexington -i old -o fountain -to fountain -r
# a glob, in quotes so that Lexington expands it; ** is any depth of folders
lexington -i 'old/**/*.fdr' -o fountain -to fountain
# -o as a pattern: the format from -to, else the pattern's extension
lexington -i 'old/*.fdr' -o '%d/%t.fdx'            # beside each input
lexington -i old -o 'out/%t.%e.fountain'           # every name with its extension
# several inputs: -i more than once, or IN... OUT as the shell expands a glob
lexington old/*.fdr old/*.fdt fountain -to fountain
```

- **Which files:** each one whose format Lexington reads, by its extension (a bundle's, a `.fadein`, a
  language's own) or else by its content (Final Draft 5–7's, FDX, OSF, Trelby, PDF, ...). Fountain is
  known by its extension only. Everything else is skipped, unless `-from` names the format, which then
  holds for every file. Hidden files are left out of folders and globs. A bundle or `.fadein` folder is
  one input.
- **A folder:** its own files; `-r` takes its subfolders too, into the same subfolders of `-o`. A glob's
  `**` does the same from where its wildcards start. (A folder as `-i` with a plain file as `-o`,
  `-i film -o film.pdf`, still reads the folder as a bundle.)
- **`-o`:** a folder, where each output is named as its input with the new format's extension
  (`Film.fdr` → `Film.fountain`), or a pattern of ImageMagick's escapes: `%d` the input's folder, `%t` its
  name without extension, `%e` its extension, `%f` its name, `%%` a `%`. Folders are made as needed. One input with an `-o`
  that is a folder already (or ends in `/`) is converted into it the same way. `-report` writes a `.csv`
  each; `-lockpages` needs a pattern.
- **Nothing is overwritten:** an output that is already there is skipped, so a run broken off can be run
  again; `-force` (or `-f`) overwrites.
- **Two inputs, one name:** into a folder, inputs that would get the same output (`Film.fdr` and
  `Film.fdt`) keep their extension in it, `Film.fdr.fountain` and `Film.fdt.fountain`, and the summary
  says so on their lines; every other file keeps the plain name. With a pattern the names are yours: two
  inputs onto one output both fail, and neither is written. An output that would be its input fails too.
- **One file's failure stops no other.** At the end a summary on standard error says what became of each
  file, with the codepage a Final Draft 5–7 file was in (Mac Roman or Windows-1252, "guessed" when its
  settings did not say), and counts them: converted, skipped (not a format Lexington reads, or there
  already) and failed. The exit code is 1 when any failed.

For the command line options, by topic:
```bash
lexington -h            # the common uses and the topics
lexington help page     # a topic's flags
lexington help all      # every flag
```

## Features

- **Format Support**: Fountain, Final Draft (FDX), LEX, PDF, HTML, EPUB, LaTeX
- **Multiple PDF Options**: Direct PDF, HTML-to-PDF, LaTeX-to-PDF conversion
- **Dual Dialogue**: Proper formatting of simultaneous character dialogue in HTML and direct PDF
- **Configurable Styling**: Customize margins, fonts, and layout through configuration files
- **International Support**: Scene headings in multiple languages
- **E-books and documents without other programs**: Word 97–2003 (.doc), EPUB, RTF, FictionBook and Markdown written by InQuire, Lexington's document engine (.doc, EPUB, RTF and FictionBook in the screenplay's layout, a style per element); pandoc and Calibre only for the formats InQuire lacks (reStructuredText, Org, AZW3, MOBI…)
- **Professional Formatting**: Industry-standard screenplay layout

### Reading Fountain: the spec's rules

Lexington reads Fountain as the spec ([fountain.io/syntax](https://fountain.io/syntax))
has it. Since 1.19 that includes four points where it used to read more
loosely:

- a scene heading needs a blank line before it (`INT. HOUSE` right under
  action is action);
- so does a character cue (a line in capitals right under action is
  action);
- a transition is in capitals, ends in `TO:` and has blank lines around
  it (`cut to:` and `... and DISSOLVE TO:` at the end of action are
  action);
- a line of two spaces within dialogue keeps the speech going, as a blank
  line of it.
- a boneyard (`/*`) needs its `*/`: a `/*` that nothing closes is text;
- a line's first mark escaped with a backslash is text (`\#3 is mine.`), the
  one way for a line of dialogue, which has no force mark, to start with
  one (`.` `!` `@` `~` `=` `#` `>` `/*`); the writer escapes only where the
  reading needs it.

Forced elements (`.` `@` `>` `!` `~`) are what they say anywhere, and the
scene words are still each language's from the configuration. A script
that relied on the old reading can be written so that it reads as it did,
with blank lines and force marks added (`fountain.KeepLoose`; Accolade's
*Keep It As It Was*):

```bash
lexington -keeploose -i old.fountain -o kept.fountain   # says how many places changed
lexington -loose -i old.fountain -o old.pdf              # or read it the old way once
```

The Fountain writer writes what the spec reads back the same: a heading
or a name without a blank line before it gets its force mark, a
transition without blank lines around it `>`.

### A clean copy: -strip

`-strip` takes out of a Fountain script what one hands on without — for
another app, an actor, a reader — and writes the rest as it was, byte for
byte (with `-to pdf`, `html`, … it converts what is left). It always takes
out Accolade's data: its end blocks (`/* Notes */` and, before it,
`/* Source */`, `/* Adaptation */`, `/* Production */`, `/* Characters */`,
`/* Fix-Up */`),
the language line after them (`/* Language: eo */`) and the links to the
source story (`[[from: …]]`, wherever they are, in a boneyard kept too). It takes a comma list of presets and
options, which add up:

| key | takes out |
|---|---|
| `clean` | Accolade's data only |
| `reading` | a reading copy: `notes` and `outline` |
| `writer` | the writer's version: `numbers` and `omitted` |
| `notes` | every note `[[…]]` |
| `boneyard` | every boneyard `/* … */` as the parser reads one (from a line starting with `/*` to the line that closes it), an omitted scene's kept text too |
| `numbers` | the scene numbers `#12#` |
| `omitted` | the OMITTED headings, with the scene kept under each |
| `titlepage` | the title page |
| `outline` | sections `#` and synopses `=` |

```bash
lexington -strip clean -i film.fountain -o film-clean.fountain
lexington -strip writer,notes -i film.fountain -o draft.fountain
lexington -strip reading -i film.fountain -o reading.pdf
```

A line that held only what went goes with it (and a blank line, where
two would be left); a line that would read as another element without it
gets its force mark, so what is left reads as it did. It never writes over
its input. In Go: `fountain.Strip(text, scenes, fountain.StripOptions{…})`,
`fountain.ParseStrip("writer,notes")`, `fountain.StripPresets`; where
Accolade's blocks are, `fountain.EndBlocks` (Accolade finds them with it
too).

### Corrections: sed for scripts, -fix

A script read from a PDF, a scan or another program comes with its own
habits: `Scene 6 - int. day -` headings, names glued to their
parentheticals, sentences cut by a page break, a template's underlining,
page numbers. A **correction** sets one of them right everywhere at once.
It is a rule, not a guess, and it works on elements, not raw lines:

- what it **matches**: the elements (`On = ["action"]`), what the text is
  like in plain words with parts (`Pattern = "Scene <number> - <text>"`;
  `<number>`, `<int/ext>`, `<CAPITALS>`, `<NAME>`, `<Name>`, `<unfinished>`,
  `<spaces>`, `<text>`) or a `Regexp`, or exactly as written: the whole
  `Text` (`"FURHMANN"`) or a `Word` wherever it stands as a word
  (`"esperanto"`, whose `Result` and `Case` then rewrite the word only),
  and an `Emphasis` (underline, bold, italic, any);
- what it **does**, in this order: `Result` rewrites the text from the
  parts (`"<text> #<number>#"`), `RemoveEmphasis`, `Spaces = "collapse"`,
  `Split` (a parenthetical at its end, or what follows a colon, onto a
  line of its own), `Case` (upper, lower, title), `Element` (a cue takes
  the lines under it as its speech), `Cue` (a cue put above it), `Join`
  (the lines of a paragraph; the next paragraph across a blank line where
  it goes on in small letters; words broken by hyphens) — or only `Drop`.

```bash
lexington -corrections                       # the presets and your own, in plain words
lexington -fix split-glued-cues,join-blank -i import.fountain -o import.fountain
lexington -fix remove-underlines -i old.fdr -o new.fountain
lexington -fixes mine.toml -dryrun -i 'scans/*.fountain'   # what would change, as a diff
lexington -fix script -i film.fountain -o film.pdf          # the script's own Fix-Up block
```

`-fix` takes a comma list, applied in that order: the presets, your own
from the settings file (`[Corrections.name]`, one of a preset's name taking
its place), and `script`, the corrections a Fountain script keeps in its
`/* Fix-Up */` block (`[Corrections.1]`, `[Corrections.2]`…; Accolade's Fix Lines keeps them there, to apply again
after a re-import). `-fixes file.toml` is a file of them (`[Corrections.name]`
tables or `[[Correction]]`s): all of it in its order, or with `-fix` the ones
named. A Fountain script written as Fountain keeps every line the
corrections do not change byte for byte (and may be its own output, as
`sed -i`); any other format is corrected as rows, its elements' own types
and revisions kept. `-dryrun` writes nothing: per correction how many lines
it matches and changes, then a diff (by line for Fountain, by element
`type: text` for the rest); with many inputs it needs no `-o`.

```toml
[Corrections.scene-numbers]
Name = "Numbered scenes"
Pattern = "Scene <number> - <text>"
Result = "<text> #<number>#"
Case = "upper"
Element = "scene"
```

Underlining a Final Draft template gives its headings and transitions is
the format's, not the text's (`fdx.FormatOf`): no correction changes it,
and Lexington says so; take another format with `-e`. A correction that
undoes a same-line format (`Inverts = "paren"`: a parenthetical printed on
the cue's line) is found for a format with `rules.CorrectionsInverting`.
The presets and every field: [docs/corrections.md](docs/corrections.md).
In Go: `rules.Correction`, `fix.Apply` (rows), `fix.CorrectText` (Fountain
text, untouched lines kept), `fix.Propose` and `fix.Learn` (a correction
from one line, or from one line changed by hand).

## Configuration

Lexington supports extensive customization through TOML configuration files. You can control margins, fonts, alignment, and styling for all screenplay elements.

### Using Configuration Files

Without `-config`, Lexington reads `lexington.toml` from the working folder, else from `lexington/` in
`$XDG_CONFIG_HOME`, else from `lexington/` in the computer's folder of settings (`~/.config`,
`%AppData%`, `~/Library/Application Support`); with none it takes its defaults and says nothing.

Create a custom configuration file:
```bash
lexington -dumpconfig -config my_config.toml
```

Use your configuration:
```bash
lexington -i script.fountain -o script.html -to html -config my_config.toml
```

### Configuration Options

The configuration file allows you to customize:

- **Margins**: Left and right margins for all elements (in inches)
- **Fonts**: Font family and size for each element type
- **Alignment**: Left, center, or right alignment
- **Styling**: Bold, italic, or normal text styling
- **Dual Dialogue**: Specialized formatting for simultaneous dialogue

### Example Configuration

```toml
[Elements.default.action]
Left = 1.5            # Left margin in inches
Right = 1.0           # Right margin in inches
Font = "CourierPrime"
Size = 12.0
Align = "L"           # L=Left, R=Right, C=Center

[Elements.default.speaker]
Left = 3.7            # Character names positioned at 3.7"
Right = 1.5
Font = "CourierPrime"
Size = 12.0

[Elements.default.dialog]
Left = 2.5            # Dialogue indented from character names
Right = 1.5
Font = "CourierPrime"
Size = 12.0
```

### Languages: scene headings, cues, transitions

Each language in `[Languages]` carries its whole definition: the words a
scene heading starts with and heading patterns with slots for other word
orders (`"{n}. {place} {io}/{time}"`, as German and French scripts write
them), the rules a character's cue is read by (`caps` for English;
`list`, `parenthetical`, `extension`, `repeat` for languages without
capitals; `forced` @ always), what a transition ends in or is, the title
page's keys and the direction. A file named `script.eo.fountain` is read
with Esperanto's, a `.hekaya` file with Hekaya's fixed Arabic rules. See
[docs/LANGUAGES.md](docs/LANGUAGES.md) for every rule, the research behind
the default languages, and Hekaya.

```toml
Standard = "en"

[Languages.zh]
Scenes = ["内景", "外景", "内景/外景", "外景/内景"]
Headings = ["场景{n} {place} {time} {io}", "{n}. {place} {time} {io}"]
Settings = ["内", "外"]
Times = ["日", "夜"]
Cues = ["forced", "list", "parenthetical", "extension", "repeat"]
Extensions = ["画外音"]
Shape = { Chars = 6, Ends = "。！？…，" }
Repeat = 2
TransitionEnds = [" TO:"]
Transitions = ["淡入", "淡出"]
```

`Standard` names the language whose words are standard Fountain's
(`"en"`): a script in another language is a dialect of Fountain, and
`fountain.ForceIn(text, from, to)` writes it so that the standard rules
read the same elements (force marks — `.EN. DOMO`, `!INT. is English`,
`@张三`, `> - قطع -` — only where needed, the lines otherwise as written);
`fountain.UnforceIn` takes those marks back. Configuration files with the
older `[Scenes]`, `[Matchups]` and `[Directions]` tables are read as
before.

`-languages` lists the languages, with their scene words and heading
patterns. `-translate LANG` writes a Fountain script's scene headings in
another language's words, as Accolade's Script Language > Translate does:
each scene word the script uses becomes the word the matchups propose
(`INT.` to `EN.`, `EXT.` to `EKST.`), `-words INT=ENE.,EST=` changes a
proposal or keeps a word as typed, and a heading that the new language
would not read as one gets a dot. Action lines the new language would
read as headings get a `!`. `-dryrun` lists the proposals and writes
nothing. Fountain out is the text with only its headings changed; any
other output reads the text in the new language:

```bash
lexington -translate eo -dryrun script.fountain
lexington -translate eo script.fountain script.eo.fountain
```

### A language's direction

Every line runs the way its own characters say: a direction mark at its
start (RLM U+200F, LRM U+200E), or else its first strong letter
(Hebrew and Arabic right to left, Latin left to right), so a file mixing
directions stays mixed. Only a line with neither — `…`, `2.`, a bare
number — takes its language's direction, from `[Directions]`: `"rtl"` or
`"ltr"`, each language's `Direction` (or a title page's `Direction:`, as
Hekaya writes it). The default configuration has `ar` and `he` right to
left, and a language one's configuration does not name keeps the
default's; a custom language sets its own. The HTML
and PDF writers use it (`-scenein` names the script's language).

The PDF prints a right-to-left line from the right: its element's
margins swapped and its alignment turned (a transition on the left, a
scene's CONTINUEDs, a dual dialogue's first speaker on the right), its
words in reading order by the Unicode bidi algorithm, numbers and Latin
in it kept, brackets turned. Hebrew prints this way, points and all
(Courier Badi has them; without shaping each point stands at its default
place). Arabic is shaped through Courier Badi's own OpenType features
(joining forms, lam-alef; go-text's HarfBuzz port), so it prints joined;
other scripts whose letters join (Syriac, N'Ko, Mongolian…) are not
shaped: for them Lexington warns and suggests printing the HTML from a
browser.

Devanagari (Hindi, Marathi, Nepali, Sanskrit) is shaped too, through
Courier Badi's features (from Noto Sans Devanagari): conjuncts, half
forms, the i-matra before its consonant, reph and rakar. Courier Badi
keeps it monospaced by cell — a letter or a spacing vowel sign takes a
cell, a virama, a mark or a joiner none, as Accolade's editor counts —
and the PDF wraps a line by those cells. The glyphs are printed as
shaped, each run with its text as written (`ActualText`), so a copy, a
search, `pdftotext` and `-from pdf` read the words back.

```toml
[Languages.fa]
Direction = "rtl"   # a language of one's own
```

### Presets: stage plays, radio, comics and more

Besides the screenplay (`default`), Lexington has presets for other
kinds of scripts: US and UK stage plays, musicals, radio drama
(hoorspel), comics, bande dessinée, AV scripts (`av`: the two columns of
commercials and documentaries, each shot beside its sound), transcripts,
the "Character: text" layout `inverse`, and television's own layouts as Final Draft 7's templates
have them: the one-hour drama with its acts (`tv-drama`), the multi-camera sitcom (`sitcom`:
double-spaced dialogue, action in capitals), the animated half-hour (`animation`), the daytime
serial (`daytime`), the British screenplay (`screenplay-uk`), British continuing drama
(`uk-drama`) and double-spaced serials (`uk-serial`); and the French continuité dialoguée
(`continuite`: the name and speech centred, a stage direction beside the name). Three print a scene
heading's parts in another order, as real scripts of their tradition do: British television with full stops
(`uk-tv`: INT. KITCHEN. DAY 1. 10.00), the German Drehbuch with the place first (`drehbuch`: KÜCHE -
INNEN/TAG) and the French scénario (`scenario-fr`: 12. INT/JOUR – CUISINE); a format of one's own does it with
`Pattern` on `[Elements.scene]` (docs/heading-parts.md). Which templates
each comes from: [docs/formats.md](docs/formats.md). A Final Draft script (.fdr, .fdt, .fdx) brings
its own format, its element definitions: it prints by it unless `-e` names another, and
`-saveformat from-mine.toml` keeps it for a `-formats` folder. They work without a configuration file:

```bash
lexington -presets
lexington -e musical -i musical.fountain -o musical.pdf
```

See [docs/presets.md](docs/presets.md) for each, how to write such a
script in Fountain, and [examples/](examples) for a sample of every kind.

### Title page templates

Where each title page key goes, and how it looks, is a template's: placed by key, never by the order the keys
are written in. `standard` is Fountain's (Title, Credit, Author and Source centred, the rest at the foot, as
the language's `TitleCentred` has it); `bold` and `poster` (a picture above a big title) come with Lexington;
one's own are `[TitlePages.name]` in `lexington.toml`. A field whose value is `![alt](file.png)` prints the
picture, from beside the script or its bundle.

```bash
lexington -titlepages                       # the templates
lexington -i film.fountain -o film.pdf -titlepage poster
```

All of it: [docs/TITLEPAGE.md](docs/TITLEPAGE.md).

## Output Formats

### HTML Output
- Self-contained HTML files with embedded CSS
- Configurable styling and margins
- Proper dual dialogue table formatting
- Print-friendly layouts

### PDF Output
- **Direct PDF**: Professional screenplay formatting with dual dialogue support
- **HTML to PDF**: Uses wkhtmltopdf for CSS-styled output (requires wkhtmltopdf)
- **LaTeX to PDF**: Uses pdflatex/xelatex for high-quality typesetting (requires LaTeX)
- Industry-standard page layouts and proper spacing

### Showing the PDF's pages without a PDF reader

The PDF writers (the script's, and the reports' sheets, one-liner and Day
Out of Days) draw through `pdf.Drawer`, the few gofpdf calls they make. A
`pdf.Recorder` forwards each to gofpdf — which still measures, breaks and
places everything, so the PDF is the same byte for byte — and records
what landed on each page: text runs at their baselines, alignment and
cell margins resolved, the string as printed (right-to-left lines in
visual order, the Hebrew presentation forms), and boxes (fills, borders,
underlines, with their alpha and blend), in points. A program gets this
`pdf.Drawing` with the PDF in one pass (`PDFWriter.Record`,
`cli.Options.Record`, `report.DrawSheetsPDF` and the like) and can show
the pages itself: `pdf.Rasterizer` paints them as images in the fonts
the PDF embeds (the standard fonts, which it does not, in the Go fonts,
stretched to their width in the PDF). A test compares the painted pages
with pdftoppm's of the PDF itself, over the examples, the test inputs,
Hebrew, colours, revisions and the reports.

### Page breaks

Pages break as screenplay software breaks them (on by default, in the
PDF, docx, odt and printed HTML):

- **keep**: a scene heading, a printed section, a character name and a
  parenthetical are never the last thing on a page, but go over with the
  first two lines of what follows; a transition is never the first thing
  on a page, but goes with the line before it; dual dialogue is never
  broken.
- **widows**: a paragraph broken over two pages leaves at least two lines
  on each.
- **more**: a speech broken over two pages breaks after a sentence, with
  `(MORE)` below it and `NAME (CONT'D)` above the rest (PDF only; Word,
  Writer and browsers keep a speech whole on the next page instead).

`-pagination` chooses: `all` (the default), `none` (each page fills to
its foot), or parts joined with `+` (`keep+widows`). A format's settings
can do the same with a `pagination` rule (`Style = "keep+widows"`, or
`Hide = true` for none); programs set `cli.Options.Pagination`.
Forced page breaks (`===`) are kept as they are.

```bash
lexington -pagination none -i script.fountain -o script.pdf
```

### Reading PDFs

Lexington reads a printed screenplay back into a script: from its own
PDFs and those of Final Draft, Highland, Fade In, Word or LibreOffice.
It tells the elements apart by their indents, recognises dual dialogue,
scene numbers and the title page, and leaves out page numbers, (MORE)
and (CONT'D) at page breaks:

```bash
lexington -i script.pdf -o script.fountain
```

A scanned script (only images, no text layer) is read with OCR by
itself, saying so: tesseract when it is installed (in the script's
language, with `-scenein`), else the OCR built into Lexington (English,
slower: package `ocrwasm`). `-ocr=off` leaves such pages unread. Programs
can pass any OCR (`pdfin.Options`). `-ocrlanguages` lists the languages
the installed tesseract reads.

`-pages` writes a script's pages as CSV in place of the script: a PDF's
as it prints them (the PDF's page, the number printed on it, the revision
its header or marks say, a title or OMITTED page, how many lines are
marked, its first line: `pdfin.ReadPages`), any other script's as
Lexington's PDF prints it with the same settings (`-e`, `-page`, `-lock`:
the label, the latest revision on it, an A-page the lock had not got).

```bash
lexington -pages draft.pdf pages.csv
```

### Bundles: Accolade, Highland, TextBundle

A bundle is a script's text file (`text.fountain`, or `text.md`) with `info.json`, `assets/` and whatever
other programs keep beside it. It comes in two forms that hold the same files, a zip or a plain folder:

| Type | Zip | Folder |
|---|---|---|
| Accolade | `film.accolade` | `film.accolade/` |
| Highland 2 | `film.highland` | `film.highland/` |
| TextBundle | `film.textpack` | `film.textbundle/` |

Any bundle works as the input of every output format, and as an output that gets the script as Fountain:

```bash
lexington -i film.accolade -o film.pdf          # the script inside, printed
lexington -i film.fountain -o film.highland     # a new Highland file
lexington -i film.highland -o film.textbundle   # the same files, unzipped
lexington -i film.accolade -o film-folder.accolade -form folder
lexington check film.accolade                   # is it whole and readable?
```

- **Reading:** a zip and a folder are told apart by what is on disk. A `.highland` that is plain text, as
  some real ones are, reads as Fountain. Highland 2's zip is read and written as its maker and others
  describe it; no file saved by Highland 2 has been tried yet, nor whether Highland opens the folder form.
- **An `.accolade`'s own settings:** the language words and format it carries (`assets/lexington/`, the
  format named in `info.json`) are laid over the machine's settings for that script, as Accolade does:
  `lexington -i film.accolade -o film.pdf` prints it as it looks in Accolade. `-e` still picks another
  format. A format of Accolade's own it does not carry (TV series) prints as the screenplay.
- **Back to plain Fountain:** `lexington -i film.accolade -o film.fountain` gives the script as it is in
  the bundle, Accolade's own blocks (Production, Characters, Notes, …) and links included.
- **The text:** written into a bundle as it is, byte for byte, unless an option changes it (`-strip`,
  `-number`, `-tag`, …). Then Lexington writes it anew as Fountain.
- **Everything else is kept:** drafts, sources, sidecars, assets and files no one here knows. The output's
  own files are kept when it already exists, else the input bundle's.
- **The form:** a bundle is written back in the form it has. A new one gets its type's form (a `.textbundle`
  is a folder, the others are zips) unless `-form zip` or `-form folder` says otherwise.
- **Markdown bundles** (Highland's Manuscript, Novel and other prose templates, a TextBundle, Accolade's
  Markdown documents) print as documents (below); plain-text bundles (Highland's Plain Text template's
  `text.txt`) can be repacked, but not printed.
- **Highland:** checked against real `.highland` files (`bundle/testdata/highland`). A zip holds one
  `Name.textbundle/` folder, named after the file on every save.
- **Highland's directives** (in any Fountain file, as Highland 2 does them): `{{INCLUDE: file}}` prints
  another file where its line is (relative to the including file; nested; a cycle or a missing file is a
  line in print and a warning in `lexington check`); `{{HEADER: …}}` and `{{FOOTER: …}}` ("Left | Centre |
  Right"; `%p` the page, `%pp` the last page, `%#` the section, `%none` off) replace the page number;
  `{{PAGENUMBER: 10}}` numbers from there; `{{SERIES}}` counts 1, 2, 3 (`{{SERIES: 5}}` sets it);
  `{{TIMESTAMP}}` is the day ("Sep 28, 2026"); `{{TOC}}` lists the sections with their pages. Markers
  `{{%m: …}}` and `{{REVISION}}` tags print nothing. The Fountain written keeps them all as written.
  `-header` and `-footer` give a header and footer to a script without its own. HTML and FDX have one
  header and footer for all pages (the script's first).
- **For programs:** the `bundle` package does all of this (`bundle.Read`, `bundle.Write`, `bundle.Check`).

The layout is described roughly, as a draft that will change, in
[Accolade's docs/FORMAT.md](https://github.com/LaPingvino/accolade/blob/main/docs/FORMAT.md).

### Markdown documents: notes, articles, books

A Markdown file (`.md`), or a bundle that holds one, is a document, not a script: Lexington writes it as a
web page, Word, OpenDocument, a PDF (in Noto Sans, embedded) or plain text, as Accolade's Export does,
as EPUB, RTF, FictionBook and LaTeX through InQuire, and with pandoc as Org, reStructuredText and the rest.
Word (`.docx` and 97–2003 `.doc`), OpenDocument, RTF, EPUB, FictionBook, a web page and a PDF are read back
into Markdown, their pictures saved in a `Name.assets/` folder beside it (a `.doc`'s pictures are not read yet).

```bash
lexington notes.md notes.pdf              # or .docx, .odt, .html, .txt
lexington -doctitlepage -docnotes end -page a5 notes.md notes.pdf
lexington notes.docx notes.md             # a document into Markdown
lexington notes.md notes.accolade         # a Markdown bundle; it prints as the .md does
```

- **Page setup:** `-page letter|a4|a5`, `-doctitlepage` (a page with the front matter's `title:` and
  `author:`), `-docnotes foot|chapter|end` and `-notesperchapter`, `-altcaptions` (a picture's alt text as
  its caption).
- **Citations:** `[@key, p. 3]` cite from the library the front matter's `bibliography:` names, else one
  beside the document or in its bundle, else `-library FILE` (BibTeX, CSL JSON or YAML); `csl:` names the
  style (a `.csl` file, or apa, chicago-author-date, ieee, vancouver), else Chicago author-date. The
  bibliography is added at the end. Pandoc's outputs cite with `--citeproc` and the same files.
- **For programs:** the `mddoc` package (with `prose`, `cite`, `images`), as Accolade uses it.

### Versions of an .accolade

An `.accolade` keeps versions of its script, and of the documents beside it (a synopsis, a treatment), as
Accolade's Versions view shows them (`assets/drafts/`, `history.toml`). Lexington reads and adds to them:

```bash
lexington -versions film.accolade                    # number, name, kind, from, line, date, colour, id
lexington -atversion 3 film.accolade v3.pdf          # a version, as any input (by number, id or name)
lexington -document Synopsis film.accolade syn.pdf   # a document's newest (-atversion for another)
lexington -compare 2,now film.accolade               # word by word: [-cut-] {+added+}, by scene
lexington -compare "First Draft" -perline film.accolade   # line by line; -summary in counts
lexington -saveversion "Table read" film.accolade    # the text kept as a version
lexington -importversion notes-from-anna.fdx -versionfrom Anna film.accolade
lexington -merge anna-edit.fdx -dryrun film.accolade # what merging her copy would take
lexington -merge anna-edit.fdx -conflicts notes film.accolade
```

- **Merging** compares the copy with the version it was most likely made from and takes its changes into the
  script; where you both changed the same place, `-conflicts` says what happens: `refuse` (the default:
  nothing is written, the conflicts are listed), `ours`, `theirs`, or `notes` (yours kept, theirs in a
  `[[note]]` beside it). The text before and after is kept as versions, as Accolade's Merge Changes… does.
- **For programs:** the `versions` package (with `scriptdiff`, `overlay`).

### What each format keeps

Lexington is Pandoc for screenplays: any format it reads to any it writes, PDFs included (scanned ones
through OCR). Each format it both reads and writes is written from Fountain and read back over the test
scripts, and this table is what came back (made by `cli/matrix_test.go` from
[`web/formats.json`](web/formats.json), which CI checks is current; the web version shows it on its
[Formats page](https://lapingvino.github.io/lexington/formats.html)):

<!-- formats:start -->
| Format | Score | Read | Write | Emphasis | Dual dialogue | Notes | Centred text | Title page | Transitions | Sections and synopses | Act breaks | Boneyard | Scene numbers | Lines of a paragraph |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| KIT Scenarist | ██████████ 100% | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| Fountain | ██████████ 100% | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| Lexington's own (lex) | ██████████ 100% | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| Highland\* | ██████████ 100% | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| Accolade\* | ██████████ 100% | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| Final Draft 5–7 (FDR) | ████████░░ 82% | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✗ | ✗ | ✓ | ✓ | ✓ |
| Fade In, roundtrip | ████████░░ 82% | ✓ | ✓ | ✓ | ✓ | ✓<sup>1</sup> | ✓ | ✓ | ✓ | ~<sup>2</sup> | ✗<sup>3</sup> | ~<sup>4</sup> | ✓ | ✓ |
| Fade In, clean | ███████░░░ 73% | ✓ | ✓ | ✓ | ✓ | ~<sup>5</sup> | ✓ | ✓ | ✓ | ~<sup>6</sup> | ✗<sup>7</sup> | ✗<sup>8</sup> | ✓ | ✓ |
| Open Screenplay Format (OSF), roundtrip | ████████░░ 82% | ✓ | ✓ | ✓ | ✓ | ✓<sup>1</sup> | ✓ | ✓ | ✓ | ~<sup>2</sup> | ✗<sup>3</sup> | ~<sup>4</sup> | ✓ | ✓ |
| Open Screenplay Format (OSF), clean | ███████░░░ 73% | ✓ | ✓ | ✓ | ✓ | ~<sup>5</sup> | ✓ | ✓ | ✓ | ~<sup>6</sup> | ✗<sup>7</sup> | ✗<sup>8</sup> | ✓ | ✓ |
| Final Draft (FDX), roundtrip | ████████░░ 77% | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✗ | ✗ | ~<sup>4</sup> | ✓ | ✓ |
| Final Draft (FDX), clean | ███████░░░ 73% | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✗ | ✗ | ✗<sup>8</sup> | ✓ | ✓ |
| Celtx, roundtrip | ████████░░ 77% | ✓ | ✓ | ✓ | ~<sup>9</sup> | ✓ | ~<sup>10</sup> | ✓ | ✓ | ~<sup>11</sup> | ✓ | ~<sup>4</sup> | ~<sup>12</sup> | ✓ |
| Celtx, clean | ████░░░░░░ 36% | ✓ | ✓ | ✓ | ✗<sup>13</sup> | ~<sup>5</sup> | ✗<sup>14</sup> | ~<sup>15</sup> | ✓ | ~<sup>16</sup> | ✗<sup>17</sup> | ✗<sup>8</sup> | ✗<sup>18</sup> | ~<sup>19</sup> |
| Trelby, roundtrip | ███████░░░ 68% | ✓ | ✓ | ~<sup>20</sup> | ~<sup>21</sup> | ✓ | ~<sup>22</sup> | ✓ | ✓ | ~<sup>23</sup> | ~<sup>24</sup> | ~<sup>4</sup> | ~<sup>25</sup> | ✓ |
| Trelby, clean | █████░░░░░ 45% | ✓ | ✓ | ✗<sup>26</sup> | ✗<sup>13</sup> | ~<sup>5</sup> | ✓<sup>27</sup> | ✓ | ✓ | ✗<sup>28</sup> | ~<sup>24</sup> | ✗<sup>8</sup> | ✗<sup>29</sup> | ✓ |
| PDF | █████░░░░░ 50% | ✓ | ✓ | ✗ | ✓ | ✗ | ✓ | ✓ | ✓ | ✗ | ✗ | ✗<sup>30</sup> | ✓ | ~<sup>31</sup> |

✓ survives the round trip, ~ degrades, ✗ is lost; an empty cell: the format is not tried with it. A format with two rows is written in either mode (`-mode roundtrip`, the default, or `-mode clean`); its third mode, `-mode full`, keeps what roundtrip does (its row) and Accolade's end blocks (`/* Notes`, `/* Source`, …, the language line) as notes too, so that a whole Accolade script comes back (cli's TestRoundTripFull).

\* Fountain inside a bundle: the score is the Fountain text's it carries, on the features every format here shares (as Fountain's is), so a bundle ranks by its Fountain; ties keep Lexington's order, Fountain first. This matrix is Lexington's own test, so a format that Lexington's own app (Accolade) writes has an inside track. Highland is checked against Lexington's reading of Highland 2 files, not against Highland itself: of the real files in bundle/testdata/highland, only MarkerTest.highland was saved by Highland 2 (the other four were written by highwater-too's scripts as Highland 2 writes a new document, and opened in it). Container extras, not scored yet (a Production group of features is to score them for every format): Highland: its settings in info.json (the template among them), characters.json, navigatorFilters.json, sprints.json and assets/; Accolade: its sources (assets/source.md), drafts (assets/drafts/), production data (assets/production/), the settings it carries for Lexington, `[[from: …]]` links and the images in assets/.

Each format is scored on how complete its round trip is: a feature that survives counts 1, one that degrades ½, one that is lost 0, summed over the features its test scripts try and given as a share of them. A round trip is a write and a read, so one score covers both. The formats are ranked by it, best first (a format with modes by its default, roundtrip; ties in Lexington's order); a format Lexington only writes has no round trip to measure, so it has no score and is listed apart.

1. the outline comes back in notes as well.
2. a section, and a synopsis not on a heading, go in the next paragraph's note: OSF has no outline.
3. in the next paragraph's note.
4. a note at its place, `/* … */` and all, which the other program shows as a note.
5. kept, the outline's plain notes among them.
6. a section and a synopsis not on a heading are plain notes on the next paragraph.
7. an act break is a plain note on the next paragraph.
8. left out, an OMITTED scene's kept text too: what the writer cut is not handed on.
9. a caret after the second speaker (`BOB ^`), as through Trelby.
10. as Fountain's markers (`> THE END <`).
11. sections and synopses not on a heading as notes (`# …`, `= …`).
12. as Fountain's marker on the heading (`#1#`): Celtx numbers scenes itself.
13. the two speeches one after the other, without the caret.
14. plain action, without `> <`: Celtx has no centring.
15. the fields Celtx has no place for (Draft date, Notes) left out.
16. sections and synopses not on a heading are plain notes.
17. an act break is a plain note.
18. left out: Celtx numbers scenes itself.
19. kept; lyrics of their own are lines of action, without the `~`.
20. as Fountain's markers in the text (`**bold**`): Trelby styles only whole element types.
21. a caret after the second speaker (`BOB ^`), the speeches one after the other.
22. action indented to the centre, as Trelby's own Fountain import does; a line nearly as wide as the page keeps `> <`.
23. a deeper section and a synopsis are notes (`## …`, `= …`).
24. Trelby's act break, in capitals.
25. as Fountain's marker on the heading (`#1#`): Trelby numbers scenes itself.
26. dropped, as Trelby styles only whole element types.
27. action indented to the centre; a line nearly as wide as the page plain action.
28. a deeper section and a synopsis are plain notes.
29. left out: Trelby numbers scenes itself.
30. a PDF has no notes to keep it in.
31. 1 of 2 come back as they were (in testdata/input/roundtrip.fountain).

What `-mode clean` leaves out, or writes otherwise, that roundtrip keeps as Fountain's markers (each format's `CleanDrops`, as `cli.Format.Clean` has them):

- **Final Draft (FDX)**: Boneyard: left out, an OMITTED scene's kept text too: what the writer cut is not handed on.
- **Fade In**: Sections and synopses: a section and a synopsis not on a heading are plain notes on the next paragraph; Act breaks: an act break is a plain note on the next paragraph; Notes: kept, the outline's plain notes among them; Boneyard: left out, an OMITTED scene's kept text too: what the writer cut is not handed on.
- **Open Screenplay Format (OSF)**: Sections and synopses: a section and a synopsis not on a heading are plain notes on the next paragraph; Act breaks: an act break is a plain note on the next paragraph; Notes: kept, the outline's plain notes among them; Boneyard: left out, an OMITTED scene's kept text too: what the writer cut is not handed on.
- **Trelby**: Emphasis: dropped, as Trelby styles only whole element types; Dual dialogue: the two speeches one after the other, without the caret; Centred text: action indented to the centre; a line nearly as wide as the page plain action; Sections and synopses: a deeper section and a synopsis are plain notes; Notes: kept, the outline's plain notes among them; Scene numbers: left out: Trelby numbers scenes itself; Boneyard: left out, an OMITTED scene's kept text too: what the writer cut is not handed on.
- **Celtx**: Dual dialogue: the two speeches one after the other, without the caret; Centred text: plain action, without `> <`: Celtx has no centring; Lyrics: plain dialogue or action, without the `~`; Sections and synopses: sections and synopses not on a heading are plain notes; Notes: kept, the outline's plain notes among them; Act breaks: an act break is a plain note; Scene numbers: left out: Celtx numbers scenes itself; Lines of a paragraph: kept; lyrics of their own are lines of action, without the `~`; Title page: the fields Celtx has no place for (Draft date, Notes) left out; Boneyard: left out, an OMITTED scene's kept text too: what the writer cut is not handed on.

Written only: HTML, Word (DOCX), OpenDocument (ODT), Word 97–2003 (DOC), LaTeX, PDF through HTML (wkhtmltopdf), PDF through LaTeX (LaTeX), EPUB, FictionBook (FB2), Rich Text (RTF), Markdown, Kindle (AZW3) (Calibre), Mobipocket (MOBI) (Calibre), Mobipocket (PRC) (Calibre), eReader (PDB) (Calibre), Sony Reader (LRF) (Calibre), Microsoft Reader (LIT) (Calibre), reStructuredText (pandoc), Pandoc JSON (pandoc), Pandoc native (pandoc), Manual page (pandoc), Textile (pandoc), MediaWiki (pandoc), Org mode (pandoc), AsciiDoc (pandoc).
<!-- formats:end -->

### Other programs' formats: Fade In, Trelby, KIT Scenarist, Celtx, Final Draft 5–7

`lexington IN OUT` (or `-i IN -o OUT`) converts any format Lexington reads into any it writes, each told
by its name, else (the input) by its content; the other flags go before, between or after the files, and
`IN` alone writes to standard output:

```bash
lexington script.pdf script.fountain                 # the shortest form
lexington -i script.pdf -o script.fountain           # any screenplay PDF, read back to Fountain
lexington -i film.fadein -o film.fdx                  # Fade In to Final Draft
lexington -i film.trelby -o film.kitsp                # Trelby to KIT Scenarist
lexington old.fdr old.fdx                             # a Final Draft 7 script (.fdr), to open in today's Final Draft
lexington script.pdf script.celtx                     # a screenplay PDF, to keep writing in Celtx 2.9
lexington -scripts film.celtx                         # a Celtx project's scripts and text documents
lexington film.celtx -script 2 stage.fountain         # its second script (by number or title)
lexington comic.celtx comic.pdf                       # a Celtx comic, printed as -e comic
lexington -i film.fountain -o film.fadein -form folder    # an unzipped .fadein
lexington -i film.fountain -o film.osf -osfversion 1.2    # an older Fade In's OSF
lexington -i download -o film.fountain                # no extension: told by its content
```

**Three modes** for Trelby, Celtx, Fade In, OSF and Final Draft, whose formats lack places for some of
Fountain's elements: `-mode roundtrip`, the default, keeps those as Fountain's markers in the text (`**bold**`
in Trelby, `MARY ^`, `> THE END <` in Celtx, `## A section` in a note), which the other program shows as they
are and Lexington reads back as they were, so that nothing is lost; `-mode clean` writes only what that
program shows as its own, for a file to hand on: emphasis it cannot style is dropped, dual dialogue is two
speeches one after the other, a centred line is its centring (Trelby's indent) or else action, the
outline is plain notes, and the boneyard is left out; `-mode full` is roundtrip and Accolade's end blocks
too (below). What clean leaves out, per format, is listed under the table of formats above (and is
`cli.Format.Clean` for programs, from each writer's `CleanDrops`; the writers take `Mode writer.Mode`).
Final Draft writes no Fountain markers in any mode (what it has no place for, the outline, is left out):
its modes are about the boneyard alone. KIT Scenarist has a place for all of it, so it takes no mode.

**The boneyard** (`/* … */`, an OMITTED scene's kept text among it) is a note at its place, roundtrip and
full, in each format with notes and no boneyard of its own (Final Draft, Fade In and OSF, Trelby, Celtx), its
text the boneyard as it is, `/* … */` and all: the other program shows it as a note, and Lexington reads such
a note back as the boneyard. Clean leaves it out: what the writer cut is not handed on. KIT Scenarist keeps it
as its own non-printing text; a PDF has no notes, so it is lost there. Accolade's end blocks (`/* Notes`,
`/* Source`, `/* Characters`, …, the language line) are its own data, not the script's boneyard: roundtrip
leaves them out of those notes, and `-mode full` keeps them as notes at the script's end, so that a whole
Accolade script goes through the other program and comes back.

The lines of one paragraph (a montage's, a speech's) are one paragraph with line breaks in each format, so
that a program that spaces its paragraphs adds no blank lines between them.

```bash
lexington -mode clean film.fountain film.trelby       # for someone who writes in Trelby
lexington -mode full film.fountain film.fdx           # through Final Draft and back, Accolade's end blocks too
```

| Program | Read | Written | What it keeps |
|---|---|---|---|
| Fade In (`.fadein`, zipped or a folder; `.osf`) | OSF 1.2, 2.x, 3.0, 4.0, 5.0 | OSF 5.0, Fade In 5's (`-osfversion 4.0`, `2.0`, `1.2`) | all printed elements and emphasis, dual dialogue, scene numbers, page breaks, notes, a scene's synopsis, the boneyard as a note (`/* … */`); the title page |
| Trelby (`.trelby`) | formats 1–3 | format 3 | the text of each element and its type, emphasis and dual dialogue as Fountain's markers in the text, centred lines indented as Trelby's own import indents them, scene numbers as Fountain's (`#1#`), notes, the boneyard as a note (`/* … */`), the title page; no page breaks |
| KIT Scenarist (`.kitsp`) | its projects (0.7) | a new project, as KIT 0.7.2 makes one | all elements and emphasis, dual dialogue, scene numbers and colours, folders as sections, notes as review comments, the title page's fields; no page breaks |
| Celtx (`.celtx`, desktop 2.x) | its projects: the first script, or `-script`; screenplays, stage plays, audio plays, AV scripts, comics and text documents | a project of one screenplay or stage play (*unverified* in Celtx) | all elements and emphasis, notes, a scene's index card as its synopsis, the title page Celtx has, and for programs the breakdown tags (Cast, Props, Sound written); dual dialogue, centred lines, lyrics, the outline and scene numbers as Fountain's markers, the title page's other fields (Draft date) as `Key: value` lines atop the contact, the boneyard as a note (`/* … */`); no page breaks |
| An outliner (`.opml`: Workflowy, OmniOutliner, Accolade's outline export) | OPML 1.0 and 2.0 | — (Accolade writes one) | the script's structure, as Accolade's File › Open reads one: items holding others as sections, a scene heading (by the script language's words) as a scene, other items as synopses (beats), each item's note under it; a flat list in a section named for the outline's title |
| Final Draft 5–7 (`.fdr`, templates `.fdt`) | the format Final Draft 7 saved | as Final Draft 7 saves a script (*being tried in Final Draft 7*) | all elements (the template's own as theirs), bold, italics, underlining and capitals in any combination, script notes, scene numbers, revisions (`-revisions`), the title page; dual dialogue; no header, footer, locked pages or page breaks |

- **Fade In:** a `.fadein` is a zip holding the script as `document.xml`, in Fade In's Open Screenplay
  Format; like a `.highland` it can be a folder, and is written back in the form it has, what else is in it
  kept. OSF has no outline: a section (`# Act One`) and a synopsis not on a scene heading go in the next
  paragraph's note, which Fade In does not print either. A note is always on a paragraph, Fade In's only
  place for one: a line of notes (`[[…]]` alone) goes on the paragraph after it and reads back as a line of
  notes before it, so does a note inside a paragraph's text (in a speech it stays at the speech's line). The
  format is known from the OSF SDK's samples and real `.fadein` files (OSF 3.0 and Fade In 5's 5.0): written
  in 5.0, a script Fade In 5 saved comes out with its settings, styles, paragraphs and title page as Fade
  In wrote them (Fade In's own state, such as `<fadein_settings>`, is left to it). In 1.2, whose emphasis is tags in the text (`<b>`), a `<` or `>` of the text's own is written
  `&lt;`, a guess: no 1.2 file seen has one.
- **Trelby:** as Trelby's own `fileformat.txt` and loader describe it. Its act break is a first-level
  section; deeper sections and synopses are notes that start with `##` and `=`, which read back as what
  they were. Trelby cannot centre a line (no element type or setting does), so a centred line is written
  as Trelby's own Fountain import writes one: action indented with spaces by half of what the line leaves
  of the action's width (60 characters, Trelby's default), which Trelby shows and prints centred. Such a
  line reads back as centred (by the file's own width), and so does `> THE END <`, as Lexington wrote it
  before 1.67.3; a line too wide to be indented by two spaces keeps those markers. Lyrics are dialogue. Trelby has no styles in its text (only for a
  whole element type, or a whole title string) and no dual dialogue, so they are kept as Trelby's own
  Fountain import keeps them with "Remove unsupported formatting markup" off: Fountain's markers in the
  text (`**bold**`, `*italics*`, `_underline_`, `\*` for a plain asterisk) and a caret after the second
  speaker (`MARY ^`), the two speeches one after the other. Trelby shows and prints them as they are; its
  Fountain export writes them out unchanged. Every Trelby file is read so, and an element type its config
  exports bold, italic or underlined reads as styled throughout. A title page value styled as a whole
  keeps its style in the title string's flags; styled in part, it is written plain. A note within dual
  dialogue is written after it, so that the caret still pairs the two speeches.
- **KIT Scenarist:** a project is an SQLite database, read and written by Lexington itself (no SQLite
  library, so it works in the browser too). Written projects pass `sqlite3`'s integrity check; none has
  been opened in KIT itself yet. The title page maps as KIT's own Fountain import maps it (Credit is its
  genre, Draft date its year).
- **Celtx:** the desktop Celtx (2.x, given up around 2012) saves a project as a zip: `project.rdf`, an RDF
  catalogue of its documents, and each script as HTML, a paragraph a `<p>` whose class is its element
  (`sceneheading`, `action`, `character`, `dialog`, `parenthetical`, `transition`, `shot`, a stage play's
  `act`). A project can hold several scripts (a screenplay and its stage adaptation): the first in the
  project's tree is read, `-script N` (or its title) reads another, `-scripts` lists them. Emphasis is
  `<b>`, `<i>`, `<u>`; a note is Celtx's note at the end of its line; the title page is the script's title,
  author, credit ("By"), source, copyright and contact (Draft date and Notes have no place). A scene's
  index card text is its synopsis. Breakdown tags (`<span class="cast" ref="…">`) are read as Lexington's
  breakdown (`celtx.ParseTags`, as `fdx.ParseTags`), the item's name and department from the catalogue;
  `CeltxWriter.Tags` writes Cast, Props and Sound, the departments seen in a project Celtx saved, and leaves
  other categories' words plain. As with Final Draft's, `lexington IN OUT` itself does not carry the tags
  from one file to another. Celtx numbers scenes itself, so its numbers are not read and none are written;
  attachments (media) are passed over; the storyboard, schedule and other documents are not read. What
  Celtx lacks is kept as Trelby's is: a caret on dual dialogue's second speaker, `> THE END <`, `~` before
  lyrics, sections and synopses as notes (`# Act One`, `= …`). The writer follows what Celtx itself writes
  (the files stored, the catalogue's tree, a Master Catalog, the scenes by their headings' ids); no Celtx
  has opened one yet.
- **Celtx's other kinds:** each document is read as its kind, in Lexington's own terms, and laid out as
  the preset of that kind when no `-e` is given (`-scripts` shows which):
  - a **stage play** (`TheatreDocument`, `-e stageplay`): its act breaks are sections (`# ACT I`), its
    scenes headings. Written back as a stage play when the script is laid out as `stageplay` or
    `stageplay-uk` (`CeltxWriter.Kind`, `celtx.KindFor`), a first-level section in capitals an act break
    (in the clean mode any), other sections notes as in a screenplay; its cast list is not read.
  - an **audio play** (`RadioDocument`, `-e radio`): its sound, music and voice cues are action, as
    typed (`SOUND: …`, `MUSIC: …`), as the radio preset prints its effects. Read only: a cue read back
    from Fountain does not tell sound from music. Its cast list is not read.
  - an **AV script** (`AVDocument`, `-e av`): its shots (the picture column) are action as typed, its
    speeches the sound column, which the av preset prints side by side: each shot in the VIDEO column
    beside the speeches after it in the AUDIO column, on the same row. Side by side in the PDF only; the
    other formats (HTML, docx, odt, ...) print a shot and its sound one after the other, in their own
    columns' margins. Read only.
  - a **comic** (`ComicDocument`, `-e comic`): page by page and panel by panel, as Lexington's comic
    preset writes one: a page is a heading `PAGE 2` with the page's own text after it and a page break
    before it, a panel action numbered in its page (`Panel 1. …`), a caption a speech of `CAPTION`, a
    balloon the speech it is. Celtx numbers pages and panels as it shows them, so these numbers and
    words are Lexington's. Read only: a page or a caption read back would be a heading and a speech.
  - a **text document** (`TextDocument`: a novel's chapters, a synopsis, notes) is prose: its chapters
    (`<h1>`, a lower heading deeper) are sections, with their index cards as synopses, its paragraphs
    action, its notes and breakdown tags kept. `-script` picks it (numbered after the scripts; a project
    of text documents alone reads its first). For programs, `Project.Markdown` gives it as Markdown, to
    carry as a story's text: headings, paragraphs, lists, quotes, bold and italics; notes, pictures and
    underlining are left out. Not written.
  - a name typed with a colon (`VOICE:`) in an audio play, an AV script or a comic loses it, as their
    presets print one; a speech with no name before it (after a transition) is action, as Fountain
    would read it; a speech's paragraphs are its lines, as in a screenplay.
  - templates hold no document to read (their catalogue names Celtx's own labels), and say so; the
    storyboard, schedule, catalogue and bookmarks are not read.
- **Carrying a text document into Accolade** (not done there yet): Accolade's adaptation reads its source
  as Markdown, beside the script (`story.md`) or in the script's `/* Source */` block. To take a Celtx
  novel as an adaptation's source it would read the project (`celtx.ReadProject`), offer its `Texts` (the
  scripts still import as they do), and keep `Project.Markdown` of the one chosen as that source; its
  import of a script would take the document's `Format` as the script's format (it imports through
  `celtx.ParseTags`, which reads the kind but leaves the format to the caller). Its Save a copy as Celtx
  passes the script's format to Lexington as `-e` does, so with this Lexington a script in the
  `stageplay` format is saved as a Celtx stage play.
- **Final Draft 5–7:** before FDX (Final Draft 8, 2009), Final Draft saved its scripts as `.fdr` and its
  templates as `.fdt`, a binary format it never published (today's Final Draft opens them, converting
  them to FDX, but no longer saves them). Lexington reads them (by the extension, or by their first bytes,
  `FD FD FD FD`), to salvage an old script without Final Draft into any format it writes: `lexington
  old.fdr old.fountain`, or `old.fdx` for today's Final Draft; and writes them (`lexington script.fountain
  script.fdr`) for those who still write in Final Draft 7, around the settings of Final Draft 7's blank
  screenplay, its text in Windows-1252. The format is as
  Final Draft 7's own files show it, its tutorial, sample scripts and 102 templates, and files saved in it
  (none of them in this repository): [docs/fdr-format.md](docs/fdr-format.md) describes it and what is not known of it. The
  text is in the codepage of the computer that saved it, Mac Roman or Windows-1252, as a number in the
  script's settings says (else as its curly quotes, dashes and accented letters suggest). Dual dialogue
  is read and written as Final Draft 7 keeps it, a list of where each starts. Not read or written: the
  header and footer, locked pages, page breaks.
- **For programs:** `cli.ReadScreenplay` reads a file in any of these formats as the command line does;
  `cli.Inputs` and `cli.Formats` list what is read and written; the `osf`, `trelby`, `kitsp`, `celtx`
  and `fdr` packages do each format alone.

### Celtx Desktop export

Celtx 2.9 printed by sending the script to render.celtx.com, which is gone: its PDF export and print
preview fail. Lexington stands in for it on your own computer:

```bash
lexington --celtx-render                       # http://127.0.0.1:7290 (a port alone, 8000 or :8000, is this computer's)
lexington serve --celtx-render 127.0.0.1:8000  # another address
lexington serve --celtx-render                 # the same
accolade --celtx-render                        # in Accolade, once it embeds this Lexington
```

- `POST /as/pdf`: the body the script's HTML as Celtx sends it (`text/html; charset=UTF-8`), the answer
  `200` and the PDF.
- `POST /as/html`: the PDF's pages in HTML, for the print preview: one `<div class="page">` a page right
  under `<body>`, each line placed where the PDF has it, in CSS 2.1 alone (no flexbox, grid, custom or
  logical properties, no web fonts: Celtx's Gecko 1.9 has none), the script's `<span id="cursor">` kept
  where its letter is printed, so the preview scrolls to it.
- `{{INCLUDE: …}}`s in a script sent are not followed: the server reads no file of its computer.
- Anything that fails answers a status that is not 2xx, with what failed as plain text (`400` for what
  is not a Celtx script). Plain http, on this computer only unless given another address; one script is
  printed at a time; `GET /` says what the server is.

In Celtx, set the preference `celtx.server.render.selection` to `127.0.0.1:7290`. Celtx puts
`https://` before it itself (in `components/nsCeltxService.js`): change that one `https` to `http`
there, since the server speaks plain http. (Not yet tried against a running Celtx.)

The script's head says how Celtx would print it; Lexington takes its `CX.*` metas as the options not
given on the command line (the server takes them as they are):

| Celtx's meta | Lexington |
| --- | --- |
| `CX.script.format` | the format: `screenplay`, `stageplay` (`-e stageplay`), `radioplay` (`-e radio`), `columns` (`-e av`), `comic` (`-e comic`) |
| `CX.page.size` | `USLetter` or `A4` (`-page`) |
| `CX.sceneNumbering` | `none`, `left`, `right`, `both` (`-scenenumbers`; Celtx's headings carry no numbers, so the scenes are numbered) |
| `CX.dialog.breaks.enabled` | `false`: no speech broken over a page (`-pagination keep+widows`) |
| `CX.dialog.breakbottom.text`, `CX.dialog.breaktop.text` | what a broken speech gets, `(MORE)` and `(CONT'D)` (`-more`, `-contd`) |
| `CX.scene.breaks.enabled` | `true`: the scenes' CONTINUEDs (`-continueds`) |
| `CX.omitTitlePage` | `true`: no title page (`-notitlepage`) |
| `CX.byline`, `Author`, `DC.source`, `DC.rights`, `CX.contact` | the title page's Credit, Author, Source, Copyright and Contact |

Not supported, for want of the like in Lexington: `CX.dialog.autocharcontinueds`, `CX.sceneLinesBetween`,
`CX.showSceneHeading`, `CX.scenePageBreaks`, `CX.scene.breakbottom.text` and `CX.scene.breaktop.text`
(the CONTINUEDs are Lexington's own words), `CX.scene.continuedsnumbered`, `CX.soundCueNumbering`,
`CX.audioFormat`, and the BBC formats' `CX.bbcShowName`, `CX.bbcSketchName`, `CX.bbcContact`.

The same HTML converts on the command line too: a Celtx script's HTML is read by its content (or with
`-from celtx`, from a file or `-i -`), and so is a zip holding a `script*.html` with no `project.rdf`:

```bash
lexington export.html export.pdf                                # read as Celtx's by its paragraphs
lexington -from celtx -i - -o export.pdf -status-file export.err < export.html
```

For a caller that cannot wait for the exit code (a Windows program in Wine starting a Unix one gets
control back at once), `-o` is written whole or not at all (into a folder of its own beside it, then
moved in its place) and `-status-file PATH` is removed first and written with why the run failed. A
Windows program can also run Lexington's own `lexington.exe` (a console program, from the releases) and
wait for it.

### Word and LibreOffice (DOCX, ODT)

Lexington writes `.docx` and `.odt` itself, without pandoc, ready to be
edited further: every kind of element is a paragraph style of its own
(Scene Heading, Action, Character, Dialogue, Parenthetical, ...), so
changing a style changes the whole script, and dual dialogue is a
borderless table. The margins, styles and alignment are those of the
element settings or preset, on US Letter, A4 or A5 (`-page`):

```bash
lexington -i script.fountain -o script.docx
lexington -e musical -i show.fountain -o show.odt   # A5, the musical's suggestion
lexington -page a4 -i script.fountain -o script.docx
```

### EPUB Output
- Metadata integration (title, author, etc.)
- Chapter structure preservation
- Compatible with most e-readers

## Colors, Tags and Sides

Fountain notes are never printed, but they can color and select:

```bash
# scene headings and sections in their notes' colors ([[red]],
# [[COLOR BLUE]], [[#3366ff]], as Beat writes them); off by default.
# A scene without a color takes its section's. -colorstyle chooses how:
#   line        a bar beside the scene, down every page (the default)
#   marker      a highlighter behind the heading
#   background  a band behind the heading, across the text
#   text        the heading in the color
# -colorscope block: a marker or background over the whole block, not
# just the heading; -colortint: a light tint under a line's block.
# A block is a scene, or a section whole when the color is on it (a
# scene's own color inside it wins for its span), page by page.
# Tints and colors keep black text readable (WCAG contrast).
lexington -colors -i script.fountain -o script.pdf
lexington -colorstyle marker -i script.fountain -o script.docx
lexington -colorstyle background -colorscope block -i script.fountain -o script.pdf
lexington -colortint -i script.fountain -o script.html   # line+tint
# Blocks are always apart: a gap (a blank line) between one block and the
# next, also of the same color. -colorpatterns gives each color's bar a
# pattern of its own (dashes, dots, double, ...), so that it does not
# rest on hue alone; docx and odt use their nearest border styles.
lexington -colorpatterns -i script.fountain -o script.pdf

# only the scenes and sections with a note [[London]] or [[New York]]
# (whole note, any case; a color is a tag too), with all under them
lexington -tag London -tag "New York" -i script.fountain -o london.pdf

# an actor's sides; the mode is needed:
#   full      every scene the character speaks in, whole
#   cue       their speeches, each after the speech before it
#             (-cuewords 5: only its last five words)
#   isolated  their speeches only
lexington -character EDWARD -sides cue -cuewords 5 -i bigfish.fdx -o edward.pdf

# number the scenes that have none: on from the last whole number
# (count), or as a locked shooting script, keeping every number there is:
# a new scene between 10 and 11 is 10A (then 10B; between 10A and 10B,
# 10AA), or with A11, A11 (then B11; between 10 and A11, AA11); one
# before the first is A1, one after the last the next number
lexington -number 10A -i script.fountain -o script.pdf
```

A scene number is a label: Fountain allows `#110A#`, `#1-A#`, `#I-1-A#`,
`#1.#`. The numbering (`-number`, `lex.NumberScenes`, `lex.Renumber`) reads
one scheme, the one it writes: a whole number with letters after it (10A,
10AA, 10aA) or capitals before it (A11, AB11). Every other label is fixed:
never renumbered, never given to another scene, and no neighbour (a new
scene between 10, PROLOGUE and 11 is 10A).

An omitted scene is written `.OMITTED #12#`, the scene itself in a
boneyard under it (`fountain.OmitScene`, `fountain.RestoreScene`); it
prints as OMITTED with its number, in FDX too. The text keeps one OMITTED
heading a scene; `-mergeomitted` prints a run of them as one,
`12-14 OMITTED 12-14` (PDF, HTML, DOCX, ODT and the rest; FDX keeps one
heading a number):

```bash
lexington -mergeomitted -i script.fountain -o script.pdf
```

Version 1.13.0 wrote such a run into the text as `.OMITTED #12-14#`; it is
read as its scenes (one heading for each `/* Omitted 13` block under it),
and `fountain.SplitOmitted` rewrites it so.

`lex.Renumber` numbers the scenes again by a strategy: which scenes get a
new number (the others are pinned), A-scenes folded into whole numbers or
kept lettered, OMITTED ones dropped or kept, labels reserved (sent out,
never given again). Free scenes count on from the pinned one before them
and take a letter where a pinned number forces it.
`lex.ParseNumberSet` reads a typed list against the script's labels,
`5, 12A, 20-24`: a range runs from scene to scene in the script's order,
whatever their labels. `lex.PlanRenumber` turns a writer's strategy
(`lex.RenumberStrategy`, as Accolade's Renumber Scenes… dialog has it)
into that plan, and `fountain.RenumberText` writes it into a script: the
headings, dropped OMITTED scenes kept as boneyard (`/* Omitted scene`),
and the production block's lock lines and locked pages following.

`-renumber` does it on the command line: `clean` (every scene 1…n, A-numbers
folded, OMITTED dropped), or the strategy in words, as Accolade's
`:renumber` takes them: `keep LIST` or `only LIST`, `from A` `to B`, `fold`
or `letters`, `omitted drop|keep|runs`. `-dryrun` lists each heading's old
and new number:

```bash
lexington -renumber 'keep 1-40 letters omitted keep' -dryrun script.fountain
lexington -renumber clean script.fountain renumbered.fountain
```

Production reports come out as CSV: `-report scenes` (number, heading
with INT/EXT, location and time apart, page, length in eighths of a page,
who speaks), `locations`, `characters` or `cast` (numbered by size). The
pages are measured as `-e`, `-page` and `-pagination` print the PDF; a
scene is at least 1/8 and rounded to the nearest eighth
(`lex.EighthsOf`, `pdf.PDFWriter.Measure`, the `report` package):

```bash
lexington -report scenes -i script.fountain -o scenes.csv
# a page to print, as Accolade's Reports print it
lexington -report cast script.fountain cast.html
```

An `.accolade`'s production is reported as Accolade's Reports… makes it
(the `production` package): its breakdown (`assets/production/breakdown.json`,
each tag found again in the script by its words) as `-report breakdown`
(the breakdown sheets) and `elements`; its shooting schedule
(`schedule.json`) as `oneliner` and `dood` (Day Out of Days), and `ics`,
its dated shoot days as a calendar. `breakdown`, `oneliner` and `dood`
are drawn as a PDF with `-to pdf` (or an output `.pdf`). A plain Fountain
script's Beat tags are its breakdown. A Fountain script's cast, in every
report, is who speaks and who is introduced in capitals in the action
(a character who speaks somewhere). An FDX or Celtx project written from
an `.accolade` carries its breakdown's tags (an FDX the cast from the
cues too), as Accolade's export does:

```bash
lexington -report breakdown film.accolade sheets.pdf
lexington -report oneliner film.accolade oneliner.html
lexington -report ics film.accolade shoot.ics
lexington film.accolade film.fdx
```

Locked pages: `-lockpages` writes where each page starts (by its words,
so edits elsewhere do not move it); `-lock` keeps those pages after
edits, text that grows going onto A-pages (12A, 12B) and a page whose
text is gone giving its number to the one before (12-13). The FDX gets
them as `<LockedPages>`. `-continueds` prints the scenes' (CONTINUED)
and CONTINUED: where a scene breaks over pages:

```bash
lexington -i script.fountain -to pdf -lockpages -continueds -o pages.txt
lexington -i script.fountain -to pdf -lock pages.txt -o script.pdf
```

The title page stays, scene numbers are the script's own, and the
sections above a scene that is kept stay as headings. In a settings
file, a set's `notecolors` rule switches colors on, its `Style` the
color scheme: `line`, `marker+block`, `background+block`, `line+tint`,
`line+patterns`, ... Programs use
`lex.FilterTags`, `lex.Sides` and `rules.Set.WithColors`. In FDX, a
scene's color is Final Draft's scene color either way.

## Dual Dialogue

Lexington properly handles dual dialogue (simultaneous character speech) using the `^` syntax:

```fountain
ALICE
I can't believe this is happening.

BOB ^
Neither can I.

ALICE
What do we do now?

BOB
I guess we figure it out together.
```

This creates properly formatted side-by-side dialogue in HTML and PDF outputs.

## Testing

The `testdata/` directory contains comprehensive test files:

- `testdata/input/`: Source files for testing different features
- `testdata/output/`: Generated outputs (not tracked in git)

Run tests with various input files:
```bash
# Test basic screenplay formatting
lexington -i testdata/input/basic_screenplay.fountain -to html -o test.html

# Test dual dialogue
lexington -i testdata/input/dual_dialogue.fountain -to html -o dual.html

# Test complex formatting
lexington -i testdata/input/complex_screenplay.fountain -to pdf -o complex.pdf
```

## Using the command line from Go

The command line is the `cli` package, so other programs can offer the
same conversions (Accolade does, as a graphical Lexington):
`cli.Main(ctx, args)` runs it with arguments, `cli.Convert(ctx, opts)`
converts a file, `cli.Write(ctx, screenplay, opts)` writes a parsed
screenplay, and `cli.Formats` lists the output formats and the programs
some of them need. With `Options.Record` set, writing a PDF also gives
its pages as drawn (see *Showing the PDF's pages*).

## Contributing

Feel free to contribute! Areas where help is particularly welcome:

- Additional output formats
- Enhanced PDF page break handling
- More configuration options
- Bug fixes and improvements

## Dependencies

- **Go**: Required for building and running
- **pandoc**: Optional, for the formats InQuire does not write (reStructuredText, Org, AsciiDoc, man, Textile, MediaWiki, pandoc's JSON and native); EPUB, RTF, FictionBook and Markdown need no other program
- **Calibre** (`ebook-convert`): Optional, for AZW3, MOBI, PRC, PDB, LRF and LIT
- **wkhtmltopdf**: Optional, required for HTML-to-PDF conversion (`-to htmlpdf`)
- **LaTeX**: Optional, required for LaTeX-to-PDF conversion (`-to latexpdf`)

### Installing Dependencies

```bash
# Install wkhtmltopdf for HTML to PDF
# On Ubuntu/Debian:
sudo apt-get install wkhtmltopdf

# On macOS:
brew install wkhtmltopdf

# On NixOS or with nix:
nix-shell -p wkhtmltopdf

# Install LaTeX for LaTeX to PDF
# On Ubuntu/Debian:
sudo apt-get install texlive-latex-base texlive-fonts-recommended

# On macOS:
brew install basictex

# On NixOS or with nix:
nix-shell -p texlive.combined.scheme-medium
```

For the command line options, see `lexington -h` and `lexington help TOPIC` (`lexington help all` for every flag).
