# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.87.0] - 2026-12-11

### Changed
- ADR cue sheets no longer list a line just because the script has changed it since it was shot (a near match): `-changed` turns that on, reason "line changed" (`report.TimingOptions.MarkChanged`). Off by default, because with a transcription (Whisper and the like) as the timing, near matches are mostly the transcription's slips. The spotting list still shows such lines as `near`.

### Fixed
- Timing: a line changed at its last (or first) word lost that word in the line to record, the ADR page and the subtitles (`Listen. Do you hear that` for `…that humming?` shot as `…buzzing?`): a near match now covers the whole sentences it is in (to their closing punctuation and any symbol after it), over the words no other cue took: never a speech's other sentences, which may be cut from the film, nor another cue's part of a speech said in several. A full stop after a common abbreviation (Mr., Dr., St.) does not end a sentence. The timing layer's fragment names the whole sentence, and a layer written by 1.86.0 is read back whole too.
- Timing: symbols and emoji at a line's start or end (`… told us. 🟙`) were left out of the line to record and the subtitles; the line is the script's text as written.
- Timing: malformed cues were dropped without a word. A cue without a timing line it reads, a cue (label, CSV row) without text (a CSV row with a reason or notes is kept), and one ending before it starts (kept) are now said on stderr with their line in the file, and listed by the readers (`timing.Malformed`, a second result of `timing.Read`, `ReadSRT`, `ReadVTT`, `ReadLabels`, `ReadCSV`); the rest is read.

## [1.86.0] - 2026-12-11

### Added
- **Timed scripts: ADR cue sheets, spotting lists and subtitles** (Accolade's docs/TIMING.md, step 1). `lexington -timing film.srt -to adr.csv film.fountain adr.csv` matches the timing of a cut to the script's lines and writes:
  - `-to adr` (`.csv`, `.html`, `.pdf`): the ADR cue sheet, the lines to record again (those the timing gives a reason, and those the script has changed since they were shot), columns cue, reel, character, in, out, duration, line as shot, line to record, reason, notes, take; `-cue '{initials} {reel}-{n:03}'`, `-reel 20m` and `-fps 23.976|24|25|29.97|29.97df|30|50|59.94|59.94df` set the numbering, reels and timecodes.
  - `-to spotting`: the same for every line.
  - `-to srt`, `-to vtt` (`-to film.srt` names the format as a file's name does; the file is OUT): subtitles of the script's current text at the cut's times, the speaker as WebVTT's `<v>` or SRT's dashes, a `(TRANSLATION)`/`(SUBTITLE)` side's text for its speech; lines over `-sublength` (42) and reading faster than `-subspeed` (17 characters a second) are reported, never cut.
  - `-to timing`: the match as a layer (JSON) for Accolade, each line as a text fragment of the script; read back with `-timing film.json` it is found again in an edited script.
  - How the lines matched is said as it runs: added lines (in the cut, not in the script), ambiguous ones, and the script's lines cut.
  - Marking lines for ADR: `-to spotting.csv`, fill in the reason column in a spreadsheet, then `-timing spotting.csv -to adr.pdf` (a spotting list reads back as a timing).
- Timing files read: SRT, WebVTT (`<v Name>`), Audacity/Tenacity labels, CSV (`start,end,text[,character][,reason][,notes]`, a header row with flexible names, comma, semicolon or tab). `-sdh` matches action lines too.
- Packages `timecode` (SMPTE timecodes at exact frame rates, drop-frame included; clock times; arithmetic and conversion) and `timing` (the formats, the matcher, the layer, subtitles); `report.TimingTable` (kinds `adr`, `spotting`) and `report.ADRScript`.
- The `adr` preset: the ADR sheet as a page, AV's rows side by side in three columns (cue and timecodes, character and line, reason and take). A `sidebyside` rule's `Pattern` names the headings over the columns (`VIDEO|AUDIO` by default); a third heading prints the transitions after a speech as a column of their own.
- `textfrag.Text`: a text's words indexed, to find a directive (`Find`), write the shortest one that names a range alone (`Directive`) and find words edited a little (`Nearest`); `textfrag.PrefixDistance` and `textfrag.Distance` (Accolade's `prefixDistance`, moved).

### Changed
- Built on InQuire v0.6.0 (named lists and counters, `.inqs`).

## [1.85.1] - 2026-12-10

### Fixed
- Reading a document into Markdown keeps a picture that is linked, not embedded (Word's linked pictures, a web page's picture beside it), as the link it was, instead of marking it left out.

## [1.85.0] - 2026-12-10

### Changed
- **PDF reading lives in InQuire now** (v0.5.0): the PDF parser and the general reading — text with positions, columns and reading order, garbled-text detection, OCR through Tesseract, right-to-left and small caps — moved to InQuire's `pdfparse` and `pdfread`, so any PDF can be read as a document there, not only screenplays. Lexington's `pdfin` keeps the screenplay classification on top. Screenplay output from PDFs is unchanged (compared on the PDF corpus), except one stray space after a soft hyphen that is gone.
- PDFs written through InQuire copy out the right text where one glyph stands for several characters (a missing glyph, a space and a no-break space).

## [1.84.0] - 2026-12-10

### Changed
- **Markdown documents through InQuire's one model:** `mddoc` writes Word, ODT, HTML and PDF through InQuire v0.4.0's format registry and typesetter instead of its old parallel writers. Its two looks are data: `mddoc/manuscript.toml` (PDF) and `mddoc/office.toml` (Word and ODT). `Setup.NotesAt` is a string, one of `mddoc.NotesPlaces`. PDFs are as before except A5, which is now the ISO size (419.53pt; it was 420.94pt, unlike Lexington's own Word and ODT).
- **Reading documents into Markdown** (`ReadFile`) gives plain Markdown again (1.83.0 returned InQuire's front matter and a Word file's whole style sheet).
- Word and ODT files carry heading bookmarks and name Lexington as their generator; a note cited twice is one note.

## [1.83.0] - 2026-12-10

### Added
- **Word 97–2003 `.doc` out:** `-to doc` (or `film.doc`, `old.fdr film.doc`) writes a screenplay as a binary Word document through InQuire, laid out as the DOCX is: Courier Prime 12 on the page and margins of `-page`, a paragraph style per element with its indents, alignment and emphasis (Scene Heading, Action, Character, Parenthetical, Dialogue, Transition right-aligned…), blank lines as space before, page breaks, the title page on a page of its own and the page number at the top right from the first script page (`1.`), dual dialogue as a two-column table. Scene headings are Word headings (outline level 2) in their own style. `office.Bundle` builds the InQuire document of a screenplay that every InQuire format is written from.

### Changed
- **EPUB, RTF and FictionBook from the screenplay's layout, not from Markdown:** `-to epub`, `-to rtf` and `-to fb2` are written from the same InQuire document as `.doc` (`office.Bundle`), no longer through the screenplay's Markdown. They now carry a style per element (EPUB as CSS classes, RTF as paragraph styles with the format's indents and Courier Prime; FictionBook keeps the text, its reader its own look), the title page's fields as centred paragraphs on a page of their own in place of emphasis, cues and dialogue as their own paragraphs in place of a quote, scene headings as level-2 headings (the e-book's contents) and space before where the script has blank lines. Dual dialogue is the two speeches one after the other (side by side only in `.doc`). They have no page numbers. `-to markdown` is unchanged and still the Markdown it was. EPUBs pass epubcheck.

### Dependencies
- InQuire with the `.doc` writer (its RTF and HTML/EPUB writers now write a paragraph's own spacing, indents, alignment, keep-with-next and page break; RTF a heading with a style of its own in that style).

## [1.82.0] - 2026-12-10

### Changed
- **EPUB, RTF, FictionBook and Markdown without pandoc or Calibre:** a screenplay's `-to epub`, `-to rtf`, `-to fb2` and `-to markdown` are written by InQuire v0.2.0's format registry (from the screenplay's Markdown, titled and authored as its title page is); FictionBook no longer needs Calibre. A Markdown document's `.epub`, `.rtf`, `.fb2` and `.tex` are InQuire's too, its citations in its style as the DOCX has them (`mddoc.Formats` adds `epub`, `rtf`, `fb2`, `latex`; `mddoc.Exports`). pandoc stays for what InQuire does not write (reStructuredText, Org, AsciiDoc, man, Textile, MediaWiki, pandoc's JSON and native), Calibre for AZW3, MOBI, PRC, PDB, LRF and LIT; the error when one is missing says InQuire does not write that format. `help formats` marks InQuire's formats.
- **Documents read into Markdown through InQuire:** `mddoc.ReadFile` (and `lexington notes.X notes.md`) reads Word (`.docx` and 97–2003 `.doc`), OpenDocument, RTF, EPUB, FictionBook and web pages by InQuire's format registry, as plain Markdown (no front matter, styles, ids, sizes or divs; superscripts as their text); a picture without data, or one that could not be saved, is marked `<!-- image left out: … -->` and counted, as before. A `.doc`'s pictures, headers, comments and text boxes are not read yet: the command line says so. `mddoc.Read` is gone (`ReadFile` reads); `mddoc.LeftOut` says what a kind of file loses.

### Fixed
- A screenplay's Markdown centres text in a `<div style="text-align: center;">` (its emphasis rendered) in place of HTML's old `<center>`, which made its EPUB invalid XHTML (epubcheck: the EPUBs Lexington writes pass now).

### Dependencies
- InQuire v0.2.0.

## [1.81.0] - 2026-12-09

### Changed
- **The general document engine lives in InQuire now** (`github.com/LaPingvino/inquire`), and Lexington builds on it; InQuire no longer depends on Lexington. Moved, under the same names unless said: `pdfw` (with `cff`, `sysfont`), `images`, `pace`, `lekhan`, `font`, `prose` (with `notosans`), `cite`; `pdf`'s general drawing as `canvas` (`Drawer`, `Doc`, `Recorder`, `Drawing`, `DrawnPage`, `Text`/`Box`/`Image`/`Link` marks, `Rasterizer`, `Shaper`, `Levels`, `VisualRuns`, `Mirror`, `AddFont`, `AddImage`, `DrawImage`, `ImageSize`, `SystemFont`, `SystemFallback`, `PageStart`, `NewDocSize`, …); the line direction of `lex` as `direction` (`LRM`, `RLM`, `Own` for `OwnDirection`, `LineRTL`); the Markdown half of `syntax` as InQuire's `syntax` (`Kind`, `Action`, `Empty`, the `Md…` kinds, `ClassifyMarkdown`, `MarkdownInline`, `MarkdownHeadings`, the citations), Fountain's kinds staying here as `syntax.Kind` values after its `Others`.
- `pdf.NewFpdf` is `pdf.NewDoc` (Lexington as the Creator); `pdf.NewFpdfSize` is `canvas.NewDocSize`; `pdf.JoinsBefore` is `lekhan.Joins`. A page start's resume state is opaque (`canvas.PageStart.At`); `Same` and `Resumable` work as before. PDFs name InQuire as their Producer. Screenplay PDFs print pixel for pixel as before.

## [1.80.0] - 2026-12-09

### Changed
- **Lexington's own PDF engine** (`pdfw`, `pdfw/cff`, `pdfw/sysfont`) replaces gofpdf, which is gone from go.mod: TrueType and CFF/OpenType fonts embedded as subsets (Type0/CID with ToUnicode, so copying and searching work), any number of fonts per page, links, outlines, page labels, metadata, transparency, PNG and JPEG with alpha. Screenplays print pixel for pixel as before (checked on the test files and a sample of real scripts); files are about 5% smaller.
- **Markdown documents take a missing character from a system font, glyph by glyph** (🟙, CJK, …): `PDFMissing` names only what no font on the computer has.

### Added
- **Tagged PDF for Markdown documents:** headings, paragraphs, lists, tables with header cells, figures with alt text, captions, quotes, code, links and notes in reading order; page numbers and rules as artifacts; the document's language; Arabic, Hebrew and Devanagari words carry their text as written. Read by screen readers and braille displays.
- **prose:** block and span looks (size, leading, colour, background, alignment, gaps, indents, breaks) and frame layouts (`Doc.Layout`: frames, chains, under/over placement, overflow), for InQuire; `Doc.Lang`.

### Fixed
- A table column as wide as its text no longer wraps it.
- Reading a PDF back, a font whose name starts with "Courier" (Courier Badi) is no longer taken for standard Courier.

## [1.79.0] - 2026-12-09

### Added
- **Markdown documents:** `lexington notes.md notes.pdf` (or `.docx`, `.odt`, `.html`, `.txt`; with pandoc
  EPUB, RTF, LaTeX…), as Accolade exports them: Noto Sans embedded in the PDF, `-doctitlepage`, `-docnotes
  foot|chapter|end`, `-notesperchapter`, `-altcaptions`, `-page`; citations from the front matter's
  `bibliography:` (else a library beside it or in its bundle, else `-library`) in its `csl:` style. And back:
  Word, OpenDocument, a web page or a PDF into Markdown (`notes.docx notes.md`), pictures kept beside it.
  A bundle holding Markdown (a TextBundle, Highland's prose templates, Accolade's Markdown documents) prints
  as a document, and a `.md` written into a new bundle makes a Markdown one. Help topic `documents`.
- **Versions of an .accolade:** `-versions` lists them (and each document's); `-atversion N|ID|NAME` reads
  one as the input, `-document NAME` a document's; `-compare A,B` word by word (`-perline`, `-summary`);
  `-saveversion NAME`; `-importversion FILE` (`-versionfrom WHO`, `-document` for a document's version);
  `-merge COPY` takes a copy's changes against the version it was made from (`-dryrun` lists them,
  `-conflicts refuse|ours|theirs|notes`). Help topic `versions`.
- **Packages moved from Accolade** (it now imports them): `prose` (Markdown, DOCX, ODT, HTML, PDF
  writing and reading; `prose/notosans`), `cite` (citations, CSL styles), `images`, `pace`, `syntax`,
  `scriptdiff`, `overlay`, `versions` (the versions model, history.toml, documents, import, merge) and
  `mddoc` (a Markdown document's page setup, title page, citations and export); `msgs` lets a program
  translate their messages.
- **An `.accolade`'s production on the command line:** `-report breakdown` (the breakdown sheets), `elements`,
  `oneliner`, `dood` and `ics` (the dated shoot days as a calendar) read its `assets/production/breakdown.json`
  and `schedule.json`, as Accolade's Reports… does; `breakdown`, `oneliner` and `dood` as a PDF with `-to pdf`.
  A plain Fountain script's Beat tags are its breakdown. An FDX or Celtx written from an `.accolade` carries its
  tags (an FDX the cast from the cues too).
- **`production` package** (moved from Accolade): the breakdown and the schedule, their files, a tag found again
  by its words and a strip by its scene (`production.Text`, `Breakdown`, `Schedule`, `Placed`, `Placement`), the
  cast introduced in capitals in the action, Final Draft's, Celtx's and Beat's tags in and out, and the reports
  made with them (`production.Reports`). `production.Script` is what a text is read with: `ScriptOf` reads it
  as Lexington does; a program with its own outline or character list gives its own.
- **An outline in (`.opml`, known by its content too):** Workflowy's, OmniOutliner's or Accolade's outline is read
  as the script's structure (sections, scenes, synopses, notes), as Accolade's File › Open reads one:
  `lexington outline.opml script.fountain`. The `opml` package (moved from Accolade) reads and writes OPML and
  indented text, and makes Fountain of an outline (`opml.Fountain`, `opml.WithTitleSection`).
- **`textfrag` package** (moved from Accolade): the Text Fragments syntax (`text=prefix-,start,end,-suffix`)
  Accolade's source links and breakdown tags name words with, read and written; and `textfrag.Words`, the words
  as they are compared.

### Changed
- **`-report scenes|locations|characters|cast` of a Fountain script** count a character introduced in capitals in
  a scene's action (one who speaks somewhere) in that scene, as Accolade's reports do. An unknown `-report` lists
  every kind.

## [1.78.1] - 2026-12-09

### Fixed
- **PDF import:** a speech may start between the action margin and the dialogue indent, so a cue over a slightly short dialogue line is no longer read as action.

## [1.78.0] - 2026-12-09

### Added
- **Help by topic:** `lexington -h` is the common uses and the topics (files, formats, batch, settings, page,
  revisions, colors, sides, dual, fountain, language, fix, import, reports), not 140 lines of flags. `lexington
  help TOPIC` (or `-h TOPIC`) is a topic's flags, `help FLAG` one flag, `help all` every flag by topic, `help
  settings KEY` what a key of the settings file is. The topics are made from the flags themselves; a test keeps
  every flag in a topic. A flag Lexington does not know says where the help is instead of printing all of it;
  `-h` exits 0, and the help goes to standard output.
- **`-translate LANG`:** a Fountain script's scene headings in another language's words (Accolade's Script
  Language > Translate): the matchups' proposals, `-words INT=ENE.,EST=` to change or keep one, `-dryrun` to
  list them. Converted on, the text is read in the new language.
- **`-languages`** lists the languages with their scene words and heading patterns; **`-ocrlanguages`** the
  languages the installed tesseract reads.
- **`-pages`:** a script's pages as CSV: a PDF's as it prints them (number, label, revision, title or OMITTED,
  marked lines, first line), any other's as Lexington's PDF prints it.
- **`-report` as a page to print:** with `-to html` or an `.html` output, a report is the HTML Accolade's
  Reports print, not CSV.
- **`cli.Help()`:** the command line's flags by topic (name, kind, usage, default), for programs that document
  them. `-help` no longer prints every flag in `flag.PrintDefaults`' form: a program that read that text (Accolade's
  docs/help test) reads `cli.Help()` instead.
- **`-renumber STRATEGY`** (help page): a Fountain script's scenes numbered again, as Accolade's Renumber
  Scenes… does: `clean` (every scene 1…n, A-numbers folded, OMITTED scenes dropped with their old text kept as
  boneyard), or in words, `keep LIST` / `only LIST`, `from A` `to B`, `fold` / `letters`, `omitted
  drop|keep|runs`. A locked script keeps its lock's lettering, and its production block follows (the numbers
  typed before the lock, the OMITTED runs setting, the locked pages' scenes). `-dryrun` lists each heading's old
  and new number. A bundle with Accolade's breakdown or schedule is refused (they would no longer match).
- **Renumbering in the library:** `lex.RenumberStrategy`, `lex.PlanRenumber`, `lex.UnlockPlan`,
  `lex.HandNumbers(After)`, `lex.SentKeepList`, `lex.ParseRenumberWords`, `lex.PageLock.Renamed`; and in
  `fountain` the text side: `SceneHeads`, `NumberWriter`, `PlanEdits` / `DropOmitted`, the production block's
  lines (`SceneLockIn`, `HandNumbersIn`, `WithBlockLine`, …), `WithEndBlock` and `RenumberText`. Accolade's
  Renumber, Unlock and `:renumber` use them, so the window, the terminal and the command line renumber alike.

### Changed
- `-h`, `-help` and `help` print to standard output and exit 0 (`-h` exited 2). `-report` with an `.html` output
  writes HTML (it wrote CSV under that name).

## [1.77.1] - 2026-12-06

### Fixed
- **Older and TeX-made PDFs read:** LZW-compressed streams (Acrobat Distiller 2–4 and other 90s PDFs: "unknown filter
  LZWDecode" before), ASCIIHex and RunLength, and every PNG and TIFF predictor. TeX's Computer Modern fonts are read
  in their own encodings (OT1, the typewriter's, math italic and symbols) where the PDF leaves the encoding to the
  font, so ligatures, quotes, dashes and bullets come out ("Jaffe", “…”, —, •, not "Ja e", \…", |). Ligatures read as
  their letters (ﬁ → fi), so words search and spell as typed. The 585-PDF test set reads the same as before.

## [1.77.0] - 2026-12-06

### Added
- **A scene heading printed by a pattern** (`Pattern` on `[Elements.scene]`, the grammar the languages read
  headings by): `Pattern = "{n}. {io} {place} - {time}"` prints `INT. KITCHEN - DAY #12#` as `12. INT. KITCHEN -
  DAY`; `{any}` is the heading as typed. The slots are read in the script's language (`-scenein`, the file's
  language part): a Korean, Chinese or German heading's parts are its own. Each slot can be put aside like the
  time: `[Elements.io]`, `[Elements.n]`, `[Elements.place]` with `Join` (`io` with `Join = "right"`: the scene
  word at the line's right). The old `Number = "%s/"` is read as `Pattern = "{n}/{any}"`, with the same output.
- **Three presets from real scripts and format guides**, their sources in their descriptions: `uk-tv` (BBC
  dramas' full stops: INT. NEWSAGENTS. DAY 1. 10.00), `drehbuch` (the place first: KÜCHE - INNEN/TAG) and
  `scenario-fr` (12. INT/JOUR – CUISINE, in bold). A story day typed after the dash (`- DAY 1`) is part of the
  time, where UK scripts print it; no format translates INT. into INNEN, since no source prints other words
  than the writer typed (docs/heading-parts.md): translating is done in the text (below).
- **Translating a script's heading words, as a library** (rules/translate.go): `ProposedWords` lists the scene
  words a script uses with the matchups' proposal in another language (INT. to BIN.), and `TranslatedLines` /
  `TranslatedHeading` rewrite the headings by a word map (word to word, "" keeps it), a heading the new language
  would not read getting a dot, an action line it would read as a heading a ! (`ActionLine`). The model of
  Accolade's Script Language > Translate, for it to call; times of day stay as typed.
- **PDF import reads printed heading parts back**: a time or a scene word set at the right of a heading's line,
  a number before a slash (`12/INT. …`), and with `-e` naming the format the PDF was printed with, its pattern's
  headings (`INT. KITCHEN. DAY.` back to `INT. KITCHEN - DAY`). A number the format gave a heading comes back as
  the heading's own (`#13#`).
- **What each page of a PDF says of itself** (`pdfin.ReadPages`, beside `ReadRevisions`, the same text): its number
  as printed (12, 12A, 12-13; from the header's line too, where a revised page prints it), the revision set and
  date its header names, whether it says only OMITTED, the rows its text went into, and its marked rows. The ground
  for putting revised pages back over the version they revise; nothing uses it yet.
- **Printed double brackets, `\[[`**: a backslash before `[[` makes it printed text, no note (`\[[SFX: a door
  slams]]` prints `[[SFX: a door slams]]`), as a backslash makes Fountain's emphasis markers text. This changes
  the reading of a script that wrote `\[[`: before, it was a backslash and a note. Written back as it is, and
  every output prints it without the backslash.
- **A PDF's printed double brackets stay printed**: text a page prints in `[[…]]` was read as a note and vanished
  from every output; it is read as printed text (`\[[`), and with `-importnotes` an import note (`brackets`)
  offers the note instead.
- **Only Fountain has notes**: a `[[` in the text of every other format Lexington reads is printed text, escaped
  on the way in (`\[[`), as a PDF's: Final Draft (FDX and 5–7), OSF and Fade In, Trelby, KIT Scenarist, Celtx
  (project and script HTML), a typescript's text and a web page's script, on the title page too. Each format's
  own notes (script notes, a paragraph's note, comments, note elements) stay Fountain notes. Written back, the
  brackets are as they print, no backslash (Trelby's writer drops it). Read as Fountain: `.fountain`, Highland,
  `.accolade`, TextBundle and Lexington's own `.lex`. `lex.EscapeText` is plain text as Fountain that reads as it
  is (its emphasis markers and double brackets escaped); `lex.FountainRuns` escapes a `[[` in the runs' text.
- **Notes that may be meant printed** (`fountain.NotesMeantPrinted`): a note that reads as a sound or music cue
  (`[[SFX: …]]`, `[[Music …]]`, `[[Sound of rain]]`) is offered as printed text (`note-text`), never changed by
  itself. A note in capitals alone is not one (`[[TODO FIX THIS]]` is the writer's).
- **Each place of the old, looser reading** (`fountain.LoosePlaces`): every line Lexington before 1.19 read
  otherwise than the spec, with what each reading makes of it (`fountain.LooseTypes`) and the edit `KeepLoose`
  makes there (`loose-reading`), to keep or change one by one. `KeepLoose` still takes them all; its count of
  places is now theirs (a blank line added before a line counted with it).
- Doubts found in a text and not noted in it (`End == At`): `fountain.ApplyDoubt` takes one in place,
  `fountain.NoteDoubts` writes them in as import notes for `Doubts`, `ApplyDoubts` and `DropDoubt`.

### Fixed
- **A revision set's date reads back as Lexington printed it.** Lexington's revision header writes the date day
  first (`02/01/06`), but PDF import read every such date month first: a Blue set dated 1 December 2026 came back
  as 12 January. Lexington's PDFs now name it as their Creator, with the layout of their revision dates ("Lexington;
  revision dates 02/01/06"), and import reads by that layout. Other PDFs are read on their own evidence, all their
  dates one way: a date on the title page or in a page's header that reads only one way (20/11/26, 11/20/26) settles
  it; else the order that keeps the sets' dates in their colours' order (Blue before Pink); else month first, as
  American scripts write them (day first for a Lexington PDF that names no layout). Dates written 2026-12-01 and
  Sept. 7, 1999 are read too, and a set whose date the title page writes so that it cannot be read takes the one
  its pages' headers write.
- **Revision marks of real revised pages** (found on published production issues): "(X)" in the right margin, as
  some studios mark a changed line, is read as a mark where the script sets it on three lines or more, and a mark
  run into a heading's scene number in the margin ("83*", "39A(X)", "12A (X)") marks the heading instead of staying
  in its text.

## [1.76.0] - 2026-12-05

### Added
- **Screenplays set out as text: a script archive's web page, a typescript's `.txt`** (`-from text`; `lexington
  script.html out.fountain`, `lexington script.txt out.fountain`). Read as a PDF's lines are, by the same reading
  (`pdfin.ReadText`, `pdfin.ReadHTML`): each character placed where Courier 12 prints it, its tabs at stops of 8
  (of 4 where lines typed with tabs and spaces line up only so), so the indents tell action, speech,
  parentheticals, names and transitions apart, and `-importnotes`, the doubts and the fixes of PDF import apply.
  Page breaks are the text's form feeds, its rules of dashes and its page numbers, and (MORE); a speech going on
  after NAME (CONT'D) is one speech, page numbers and (MORE)/CONTINUED go, scene numbers on both sides, a
  revision's mark at the right and dual dialogue typed side by side (in narrow columns too, or staggered, one
  column starting a row or more under the other's name) are read as in a PDF; a title page that runs on into the
  script ends at its first heading, FADE IN or line at the action's margin (not at a draft's date there with the
  script under it), its lines centred as typed, and one typed at the action's margin (title, "by", authors) is a
  title page too, each line centred. A typescript's own ways are read: a scene's number alone on the line above
  its heading numbers it (INT. or not; over CONTINUED it goes), numbers only in the right margin number the lines
  in capitals beside them as headings and shots' letters there go, an AV script typed in two columns has each
  paragraph's picture before its sound, a date and page typed at every page's foot goes, letter-spaced titles
  (`T H E   E N D`) close up, a typist's note before the title page follows it, and an indented paragraph's lines
  are no longer read as centred. A web page's `<pre>` blocks are the script (all of them, in order; the head, scripts,
  styles, comments and all around them gone), its entities decoded, a `<center>` centred; `<b>` around a whole
  name or heading is bold, as print's (a heading in bold or underlined capitals is one, unless the underlining
  runs on from or into a sentence's other lines), bold, italics and underlining of words Fountain's emphasis
  (`<u>never</u>` → `_never_`, one stretch where it wraps over lines). A page without `<pre>` is read by its
  paragraphs, set where their class or id says they print (`slug`, `act`, `speaker`, `dia`, `paren`, `trans`, and
  Lexington's own HTML's names, dual dialogue's table side by side), wrapped as on paper. Text is UTF-8, UTF-16
  (by its byte order mark) or Windows-1252.
- **A `.txt` is read as text set out as on paper when it is one** (a dozen short names in capitals at least,
  well in from the action), else as Fountain as before; `.html` and `.htm` are read so (a Celtx script's
  HTML still as Celtx's). A batch over a folder takes a page or a `.txt` only when it holds a script to read (a
  laid-out `<pre>` or text, or a dozen paragraphs classed as names or speech), never Lexington's own HTML
  export, which now names its generator (`<meta name="generator" content="Lexington">`; one from before is
  known by its markup); a single export named on the command line still reads.
- **One model of a script's names** (`lex.Names`, `lex.NamesOf`): which words a script writes as names, from its
  own evidence — a capital inside a sentence twice or more, a language's, people's, faith's, month's or day's
  name, or a pair with such a name set off from its sentence ("his daughters, Lidia and zofia, died") — and
  never in lower case where the case shows. `Recase` sets a text in capitals, lower case, sentence or title
  case with those names spelled as the script spells them and "I" kept, for case commands. PDF import's
  proper-noun notes, its parentheticals' case notes and its heading notes use it.

- **Correction preset "Long parentheticals as action"** (`-fix long-parens-action`): a parenthetical of
  fifteen words or more, which is really a direction ("(TO IMAGES OF …)"), made action without its
  parentheses: above the cue when it comes before the speech's words (above dual dialogue, whose columns run
  together), parting the speech when it stands between them (the rest under the name with (CONT'D)), after
  the speech at its end. Opt-in: in Hope Talks it takes the 11 image directions and 13 long actor's
  directions as well. Any correction that makes a speech's line something else than speech now takes it out
  of the speech so.

### Fixed
- **The name once (`-dualnames`) in HTML, DOCX and ODT too** (BIZIMA / BIZIMA ^, a speech and its translation):
  only the PDF printed it once, the others both names. The plan is now one place (`lex.PlanDual`, and
  `lex.DualPrinted` for the writers that print row after row) that all three follow: the name once before the
  columns, what differs ("(English)") over each column, a translation's side without its name, `-sideparen` and
  `-parenmerge` as in the PDF. FDX keeps both names, as Final Draft has them.
- **PDF import of scans: a page an inch off the others is put level** (the-matrix-revolutions, whose columns
  stand an inch apart and whose pages wander as much): levelling tells wide lines (action, headings), names
  and the rest apart. A page moves further than 0.3" only where its action and its names say so and it has
  two columns or more (not a page of talk, nor a song set in), and no page moves where its action would fit
  worse (a typist's deeper speech is no drift). Speeches 816 → 887 there (858 before levelling came in),
  quiz-show 1341 → 1360, the-matrix-reloaded 933 → 999. Over the 585-PDF test set 91 files change: 17
  read more speeches, 12 lose one to three (OCR junk names on a column's edge), 60,884 → 61,599 speeches
  in the files that changed; the changes read through.
- **PDF import: a script typed in two layouts is read with a model of each part's own**
  (born-on-the-fourth-of-july: its pages up to 44 with the names 3.3" in, past the names' window, the rest at the
  usual indents): the pages are cut where the names' and speeches' columns change for good. Speeches 192 → 402.
- **PDF import: a talky script's margin found by its headings when they wander over two tenths** (quiz-show
  took the speech's indent for the margin once its pages stood level).
- **A heading's time of day at the right (a format's `time` with `Join = "right"`) keeps the scene number in
  the margins**: the time took "#12#" along and printed it as text; it now ends where a transition set at the
  right does, a cell's margin in (it stood 0.08" further right). **PDF import reads such a heading back as
  one** ("INT. KITCHEN" … "DAY" was two names side by side).
- **Title pages (PDF and text): what the script is based on is its Source, on all its lines** ("Based on:" /
  the work / "by" its author; "Based on the novel by" / the author), no longer Contact or part of the
  author; **a draft's date or name under the author is the Draft date** ("FIRST DRAFT", "June 1, 1999"), not
  more of the author (a credit such as "Revisions by" still is); a short detail broken over lines at its "by"
  is one ("Screenplay" / "by" / a name); **and a revision's line in the page's top right corner, above the
  title, no longer keeps the page from being read as the title page**. 106 title pages of the 585-PDF test
  set change, nearly all for the better (the rest of every script unchanged; each change read; a few OCR'd
  pages stay muddled), and a PDF's round trip keeps the whole title page now (the format matrix's PDF score
  45% → 50%).
- **`-importnotes`: a parenthetical's lower case no longer capitalises the little words of cues** ("(getting up
  And preparing to leave)", "(sort Of smiling)", "(his Friend's shoulder)" from cues such as ANNA AND BEN,
  VOICE OF SECRETARY, FRIEND): a cue's word keeps its capital only where the script never writes it in lower
  case (`lex.Names.Speaking`), besides the script's names and the names of languages and peoples.
- **`-importnotes` in small capitals: a name paired with a known one is offered its capital** ("Lidia and
  zofia" → Zofia), the note saying so; **a name with no speech read as a heading is offered as a name only
  where the script shows it is a character's** (introduced in capitals in the action, or every word of it a
  name or a speaking character's), no longer because a parenthetical follows it (CREDITS, BEFORE FINAL CREDITS).
- **PDF (and text) import: a name of initials is a name** ("K.T.", "VOICE OVER P.A.", "NURSE V.O."), not
  a sentence's end that made it and its speech action; **and CUT TO / DISSOLVE TO without their colon, set at
  the right, are transitions**. 65 scripts of the 585-PDF test set read better for it (some 650 names and 170
  transitions; a sample of the changes read through).

## [1.75.0] - 2026-12-05

### Added
- **`-dualcontd` (settings file `DualContd`): what dual dialogue broken over pages has again under NAME
  (CONT'D).** `name`, the name only (the strict standard); `labels` (the default), also the labels the cues'
  extensions put over the columns ("(English)"); `parens`, also the opening parentheticals both sides had
  ("(voiceover)"). A stage direction one side had never comes back.
- **`-importnotes`: a PDF read with its readings in doubt as notes** (`pdfin.Options.ImportNotes`, off by
  default). Each is one Fountain note on the line, `[[import KIND/SCOPE: REASON — "READING" → "ALTERNATIVE" | …]]`
  (or `rows "…"` for rows in .lex form), that `fountain.Doubts` reads back and `fountain.ApplyDoubt` /
  `ApplyDoubts` take, each by itself (the replacement made, the note gone; `ErrStale` when the text changed
  since). `lex.Doubt.Group` groups like ones ("proper-noun/jews", "paren-case/dual-columns") for a program to
  offer together; a group is never taken implicitly. Kinds: `proper-noun`, `sentence-case`, `paren-case`,
  `labels`, `heading`, `two-speakers`, `opener-both`, `paren-open`, `page-join`, `name-variant`, `wrap-join`.
- **`-doubts`**: `list` lists a Fountain script's import notes by group, numbered; `-doubts 3,7:2` takes those
  and only those (`-dryrun` says what each would change).
- **Corrections match exactly**: `Text`, an element's whole text as written (`On = ["cue"]`, `Text = "FURHMANN"`),
  or `Word`, a word as written wherever it stands as a word (no letter or digit beside it, not in a note), whose
  `Result` and `Case` then rewrite that word only, each place, the rest of the line kept. The line's import
  notes come along (a reading with the word rewritten as the text is, so that it still applies; one this
  settles taken out). `fix.FromDoubt` makes an import note's choice such a rule for all like it, scoped by
  its kind: a name variant on the cues of that name (`Text`), a proper noun everywhere, a parenthetical's case on parentheticals and the
  speech they open (none for a choice that holds for its place only), kept as any correction is (the script's
  Fix-Up block) to apply again after a re-import.

### Changed
- **PDF read: small capitals are read as typed.** A small capital at a sentence's start, a speech's first word
  in two columns (whatever the other column starts with) and a parenthetical in small caps stay in the case
  the typist gave them ("(In German)"), as the print shows no other; with `-importnotes` a note offers the
  capital (`sentence-case`), or for a parenthetical the standard's lower case with names and "I" kept
  ("(In German)" → "(in German)", `paren-case`; the script's capitals second where most of its
  parentheticals show them). A parenthetical already in the standard's case has no note.
- **PDF read: a PDF on other paper than Letter reads as well as Letter.** The paper's size was taken from the
  page only, so a PDF that gives it once for all its pages (Lexington's own, on A5 or A4) was read as Letter:
  on A5 the columns of dual dialogue stood left of the page's middle and were not found, and the page's
  top and foot were off. Hope Talks printed on A5 with `-dualnames` and read back: 0.731 of its speeches
  found, now 0.993 (Letter and A4 0.994, as before). A page's foot is measured on its own paper (on a tall
  page names near the foot were taken for a footer). Headings and names too long for their line are read as one
  where all says they wrapped: the line full to the margin, the next word not fitting on it, the line under it
  short or plainly the rest ("… - TRADE FEDERATION" / "CRUISER", "… NAZI DOMINATED" / "POLAND - AFTERNOON"),
  no sentence of its own, no paragraph in capitals going on; where only some of that says so they stay
  apart, and with `-importnotes` a `wrap-join` note offers the join;
  an opening parenthetical that fills a narrow column's row stays the speech's opener; a column's
  parenthetical beside the other column's speech no longer ends the columns; a revision's mark beside a
  name ("JILLY   •") is no second name of dual dialogue.

- **PDF pages laid out about three times faster**: each speech's cuts and each text's wrap are worked out once
  per render instead of again for every row before it on the page (`Lines` on a 185-page feature: 2.4 s to
  0.7 s). The pages are the same.

- **`pdf.PDFWriter.Lines`: the script's lines page by page as the PDF prints them** (`layout.Line`, each with
  its `Row` on the page), for a program that draws pages or counts them itself: the PDF's own pagination, so
  that pages, breaks and what is on each agree with the PDF whatever the settings (`DualNames`, `SideParen`,
  `ParenMerge`, `DualContd`, the paper, the pagination), dual dialogue's name once, merged parentheticals
  and heads again over a page's rest among them. `layout.Lay` stays a script's lines without pages.
- **Elements on one line in dual dialogue's columns**: a parenthetical on its name's line, a speech after
  NAME:, as outside the columns (the dual format's `Join` when it has one, else the element's), the name
  printed once with the parenthetical both sides have on its line, and again so over a column's rest.

### Fixed
- **Fountain written reads back as itself**: the writer offers its force mark (`@`, `.`, `!`, `> `) on every
  cue, heading, action and transition and keeps those the reading needs, instead of guessing which do: a cue
  starting with a mark (".JIMMY", "!JIMMY") or reading as a transition or heading ("CUT TO:", "INT. HALL")
  keeps its `@`, a transition starting with a mark its `>`, action starting with `/*` its `!`. A line of
  dialogue that starts with a mark has it escaped with a backslash (`\#3`), which the reader takes back. A
  centred line or a transition keeps a `<` or `>` of its own text ("><THE END<").
- **A stray `/*` no longer swallows the rest of a script into a boneyard**: one that no `*/` closes is text,
  and the writer closes a boneyard its rows left open.
- **PDF read: a first page of talk is no title page** ("Title: FUHRMANN", "Contact: Yes."): a page with names
  over their speeches is the script's.
- **PDF read: a script of talk only** (short speeches back to back, no line of action) no longer has every name
  read as action ("!FUHRMANN"): where nearly every paragraph at the margin found stands under a name, that
  margin is the speech's, and the action's is where the headings stand left of it (else an inch further left).
- **Rows joined on one line break over pages** as their elements' rules say, instead of always going over
  whole: a speech on its name's line after a sentence, (MORE) under it and NAME (CONT'D) with the rest on its
  line; a long action with its transition at its end between its lines, the transition with the last; never
  within a heading, a name or a parenthetical. After a speech broken with (MORE), the name again takes the
  rest of the speech on its line when the format joins them. A joined element that does not fit on the
  line's rest no longer breaks within its first word; it starts a line of its own.
- **PDF read: a paragraph cut by a page break is joined** where its sentence clearly goes on (its last line
  full and without a sentence's end, the next page going on in lower case or after a comma or a word such as
  "the"), in action and in a speech without (MORE).
- **Dual dialogue taller than a page** starts where it stands when its head and a speech's first lines in
  each column fit, instead of going to the next page first; with less room it goes over whole, a scene
  heading with it. A column that has printed nothing gets no (MORE) and no NAME (CONT'D) before its name.
  The two (MORE)s stand on one line. A right-to-left row longer than the room is cut like any other.
- **PDF read: dual dialogue broken over pages reads back as one**: the page-top NAME (CONT'D) and the rows
  that repeat its head (labels, parentheticals) dropped, whatever was printed, the columns' rests joined to
  them, the (MORE)s gone; a row of labels over the columns, with the name once, reads back as the sides' cue
  extensions ("(English)") or each side's opening parenthetical.
- **Fountain: speeches read as written**: a line of dialogue starting with a backslash and a mark (`\#3`)
  is written with the backslash escaped (`\\#3`) and reads back as itself, a leading `\\` being one backslash
  as in Markdown. Within a speech, a line starting with `.` or `@` is dialogue (".22 calibre", "@noon"), as
  a heading and a cue need a blank line before them; the writer leaves those unescaped and puts a blank line
  before a cue or heading that follows a speech directly. A plain line after a lyric within a speech goes on
  with the speech instead of turning into action. An import note taken or a correction that makes a line under
  a speech a cue or a heading (a name read as a line of the speech) gets that blank line too
  (`fountain.Splice`; `fountain.SpliceLines` gives each edit's line count, in place of `SplicedLines`).

## [1.74.0] - 2026-12-04

### Added
- **Corrections: structure-aware batch editing, `-fix`.** A correction is an explicit rule that sets an
  imported script right: what lines it matches (their elements, a pattern in plain words with parts such as
  `<number>`, `<NAME>`, `<text>`, or a regular expression; an emphasis) and what it does to them, a small set
  of actions that combine in a fixed order (rewrite from the parts, remove emphasis, collapse spaces, split a
  parenthetical or a `NAME:` speech onto its own line, change case, set the element, put a cue above, join
  lines, paragraphs across a page break or words broken by hyphens; or drop). Presets for the common cases
  (`-corrections`: split glued cues, parentheticals off the cue's line, `NAME: speech`, join across blank
  lines, hyphens, spaces, remove emphasis or underlining, page numbers, (MORE)/(CONT'D), headings in
  capitals); one's own in the settings file (`[Corrections.name]`) or a file (`-fixes`); a script's own in
  its `/* Fix-Up */` block (`-fix script`; Accolade's old one-line rules read too). A Fountain script written
  as Fountain keeps every line they do not change byte for byte, and can be its own output; other formats
  are corrected as rows. `-dryrun` reports per correction what it matches and changes, with a diff, and
  writes nothing, over many inputs too. A correction can name the same-line format it undoes (`Inverts`).
  Underlining that is a format's (a Final Draft template's headings) is said to be the format's. Package
  `fix`: `Apply`, `CorrectText`, `Propose`, `Learn` (a correction from one line edited by hand);
  `fountain.Splice` writes changed rows into a text, leaving the rest. docs/corrections.md.

### Fixed
- **Dual dialogue under a block colour scheme with a marker:** the marker is drawn behind both columns, and
  behind the name and parenthetical printed once over them (with -dualnames), as for any other line.

### Changed
- **-dualnames: a lone opening parenthetical** under the shared name, on one side only, prints once in the
  middle under the name by default, like one both sides have (a scan rarely shows which side it stood
  over; a PDF read gives it to both sides). `-sideparen` / `SideParen` keeps it over its own column.

## [1.73.0] - 2026-12-03

### Added
- **PDF import: a narrated typescript** (Amélie's English script): the names in capitals at the speech's
  indent with a parenthetical on the name's line (as a French continuité dialoguée sets it), the action at
  the margin, the shots described in brackets there, and the narrator's paragraphs at the speech's indent in
  quotes with no name over them. Such a paragraph is the last voice-over's speech (VOICE OVER, VOICE OVER -
  NAME); one after a speech, a blank line between, goes on with it (a list, a quotation's next paragraph).
  A name with a parenthetical wrapped onto the next line, and a name at a page's foot with its speech on
  the next page, are names. A character's voice-over (VOICE OVER - NAME) speaks for the narrator in its
  own scene only; an unquoted paragraph there (a song's lyric in italics) is not the narrator's. Found
  only where many names stand over their speech 1" in and quoted paragraphs stand there without one.

- **Formats say more of how an element looks.** New fields of a format's element (`-presets`,
  `-describe`): `Caps` prints it in capitals whatever case the script has it in (a sitcom's
  action); `Spacing` puts its lines further apart (`2` double-spaced dialogue, `1.5`), between its
  lines and not after the last, in the PDF, DOCX and ODT; `Number`, on `scene`, prints each
  heading's number before it as a pattern makes it (`"%s/"`: `12/INT-CHAMBRE-JOUR`), numbering the
  headings without one in order. The script stays as it is: these are the format's, applied as it
  prints (`rules.Set.Arrange`).
- **Elements on the same line.** Any element can go on the line of the element before it instead
  of a line of its own: `Join = "after"` right after its text, after `Separator` (`PIERRE
  (baissant les yeux)`, `NAME: text`); `"indent"` at its own left margin on that line when the line
  ends before it (`NAME:` and the speech at a tab); `"right"` at the right of the line (a
  transition at the end of the action, across the blank line between them). Its next lines wrap at
  its own margins, and the pagination counts them so (the PDF lays it out piece by piece; DOCX and
  ODT as one paragraph with a tab stop and a hanging indent; HTML and LaTeX after a space). `To`
  names the element it continues (a parenthetical and dialogue the cue, a transition the action
  by default). A new element, `time`, takes a scene heading's time of day (after its last dash)
  onto the heading's line in its own style (`Join = "right"`: at the right; without margins of
  its own, the heading's). Dual dialogue keeps its lines apart, and a row with others on its line
  is not broken over two pages (a long `NAME: speech` gets no (MORE)). No preset joins anything but `continuite`'s parenthetical, so every other
  preset prints as before (checked on the examples and test scripts, `inverse` among them).
- **Television's layouts and the French continuité dialoguée as presets.** Final Draft 7's 102
  templates, read and grouped by what makes their pages differ (docs/formats.md), give `tv-drama`
  (acts on new pages, their headings centred and underlined), `sitcom` (dialogue double-spaced
  from 2.25", action in capitals, headings underlined), `animation` (the sitcom's dialogue, action
  as written, bold headings), `daytime` (a narrow column, parentheticals at the margin in
  capitals), `screenplay-uk` (transitions at the left margin, A4), `uk-drama` (one column from 3"
  in Times, the name above the speech, action in capitals) and `uk-serial` (all of it
  double-spaced on the right of the page). `continuite` follows Franck Haro's *Écrire un scénario
  pour le cinéma*: `12/INT-CHAMBRE DE JEAN-JOUR` underlined, the name and the speech centred, a
  stage direction in italics on the name's line, `MURIEL (off)`; French headings written so
  (`INT-…-JOUR`, numbered `12/` or not) are read as headings, with APRÈS-MIDI and AUBE as times.
  A preset can be Based on another one among Lexington's own, as a format file of one's own could.
- **A Final Draft script keeps its look as its format, not as markup.** An .fdr, .fdt or .fdx
  whose element definitions underline, embolden or capitalise a whole element type (underlined
  transitions and headings, capitals for action, a sitcom's double-spaced dialogue) no longer
  wraps every such line in `_…_` or `**…**`: the script stays plain Fountain, only what differs
  from its element's own look stays in the text, and the definitions become a format of one's
  own, "From CSI.fdr" (`fdr.ParseFormat`, `fdx.ParseFormat`, `fdx.FormatOf`: margins, alignment,
  font, size, bold, italics, underlining, capitals, line spacing; an act's centred heading as the
  centre element), with the preset nearest to it (`rules.NearestPreset`, `Preset.Nearest`).
  Without `-e` the script prints by it; `-saveformat FILE` writes it as a format file to keep
  (`-formats`). Back the other way, `-to fdr` and `-to fdx` write a format's look into the element
  definitions (`FDRWriter.Elements`, `FDXWriter.Elements`, `fdx.SettingsOf`); the screenplay's
  format writes Final Draft's own as before. The reader reads Final Draft 7's element definitions
  (`fdr.File.Styles`, docs/fdr-format.md). Changed: an act break read from FDX or .fdr is written as
  typed with its look in the format (`> act two <`, not `> _**ACT TWO**_ <`), and gets `===` only
  when its type starts a new page.
### Changed
- **PDF import: one note per colour.** A coloured scene's heading gets one note that is both its
  colour and its tag: the plain name when colour notes know it (`[[Blue]]`), otherwise the colour
  itself (`[[#943634]]`). Before, it got both a name and the code (`[[Dark Red]] [[#943634]]`).

### Fixed
- **PDF import: a long script read in seconds again.** Every glyph re-read its font's widths
  from the file, and every font change re-read its character map, so Hope Talks took over a minute
  (and the web version froze). Each font is now read once per document: 6 seconds, same result.
- **PDF import: a short speech and its translation printed with the name once** (`-dualnames`) read
  back as dual dialogue. Two columns were read only where the script has four rows of them or more, one
  under another, so a speech of a line or two each, the only pair in its script, came back as one
  speech of both languages. A row of two columns the script's columns aren't learnt from is read so
  where it shows it itself: right under a name standing over the gap between them (and the
  parentheticals under it, no blank line between), its left column in from the action's margin and its
  words left of where the script's speeches start, its right one words, and every row of the speech
  parting at the same place; not a shot and its scene number, two short lines of action, a name and a
  page number, or a speech's line with a wide gap (Tintin's "You don't understand.   I've run out,"). A label over the right column, as
  far in as it stands, is the right side's parenthetical (before, it made the name action).
- **PDF import: an opening parenthetical both sides have, printed once** (`-dualnames`, at the
  Parenthetical indent above both columns) came back on the first side only where the script has no
  other parenthetical to show where its parentheticals stand. It goes to both sides there too when it
  stands as deep as a parenthetical does and well in from the left column's own.
- **PDF import: a column of names on the edge of the names' window.** Where nearly all of a script's
  names stand in one column within a tenth of an inch of 1.8" in (a typescript's), a scan's jitter took
  some of them just out of the window, and they were read as action; the script's own columns are learnt
  then too (the-newsroom-101, its pages put level: 872 speeches, against 844 before and 735 without this).
- **PDF import: an OCR'd heading numbered with a word.** Tesseract misreads an underlined "Scene 54 -"
  as "Scene. 54 -", "Scens 105", "Scene 58 ~", "Scene B2" or "Scene 30 int."; on an OCR line these are
  headings, their number's misread digits put right, a scene's own letter kept (12B) (Amélie with
  `-ocr redo`: 113 scenes of 128 → 128).
- **PDF import: a scan's pages level with each other.** A typescript copied on both sides of the sheet
  stands further left on its even pages (Amélie, 0.4"); measured against one margin, one set of pages had
  its action where the other has its speech. A page laid crooked on the copier stands up to 0.3" off the
  rest. The two sides are put level by the shift that lays one side's indents over the other's, then each
  page that fits all the pages' indents far better moved so; a page of centred lines (a title page) stays.
  On the 194 scans with a text layer, dialogue lines went from 122,663 to 128,602; speeches in jfk
  300 → 790, quiz-show 614 → 1342, nixon 562 → 1368, touch-of-evil 445 → 891, the-sopranos-101 169 → 610,
  the-office-101 0 → 330. The born-digital set is unchanged.
- **PDF import: a blank line between a speech and the action under it** where the script sets none: as
  Fountain, the speech went on into the action. A list's items with the dash glued to the word
  ("-Polishing the brass") keep their lines, measured as any line is after a line that is no item.

## [1.72.1] - 2026-12-03

### Fixed
- **`DualNames` and `ParenMerge` in lexington.toml took no effect.** Layering the settings (your
  lexington.toml over the defaults, a program's settings over yours) dropped them, so only the
  `-dualnames` and `-parenmerge` flags worked. A test now sets every setting in a layer and checks
  that it comes through, so a new setting can't be dropped the same way.

## [1.72.0] - 2026-12-03

### Added
- **PDF import: a speech and its translation side by side.** One name centred over two columns (the
  speech on the left, the same speech in another language on the right, as Hope Talks prints its
  Esperanto with the English beside it) is read as dual dialogue with the name on both sides:
  `BIZIMA` + `(IN ESPERANTO)` + the speech, then `BIZIMA ^` + `(IN ESPERANTO)` + the translation. A
  parenthetical under the name goes on the side it sits over: on both when it spans both columns
  (centred, as Hope Talks prints "(IN ESPERANTO)", or at the Parenthetical indent, as `-dualnames`
  prints one both sides have), on one side when it stands over that column (at the margin, however
  long); one that opens a speech inline stays with its column; the left column may start lines higher or stand
  centred in its half, and a blank line between rows of both columns is a new paragraph. A
  parenthetical across both columns in the middle goes to the first side, or to both with
  `-parenmerge speaker` or `always`. Two columns are read so only where the script has them, their
  right column starting at one place in rows of more than one line, and not in a scanned page's text
  layer: a justified line's wide gap or an OCR layer's gutter is none.
- **PDF: a speech and its translation with the name once** (`-dualnames`, `DualNames` in
  lexington.toml): dual dialogue whose two sides have the same name prints the name once, where a speech's
  name stands (the format's Character rule, so a format of one's own is kept), with the extensions
  both have; an extension or opening parenthetical only one side has
  goes above its column, one both have prints once under the name at the
  Parenthetical indent. A side whose cue has `(SUBTITLE)`
  or `(TRANSLATION)` prints without its name. A PDF printed so reads back as it was.
- **Dual dialogue: one parenthetical across both columns** (`-parenmerge never|speaker|always`,
  `ParenMerge` in lexington.toml; never by default): a parenthetical both sides have at the same place
  in the middle (the sides having as many paragraphs) prints once at the Parenthetical indent, the
  columns going on level after it; `speaker` only where both sides have the same name. Reading a PDF,
  such a parenthetical across both columns goes to both sides with the same setting. A name over two
  columns is read so where a speech's name stands, or centred (as Hope Talks prints it).
- **Counts: a speech and its translation are one speech.** Dual dialogue whose two sides have the same
  name counts once in the reports (speeches and words), and a side whose cue has `(SUBTITLE)` or
  `(TRANSLATION)` counts as none (`lex.OwnSpeech`, for other programs' counts and table reads).
- **PDF import: coloured text is read as colour.** The PDF reader reads the colour text is filled
  with (`rg`, `g`, `k`, and `cs` with `sc`/`scn`, as Word on a Mac writes it). Text in a colour without
  a revision's mark in the margin is imported as that colour and nothing more: a scene whose coloured
  text is in one colour gets it on its heading, as a note with the colour (`[[#0000ff]]`) after a note
  naming it as a tag (`[[Blue]]`, the nearest plain colour name, or the colour itself when none is
  near), which the writer can rename to what it means; a line or words in another colour tag their
  element. Black and grays give nothing, nor does a colour most of the script is in (its default), nor
  the many shades of an OCR layer's text. Coloured text with a revision's mark is a revision: where its page's
  header names no set, the colour names it (pink text marked in the margin is the Pink set). Hope
  Talks' scenes come in blue, green and dark red by storyline: 68 of its 74 headings get their colour.
- **PDF import: small capitals are read in lower case.** A word processor's small caps (Word's: the
  lower-case letters drawn as capitals about four fifths of the size) came out all in capitals; a font
  whose words start with a full-size capital followed by smaller ones has those read back in lower case,
  so action and translations set in small caps keep their case. Parentheticals stay in capitals, as
  they are shown.
- **PDF import: a screenplay printed as a book** (a published screenplay, Fitzgerald's Three Comrades as
  a paperback has it): the names at the margin in the book's own type and case, with their
  parenthetical on the line, the speech under them at the margin, the directions further in, the shots
  in capitals there and numbered in the margin, transitions at the right, notes at a page's foot after
  a star. The names come out in capitals (`The Doctor (very sadly)` is `THE DOCTOR` and `(very
  sadly)`), a parenthetical at the directions' indent in a speech is its parenthetical, the shots are
  scene headings with their numbers (`A GERMAN FLAG #1#`), the notes Fountain notes; a scan's left and
  right pages are put level and its gutter's specks taken off. On small pages (a book's) only a page's
  first and last line can be a running header.
- **PDF import: revision marks other than stars.** A glyph a script sets in the right margin beside its
  changed lines (`+`, `#`, `•`, …) marks them revised as `*` does, where it stands at one place on three
  lines or more and is rarer in the text: once or twice it is a stray mark (a coloured line beside it
  keeps its colour), as are letters, digits, punctuation and a scan's specks (on scanned pages only `*`
  counts, as before).
- **PDF import: `-ocr redo`** reads a scan's own text layer again with OCR, in its place: a poor OCR's
  layer, made with the scan, whose lines come in pieces at two heights and specks in the gutter (the
  Internet Archive's Three Comrades). `auto` still reads only the pages without a text layer.
- **PDF import: AES-256 encryption** (`/V 5`, revisions 5 and 6, as Acrobat X and later write it) is
  read when the PDF opens without a password; it was refused as "256-bit encryption key".

### Fixed
- **PDF import: a scan's line printed at two heights is one line.** A skewed or curved scan's text layer
  prints the words of a line on two baselines a few hundredths of an inch apart, and the line was read
  as two; the pieces are joined (on a scanned page, once its furniture is gone, where one goes on where
  the other ends), a heading's scene number staying at its end.
- **PDF import: a heading and its scene number at the right are no dual dialogue** ("INT. PASSAGE NEAR AIR
  LOCK" … "169-B", "REVISED - ALIEN" … "13-A" in alien's scan were read as two names side by side).
- **PDF import: a line in two colours gets its tags in one order** (`[[Blue]] [[Green]]`), not in the
  order a map happened to give them: Hope Talks read back differently now and then.
- **PDF import: tesseract reads with one thread** (`OMP_THREAD_LIMIT=1`, unless it is set): its OpenMP
  threads wait for each other spinning, and on a busy machine a scanned page took a hundred seconds
  where one thread takes four.
- **PDF import: a word processor's layout of names and parentheticals** (Hope Talks, Word on a Mac):
  a parenthetical under the name at the left margin, over more than one line or more than one of them
  ("(To Amos)(no caption)"); a short note there without brackets ("No caption.", read as its
  parenthetical); a short speech centred under its name, in capitals too ("JAMIE!!!"); a long name
  centred further left ("ZAMENHOF (voice-over)(con't)"); "(con't)" taken as "(CONT'D)"; where a script
  sets its names bold and centred, a name so set in other case ("Dr. Javal"); a name at a page's foot
  with its speech on the next page. A speech that opens with its parenthetical inline ("(IN GERMAN)
  Imagine, sir") is speech, not a parenthetical. Hope Talks reads 1,079 speeches where it read 737,
  with 3 names left without a speech (92 before).
- **PDF import: "(more)" in lower case** at the foot of a page, or an OCR layer's "(MORE )", is left
  out, as "(MORE)" is.
- **PDF import: a scan's stray marks.** An OCR layer reads an apostrophe set a little above its line
  ("I m", "didn t") as "1", "I" or "1 1", and specks at the paper's edge as "0" or "l~~"; they were
  left in as page numbers, scene numbers or names, and split paragraphs. They are left out. A scene
  number whose twin stands in its heading's row ("3 ROCKY'S CORNER" / "3") numbers the heading.
  Page-number lines left in the 193 scans of the collection fell from 8,158 to 3,831.
- **PDF import: names and parentheticals where a layout puts them.** A parenthetical in capitals as
  deep as the names ("(DREAMY)") was read as a name; it is a parenthetical, after a blank line in the
  speech too. A name at the margin with its extension ("HICCUP (CONT'D)"), or over a parenthetical, is
  a name. The line after a parenthetical closed on its line is speech, also where the speech stands as
  deep as parentheticals usually do (1.3" in, as in Chernobyl).
- **PDF import: double-spaced speech** (a sitcom's, its action single-spaced) was read a line at a
  time, every line after the first as action; a speech's lines join at its own spacing. With its own
  columns learnt, The Simpsons' "Bart vs. Australia" reads 285 lines of dialogue, where it read none.
- **PDF import: a script's own columns.** Speeches, parentheticals and names were read by fixed
  windows from the action's margin, so a script that sets them elsewhere lost all its dialogue to
  action: the speech 0.5" in (Jurassic Park, Back to the Future), the names 1.3" in (The Simpsons),
  the parentheticals deeper than the names (The Other Side of the Wind), the names in the speech's own
  column (Once Upon a Time in America). Where the usual windows read fewer than three in ten of a
  script's names over their speeches, its columns are learnt from those names and speeches, and read as
  the usual ones. The four films read 757 to 1,040 lines of dialogue, where they read 88 or none, and
  sixteen scans with a text layer gain theirs; scripts in the usual columns read as before.
- **PDF import: a revision's star among the words is a mark.** Where a PDF placed it short of the right
  margin ("floor. * She opens the door"), it was left in the text; it is taken as the line's revision
  mark. Stars around words ("** INTERCUT **", "* sigh *") and a star starting a paragraph (a bullet)
  stay.
- **PDF import: numbers read as what they are.** A character whose name is a number ("22") is a name
  over its speech; an animated show's element numbers in the right margin ("RICK   3A") are left out,
  not read as a second name of dual dialogue; an OCR layer's scene numbers set a little above or below
  their heading go with it; a page number drawn twice on its line ("3. 3.") is left out.
- **PDF import: scripts that are mostly talk keep their dialogue.** The action's margin was the leftmost
  indent with a seventh of the lines; in a talky script (eight of 369 in the collection, Sorkin's and
  Apatow's among them) the action is less than that, the dialogue's indent was taken for the margin, and
  every speech was read as action. Where the scene headings stand further left, with lines enough there,
  that is the margin.
- **PDF import: page numbers, running headers and CONTINUED left out where they stood a little further
  in.** A page number at up to 1.25" from the top or bottom (1.5" in the far corner), not at the margin;
  a running header of 24 characters or more within 1.25" of the edge; and "56 CONTINUED: (2) 56" with its
  scene numbers in the same run (letter-prefixed too: "AA39"). Silence of the Lambs, Prometheus, Saving
  Private Ryan and The Godfather kept a page number on every page.
- **PDF import: CID fonts' widths are read.** A Type0 font with Identity codes (Final Draft's
  CourierFinalDraft saved as CID TrueType, for one) had every glyph of a string placed where it began:
  lines indented with spaces stood at the margin and text drawn twice was read twice. Their widths come
  from the font's /W now. Malcolm & Marie read with no dialogue; it reads 653 lines of it.
- **PDF import: a header with a space before its line end** (`%PDF-1.2 \r`, as Acrobat PDFWriter for
  the Mac wrote it) is a PDF's: four scripts of the collection were refused as "not a PDF file".
- **PDF import: text read where it is printed.** Measured on 369 born-digital screenplay PDFs (and 193
  scans with a text layer), faults in where the reader placed text took whole scripts' dialogue for action
  and their names for scene headings, put words out of order, or read lines twice:
  - a standard font (Courier, Helvetica, Times) that lists no widths had every glyph of a string placed
    where the string began, so a line indented with spaces (Ghostscript's and old Windows drivers'
    typescripts) stood at the margin; the reader now knows those fonts' widths, and a line starts at its
    first glyph that is not a space;
  - word spacing (`Tw`), which some PDF makers justify or indent with, was ignored ("IN: FADE");
  - text shown twice over itself (a word processor's bold, a page drawn twice) was read twice ("(MORE)
    (MORE)", every line of a script doubled); it is read once;
  - a page turned upside down (`/Rotate 180`, as some scans are, with their OCR text) is read the way it
    is shown, not back to front.

  With text where it stands, two layouts read right: a parenthetical's last line indented as far as the
  names, and names in capitals 1.75–1.8" in from the action's margin (as found to a tenth of an inch;
  not a parenthetical's words in capitals going on there).
- **PDF: a styled transition right-aligned as one line.** An underlined, bold or italic transition
  (`> _FADE IN:_`, as Final Draft templates have it) broke after its first word, the rest at the left
  margin: gofpdf's Write wraps a line that fills the room exactly, a cell margin short on each side.
  Styled centred and right-aligned lines are now laid out as plain ones are: one line ending (or
  centred) where a plain one does, and when too long, wrapped where the pagination counts the breaks,
  each line aligned. A styled centred line (a `_**TITLE**_` on the title page too) was also a cell
  margin right of a plain one. The parser keeps no space after a forced transition's `>`, styled or not.

## [1.71.1] - 2026-12-02

### Changed
- **Final Draft 5–7: a script's own revision sets written.** The .fdr's revision table (rVIS) holds the
  script's sets, as `-revisions` gives them (their names as Final Draft names them, "Blue Rev. 12/03/26",
  their marks, their paper's tint made strong as the colour Final Draft shows their text in), the blank template's "Third Revision", ... after
  them up to its four, and the set shown (Final Draft 7 shows one at a time) the latest the script is in; before,
  it was always the template's four. The reader reads a set's colour and its
  mark whole.

## [1.71.0] - 2026-12-02

### Added
- **Many files at once, for archives.** `-i` takes a folder (its files; `-r` its subfolders too,
  mirrored), a glob in quotes (`'old/*.fdr'`, `'old/**/*.fdr'` for any depth), or is given more than
  once; plain `IN... OUT` takes several inputs as well. `-o` is a folder (made if missing; each output
  named as its input with `-to`'s extension) or a pattern of ImageMagick's escapes (`%d` the input's
  folder, `%t` its name without extension, `%e` its extension, `%f` its name, `%%`): `-o '%d/%t.fdx'`
  writes beside the inputs. Every file Lexington reads (by its extension, else its content) is converted
  with the same options, the rest skipped; an existing output is kept unless `-force` (`-f`); two inputs
  onto one name in a folder keep their extension in it (`Film.fdr.fountain`, `Film.fdt.fountain`), with a
  pattern both fail, neither written; one file's failure stops no other. A summary on standard
  error lists each file (with a Final Draft 5–7 file's codepage) and the counts; the exit code is 1 when
  any failed. `fdr.File` tells the codepage its text was read in (`Encoding`, `EncodingGuessed`).
- **Final Draft 5–7's files written: `-to fdr`.** A script as Final Draft 7 saves one: each paragraph's
  element (the script's own types as new element types), bold, italics, underlining and capitals in any
  combination, script notes where they were, scene numbers, revisions (`-revisions`), the title page,
  around the settings of Final Draft 7's blank screenplay (`fdr/skeleton.go`), the text in Windows-1252.
  Dual dialogue is written as Final Draft 7 keeps it: the two speeches, and where they start in a list
  after the sNTE table; page breaks, header and footer are left out. Every file saved in Final Draft 7 that was tried reads back the
  same after Lexington writes it again; whether Final Draft 7 opens Lexington's is being tried.
- **Final Draft 5–7: scene numbers, dual dialogue, revisions and combined styles read.** The scene
  numbers are a list before the element types; dual dialogue a list of where each starts (its first
  speech's Character, each pair before it counted as three characters) after the sNTE table, which three
  of Final Draft's own templates have too; a run's
  revision set is a field of its style; and a packed number in a record is the number before it again,
  not a zero, which read a run both bold and italic as bold only.
- **Final Draft's own element types kept from file to file.** A paragraph of a type Fountain has no
  element for (Shot, New Act, End of Act, Cast List, ...) is still action, but keeps its type
  (`lex.Line.Element`), and the FDX and .fdr writers write it back as that type: an .fdr or FDX read and
  written again keeps its Shots and acts.
- **Final Draft 5–7's locked pages read:** `fdr.ParseLockedPages`, as `fdx.ParseLockedPages` reads an
  FDX's (where each page starts, after the rVIS table). The header and footer, their fields and options
  are described in `docs/fdr-format.md`, not read.
- **Final Draft 5–7's own files read: `.fdr` scripts and `.fdt` templates.** The binary format Final Draft
  saved before FDX (and today's Final Draft no longer saves), is read (by its extension or its first bytes)
  into every format Lexington writes, to salvage old scripts without Final Draft: each paragraph as its
  element (the template's own elements by their names, Lyrics as lyrics), bold, italics, underlining and
  capitals, script notes where they were, the title page; the text in Mac Roman or Windows-1252, as the
  script's settings say (else as its quotes, dashes and accented letters suggest).
  Package `fdr`, which makes Final Draft's FDX of a file and reads it as package `fdx` does. The format, as
  worked out from the 114 files Final Draft 7 shipped (none in the repository; the tests build their own),
  and what is not known of it (locked pages, the header and footer) are in
  `docs/fdr-format.md`.
- **Revision colour orders** (Joop: "a recommended way and derivative ways that make sense";
  `docs/revision-colours.md` has the sources): the WGA's, recommended and the default, and `tan` (…
  Cherry, Tan, Second Blue: Scriptation, Celtx), `finaldraft` (… Tan, 2nd White, 2nd Blue: the sets
  Final Draft writes), `double` (… Tan, Double White: Filmustage), `ivory` (… Tan, Ivory, Double White:
  Wikipedia) and `bbc` (Pink before Blue: BBC Writers' Room). `-revisionorder`, `cli.Options.RevisionOrder`
  and the settings file's `RevisionOrder` choose one; `-nextrevision` writes the name of the set after
  the input's latest (Benjamin Button, after Tan: Second Blue; with `finaldraft` 2nd White);
  `pdfin.Options.RevisionOrder` names a PDF's unnamed marks (`bbc`: Pink). In Go: `lex.RevisionSequences`,
  `lex.RevisionSequenceOf`, `.Name`, `.Index`, `.After`. `lex.RevisionName` stays the WGA's.
- **Revision orders of one's own in the settings file**, configured as element sets are: `[RevisionOrders.name]`
  with `Name`, `Description`, `Colours` (the first round, White first), `Next` (Second, 2nd or Double) and
  `WhiteAgain`; the built-in orders are known without being written, one of one's own named as one takes its
  place (a production's own `bbc`). `RevisionOrder = "studio"` or `-revisionorder studio` picks it;
  `-revisionorders` lists them. `[RevisionColours]` gives a colour's paper and ink (`Puce = "#CC8899"`, or
  `{ Paper = …, Ink = … }`), which the PDF's tint and the FDX's PageColor take (`lex.Revisions.Colours`,
  `Revisions.Paper`, `.Ink`). An order with no colours, a colour twice in its round or an unknown `Next` is an
  error naming its key. In Go: `rules.TOMLConf.RevisionSequence`, `RevisionSequences`, `RevisionOrderNames`,
  `RevisionShades`, `RevisionOrderFields`, `RevisionColourFields`, the item kind `ItemRevisionOrder`;
  `lex.RevisionSequenceIn`, `RevisionSequence.Check`; `pdfin.Options.RevisionOrders` (`TestRevisionOrders`,
  `TestRevisionOrderOfOnesOwn`).
- **The names of one set read as one** (`lex.RevisionKey`): 2nd, Second and Double; 3rd, Third and
  Triple; Grey is Gray, Golden Rod and Gold are Goldenrod, Red is Cherry (`lex.RevisionColor` too), in
  PDF headers, title page lists and FDX names; `lex.RevisionIndex` knows "2nd Blue" as Second Blue
  (`TestRevisionSequences`, `TestNextRevision`).
- **`-revisions`** prints the input's revisions: an FDX's sets and marks, a PDF's as read below; the PDF
  gets the marks and the changed pages' headers, the FDX its `<Revisions>` and RevisionIDs
  (`cli.Options.Revisions` takes the input's sets when it has none of its own).
- **`pdfin.ReadRevisions`**: a PDF's screenplay with its revision sets, oldest first, as
  `fdx.ParseRevisions` gives an FDX's.
- **Revision colours beyond the WGA's nine** (`lex.OtherRevisionColors`): Tan (Final Draft's paper),
  Ivory, Gray, Lavender, Orange, Peach, Canary, Beige, Lilac, Mint and Rose are colours to `lex.RevisionColor` ("2nd
  White" and "Double White" White, "Tan Revisions" Tan), with their paper and ink; `RevisionName`'s
  order stays the WGA's.

### Fixed
- **A PDF's revision marks name their real set** (Joop: "support properly"), not Blue for all: a changed
  page's header names it ("Tan Rev. 11/2/06", "SHOW - 2nd Yellow Revisions - 02/09/15", "2nd Blue Pages
  11.17.19", "(YELLOW Revisions) 3-24-03", "- YELLOW - 03/30/16", "(FULL BLUE)") and leaves the text; a
  page without one takes the latest set on the title page's list; Blue only when the PDF names none.
  The title page's list of sets ("Blue Revisions - 10/31/06", "Pink Pages 3/21/03", "Full Pink -
  01/08/15", "Production Draft (White) 3/19/03") is the script's sets, in order of date, and comes in
  under the title page key `Revisions`, no longer as Contact and Draft date. Names are kept as the
  script gives them (2nd Blue, Goldenrod for GOLDENROD). Benjamin Button: its marked lines are Tan
  (its list White to Tan); Billions 101: sets Blue to 2nd Yellow, the marks 2nd Yellow, the list out of
  the author's line; Cobra Kai 310: Green, Goldenrod, 2nd White and 2nd Blue from the headers, which
  leave the text; 21 Jump Street: Pink, and thirteen A-pages' headers out of the action, two speeches
  joined again over them; Atlanta 102: Yellow; Arrested Development 101: White to Goldenrod
  (`TestRevisionSets`, `TestRevisionHeaders`, `TestRevisionOrder`).
- **A speech that goes on over a page after `NAME (CONT'D)` and a blank line** stays one speech; its
  rest no longer comes in as action (Billions 101, once its page header no longer stood between;
  `TestContdThenBlankLine`).

## [1.70.0] - 2026-12-02

### Added
- **A PDF without a text layer is read with OCR by itself** (Joop: "Lexington should automatically try
  using its built-in OCR"): tesseract if it is installed, else Lexington's own (`ocrwasm`), saying `no text
  layer: reading with OCR…` on stderr. `-ocr=off` leaves such pages unread, the error as before
  (`TestScannedPDFReadWithOCR`). `ocrwasm` is now a package of Lexington's module, not a module of its own:
  a program that required `github.com/LaPingvino/lexington/ocrwasm` drops that requirement (`go mod edit
  -droprequire`) when it takes this Lexington, or Go finds the package twice.
- **`pdfin.Options.Extensions`**: a cue's extensions in the script's language (the command line passes its
  `-scenein` language's); English's are known anyway.
- **`pdfin.ResolutionOCR`**: an OCR told a scan's resolution (`HOCRAt`); pdfin's `Tesseract` (`--dpi`)
  and `ocrwasm.OCR` (a pHYs chunk in the PNG) are.

### Fixed
- **Final Draft's page furniture no longer comes in as script** (Joop's Benjamin Button PDF, 2026-12-02):
  a page-top `CONTINUED: (2)` between scene numbers (`56 CONTINUED: (2) 56`, also `137A CONTINUED:`) and a
  page-bottom `(CONTINUED)` are dropped like (MORE) and (CONT'D), so a speech split over a page joins up
  again (Benjamin Button: 35 such scene headings → 0); a page-number range in the corner (`70A-71.`) is no
  transition; a name's `(CONT'D)` wrapped onto the line below is dropped (`TestFinalDraftPageBreaks`).
- **Revision asterisks in the right margin leave the text**: the line they mark is marked revised
  (`Line.Revision`, as "Blue" for now: the PDF does not say which set), which FDX and PDF show with
  `-revisions` (Benjamin Button: 31 lines → 0; 22 Jump Street 1,550; Adaptation 1,325).
- **Scene headings with Final Draft's numbering**: a heading with a lettered scene number (`#78A#`) is no
  longer taken for dual dialogue; a number glued to its heading without a full stop (`104A EXT. …`) is
  split off; omitted scenes come out as `OMIT #46-47A#`; a heading wrapped after `,` or ` -` is joined
  with its second line.
- **OCR loses no scene numbers in the margins** (the tester's PDF import report, 2026-11-30): the OCR is
  told the scan's resolution, which Tesseract otherwise guessed too high, taking a lone number for a
  speck; and a number Tesseract puts in one line with the next one, a page apart, is a line of its own,
  so it goes with its heading (`TestOCRPageOfTheTester`).
- **A cue's extension read wrongly by OCR is put right** — `(V.0O.)` and `(V.0.)` are `(V.O.)` — to one of
  the language's extensions or English's (V.O., O.S., O.C., CONT'D), its digits read as the letters they look
  like and a letter read twice as one (`(MOS)` stays itself); a printed one stays as printed. A parenthetical
  on a cue's line, at the names' indent, is its extension, whatever it says and in capitals or not (`MIRA (on
  phone)`), not a parenthetical of its own (`TestSnapExtension`, `TestCueLineParenthetical`).
- **Lines broken on purpose keep their breaks** in both imports, as a paragraph's lines of their own
  (`action:` / `action:`, as Fountain's lines without a blank line between): a list's next item (`- `,
  `* `, `• `, `1.` after an item of the same kind), and a line of action or speech that ends well before
  where the paragraphs' wrapped lines at its indent end (the middle of those ends: four tenths of the width
  to spare, and room for the next line's first word) (`TestKeptBreaks`). A break where the next word would
  not have fitted reads as a wrap still. Measured on 45 scripts' PDFs: lyrics, lists, title lines and terse
  action (Alien) keep their lines, the speeches' wraps stay joined. The format matrix: PDF's line breaks
  degrade, no longer lost (41% → 45%).

## [1.69.0] - 2026-11-30

### Added
- **`-mode full`** (`writer.Full`): roundtrip, and Accolade's end blocks (`/* Notes`, `/* Source`,
  `/* Characters`, …, the language line) as notes too, so that a whole Accolade script goes through Final
  Draft, Fade In, OSF, Trelby or Celtx and comes back as it was (`TestRoundTripFull`).
- **A language's word for the narrator, `Narrator`** (`Language.NarratorWord`, NARRATOR for none):
  `कथावाचक` in Hindi (Devanagari), `VERTELLER`, `ERZÄHLER`, `NARRATEUR`, `الراوي`, `旁白` and the others; what
  Accolade's table read labels its narration.
- **A stand-in for render.celtx.com: `serve --celtx-render [addr]`.** Celtx 2.9 printed by sending the
  script to a server that is gone. Lexington answers as it did, at `127.0.0.1:7290` by default (plain http,
  this computer only): `POST /as/pdf` the PDF of the script's HTML, `POST /as/html` the PDF's pages in HTML
  for the print preview (a `div.page` each right under `body`, in CSS 2.1 for Celtx's Gecko 1.9, the
  script's cursor kept in its place); a failure is no 2xx, with a short text. `--celtx-render` alone does
  the same, for Accolade. Set Celtx's `celtx.server.render.selection` to the address (README, "Celtx
  Desktop export"). For programs: `cli.RenderCeltx`, `cli.CeltxRenderHandler`.
- **A Celtx script's HTML alone as input**, read by its content or with `-from celtx` (a file or `-i -`),
  and a zip of `script*.html` with no `project.rdf`. Its kind is its head's `CX.script.format`
  (`columns` the AV script, `-e av`). For programs: `celtx.Open`, `ReadScriptHTML`, `IsScriptHTML`,
  `Project.Meta`, `Project.ReadCursor`.
- **Celtx's `CX.*` metas as defaults**: the page size, scene numbering, (MORE)/(CONT'D) and their texts,
  the scenes' CONTINUEDs and leaving out the title page, unless the options say otherwise; the rest are
  listed in the README as not supported. New options for them: `-scenenumbers left|right|both|none`
  (the PDF's scene numbers on one side, both or neither; the scenes numbered), `-more` and `-contd` (what
  a broken speech gets), `-notitlepage`.
- **`-status-file PATH`**: removed at the start, written with why the run failed; for a caller that
  cannot see the exit code.

- **An AV script preset, `-e av`.** The two-column audio-visual script of commercials, documentaries and
  corporate video: each shot (an action) in the VIDEO column on the left and its sound (the speeches after
  it: VO, SFX, MUSIC, a character) in the AUDIO column on the right, on the same row, the row kept on one
  page; segment headings (scene headings) across the page, VIDEO and AUDIO over the columns of each page.
  Side by side in the PDF (a new switch, `[Elements.sidebyside]`, that a set of one's own can turn on
  too); the other formats print a shot and its sound one after the other. A row taller than a page prints
  one after the other as well. Sample: `examples/av.fountain`.
- **Celtx's other kinds of documents, read as themselves.** A Celtx project's stage play, audio play, AV
  script and comic were read as a screenplay, and a novel (text documents only) did not read at all. Each
  is now read in Lexington's own terms and laid out as its preset when no `-e` is given: a stage play as
  `stageplay` (acts as sections), an audio play as `radio` (sound, music and voice cues as action), a comic
  as `comic` (`PAGE n` headings with a page break before each, `Panel n.` action, captions as a CAPTION
  speech), an AV script as `av` (shots as typed, beside their sound). A text document reads as
  prose: chapters as sections with their index cards as synopses, paragraphs as action. `-scripts` lists
  the text documents after the scripts, with each document's kind and preset; `-script` picks any. For
  programs: `celtx.Script.Kind`, `.Format` and `.KindName`, `Project.Texts` and `Documents`, and
  `Project.Markdown`, a text document as Markdown to carry as a story's text (what Accolade would need to
  take one as its adaptation source is in the README). A stage play is written back as Celtx's
  (`TheatreDocument`, act breaks) when the script is laid out as `stageplay` or `stageplay-uk`
  (`CeltxWriter.Kind`, `celtx.KindFor`); the other kinds are read only.

### Changed
- **A fade-in opens at the left margin.** `फ़ेड इन`, `淡入`, `F・I`, `F.I.`, `פייד אין`, `ИЗ ЗАТЕМНЕНИЯ` and
  `ظهور تدريجي` are no longer transitions: they read as action, as Fountain reads `FADE IN:`, at the left as Final
  Draft and the style guides set it (they printed on the right). The fade outs and the cuts stay transitions;
  `>` still forces one.
- **A combining mark Courier Badi lacks comes from the computer's fonts** (a Bengali u, Tamil's virama, a Thai
  vowel above): it printed as the font's box, a cell wide. It takes no cell, on the letter before.
- **`-o` is written whole or not at all**: into a folder of its own beside the file, then moved in its
  place; a failure leaves the old file as it was (a bundle, a `.fadein` and an output that is the input
  are rewritten in place, as before).
- **The settings file is also looked for in `$XDG_CONFIG_HOME/lexington/`** and the computer's folder of
  settings, after the working folder; with none, nothing is said (it was an error message on every run).
- **The help names the program as it was started**: `accolade --help` says `accolade`.
### Fixed
- **Celtx:** a template (its catalogue naming Celtx's own labels) says it holds no document, instead of
  an XML error; a scene's index card of several paragraphs is several synopses, as a blank line would end
  one in Fountain.
- **Round trips through the other programs' formats** (a tester's report; its script is
  testdata/input/roundtrip.fountain, which each format now reads back row for row as Fountain does,
  `TestRoundTripScript`):
  - **Final Draft:** the Draft date came back as a Contact line; it is right-aligned on the title page now,
    as Final Draft has it, and read back as the Draft date.
  - **The lines of one paragraph** (a montage, a speech) gained blank lines between them through Final
    Draft, Celtx, Fade In, OSF, Trelby and KIT Scenarist: each format now writes them as one paragraph with
    line breaks (Final Draft's and OSF's newline, Celtx's `<br>`, Trelby's forced break, KIT's line
    separator) and reads such a paragraph as Fountain's lines.
  - **The boneyard** (`/* … */`) was lost in Final Draft, Celtx, Fade In, OSF and Trelby: it is a note at
    its place now, `/* … */` and all, which the other program shows as a note and Lexington reads back as
    the boneyard (`lex.NoteBlocks`); an OMITTED scene's kept text so too, so that it can be restored after
    the trip. `-mode clean`, the file to hand on, leaves the boneyard out (Final Draft takes `-mode` for it
    now). Accolade's end blocks (`/* Notes`, `/* Source`, …, the language line) are its own data and stay
    out of those formats (`lex.IsEndBlock`), but in the new `-mode full`. KIT Scenarist kept the boneyard, but a line
    as three: one, as it was.
  - **Scene numbers** were lost through Celtx and Trelby, which number scenes themselves: kept as
    Fountain's marker on the heading (`#1#`); `-mode clean` leaves them out.
  - **Celtx** dropped the Draft date: the title page's fields Celtx has no place for are `Draft date: …`
    lines atop its contact, read back as those fields. **Trelby** moved the Draft date below the Contact:
    the two are in the script's order.
  - Final Draft: no blank line more after dual dialogue, and the blank line at the end as Fountain's.
  - Line breaks inside an action paragraph of another program's file (Final Draft, Fade In, Celtx, …)
    now read as Fountain's lines, a row each, as a speech's already did; a tag on a later line stays on it.
- **AV scripts (`-e av`):** dual dialogue spanned the page, its first speech under VIDEO; it is sound now,
  both speeches one after the other in the AUDIO column.
- **The table of formats** scores the boneyard, scene numbers and the lines of a paragraph too.
- **Final Draft:** the title page's Source comes back as the Source (centred under the authors, after a
  blank line, as Final Draft's "Based on"), not a Contact line; a script note's `*` and `_` read as they are,
  not escaped.

## [1.68.0] - 2026-11-29

### Added
- **Two writing modes: `-mode roundtrip` (the default) and `-mode clean`.** Trelby, Celtx, Fade In and OSF
  keep what they have no place for as Fountain's markers in the text (Trelby's `**bold**`, a caret after the
  second speaker, `> THE END <`, `## a section` and `= a synopsis` as notes), so that nothing is lost on a
  round trip; `lexington -mode clean IN OUT` writes only what that program shows as its own: emphasis it
  cannot style dropped, dual dialogue as two speeches, a centred line as Trelby's indent or plain action,
  the outline as plain notes. For programs, the writers take `Mode writer.Mode` (`writer.Roundtrip`, the
  zero value, or `writer.Clean`), `cli.Options.Mode` passes it, and `cli.Format.Modes` and `.Clean` (each
  writer's `CleanDrops`) say which formats take one and what clean leaves out. The format matrix measures
  both modes (`web/formats.json`'s `clean`, a row each on the Formats page and in the README, with what
  clean drops per format) and fails when a format's clean keeps less than its `Clean` says; the tests check
  that clean writes no Fountain markers, Trelby's, Celtx's, KIT's and Fade In's own files among them.
- **The formats ranked by how complete their round trip is.** Each format Lexington reads and writes has a
  score in `web/formats.json` (`score`, and `cleanScore` for a format with modes): a feature that survives
  counts 1, one that degrades ½, one that is lost 0, as a share of the features its test scripts try. The
  formats are sorted by it, best first (a format with modes by its roundtrip score; ties in Lexington's
  order), and the README's table and the Formats page show it as a bar and a percentage, with the formula
  beside the table. A format only written has no round trip to measure, so it has no score and stays listed
  apart.
- **Highland and Accolade in the format matrix and the ranking.** `.highland` and `.accolade` are
  round-tripped like the other formats (written by their extension, read back) and scored only on the
  features every format shares, as Fountain is, so that they rank by the Fountain text they carry (ties in
  Lexington's order, Fountain first). As containers with Fountain inside they carry an asterisk in the
  README's table and on the Formats page, with a footnote (`bundle` and `bundleNote` in
  `web/formats.json`) that lists what only the container keeps as container extras, not scored (Highland's
  settings and sidecars; Accolade's sources, drafts, production data and links), and says plainly that the
  matrix is Lexington's own test, so a format Lexington's own app writes has an inside track, and that
  `.highland` is checked against Lexington's reading of Highland 2 files, of which only
  `bundle/testdata/highland/MarkerTest.highland` was saved by Highland 2 itself.
- `writer.FeatureNames`: the features' names as people call them (`Emphasis`, `Dual dialogue`, `Sections
  and synopses`, …), for a program that says what clean drops, and used by the format matrix.

### Changed
- The README says that KIT Scenarist and Final Draft write no Fountain markers in either mode (what Final
  Draft has no place for, the outline, is left out), so they take no mode and `-mode` changes nothing there.
- Hebrew's scene words keep their dot (`פנים.`, `חוץ.`), now with the research behind it in
  docs/LANGUAGES.md: the Israel Film Fund's sample page, the scripts of *Boker Tov Adon Fidelman* and *Ari*
  and the Hebrew format guides all write the dot, none writes `פנים - סלון - יום`, and both words open
  ordinary sentences (`פנים` "face(s)", "inside"; `חוץ מזה` "besides that").

## [1.67.3] - 2026-11-28

### Added
- **The format matrix.** `cli/matrix_test.go` writes each format Lexington reads and writes from Fountain
  and reads it back over the rich test scripts, and records per format and feature (emphasis, dual
  dialogue, notes, centred text, the title page, transitions, sections and synopses, act breaks) whether it
  survives, degrades (with a note: Trelby's emphasis as Fountain's markers) or is lost, in
  `web/formats.json`; the README's table is made from it, and the test fails when either is stale
  (`go test ./cli -run TestFormatMatrix -update-formats` rewrites them). The web version has a Formats page
  that shows it, with a short overview.
- **Celtx projects (`.celtx`), read and written.** The desktop Celtx (2.x, on Mozilla's XUL, given up around
  2012) saves a zip of `project.rdf`, an RDF catalogue, and each script as HTML. The new `celtx` package reads
  a project's first script in its tree, or the one `-script` names (its number or title; `-scripts` lists
  them): every element, `<b>`/`<i>`/`<u>` emphasis, notes, a stage play's acts as sections, a scene's index
  card as its synopsis, the title page from the script's head, and, for programs, the breakdown tags
  (`celtx.ParseTags`, as `fdx.ParseTags`; `CeltxWriter.Tags` writes them). The writer makes a project of one screenplay as Celtx makes one (stored files, the
  project's tree, a Master Catalog, the scenes; Cast, Props and Sound tags); `lexington IN OUT` and
  `cli.ReadScreenplay` take `.celtx` by its name or its content. Dual dialogue, centred lines, lyrics and the
  outline are kept as Fountain's markers, as through Trelby; scene numbers and page breaks are not. Checked in
  Celtx 2.x itself: it opens what Lexington writes, builds its catalogue from the tags, and saves it so
  that Lexington reads it back the same (`celtx/testdata`).
- **Korean** (`ko`): headings `S#14. 지훈의 집 거실 (밤)` (also `#3. 카페 (낮)`), cues by the rules of a
  language without capitals (`(E)`, `(F)`, `(NA)` extensions), `F.I.`/`F.O.` transitions and title keys
  (`제목`, `극본`): Lexington's own, after what a search showed of Korean drama scripts, not yet checked
  against one (docs/LANGUAGES.md).
- **Transitions in Russian, Dutch and Esperanto**: `СМЕНА КАДРА:`, `ЗАТЕМНЕНИЕ.`, `ИЗ ЗАТЕМНЕНИЯ:`,
  `НАПЛЫВ:` and ` К:` (`ПЕРЕХОД К:`); ` NAAR:`; ` AL:`. Such a line was action before.
- **Real Celtx and KIT Scenarist files as tests.** `celtx/testdata` holds two projects Lexington wrote and
  Celtx 2.x opened and saved (A Chameleon, with its 25 notes, an OMITTED scene and its Cast and Props
  catalogue; BISCUITS), `kitsp/testdata/real-kit` five KIT Scenarist 0.7.2 saved (English, Russian, Hebrew,
  Chinese and Hekaya's Arabic, with their Fountain): they read with their scenes, notes, emphasis, dual
  dialogue, sections, lyrics and title pages, and go through Fountain and back.
- `rules.Undotted`: a language's scene words with the ones that needed no dot before 1.67.3 without it, as
  `fountain.ParseLoose` reads them.
- `lex.Paragraph.Sources` (the rows' Fountain lines) and `lex.Builder.Len`/`Rows`, for a paragraph format's
  breakdown tags.

### Changed
- **A scene word of a language's own needs its dot.** Esperanto's `ENE`, `EKST`, `EK`, German's `INNEN`,
  `AUSSEN`, `ETABL`, Dutch `BIN`, `BUI`, `BI`, `BU`, `OPEN`, toki pona's `INSA`, `KON` and Hebrew's `פנים`,
  `חוץ` start a heading only with their dot after them (`ENE. KUIREJO`, `INNEN. KÜCHE - TAG`), as `EN.` and
  Hindi's `अंदर.` did already and as the tree-sitter grammar reads the Latin ones (Hebrew goes beyond it,
  as real Hebrew scripts write the dot): they are ordinary words, and
  `Ene de la domo…`, `Innen ist es still.`, `Open de deur.` or `insa tomo la…` after a blank line read as a
  heading. Fountain's own words (`INT`, `EXT`, `EST`, `I/E`) and those with a slash (`EN/EKST`, `BIN/BUI`)
  are as before; so are German's place-first headings (`GERICHTSSAAL INNEN/TAG`), Hebrew's numbered ones
  (`1. פנים משרד`), Arabic (Hekaya's), Russian, Chinese and Japanese. A heading written without the dot
  (`ENE KUIREJO`) now reads as action; `-loose` (`fountain.ParseLoose`) still reads it as a heading, and
  `-keeploose` (`fountain.KeepLoose`) converts such a script by forcing each with `.` (`.ENE KUIREJO`),
  along with the rest of the reading before 1.19 it keeps.
  Hebrew's matchup writes `פנים.` and `חוץ.`. A settings file's own `Scenes` are kept as they are
  (docs/LANGUAGES.md, "A scene word of its own needs its dot").
- **Trelby: centred lines as Trelby centres them.** Written as Trelby's own Fountain import writes
  `> THE END <`: action indented by half of what the line leaves of the action's width (60, Trelby's
  default), which Trelby shows centred, in place of the markers; read back, such an action is centred (by
  the file's own `Element/Action/Width`), and `> … <` still is. Checked against a script Trelby imported
  (`trelby/testdata/lexington-check.trelby`). A line too wide for an indent of two spaces keeps the markers.

### Fixed
- **No needless force marks in Fountain written.** `script.back.fountain` was written in a language named
  `back`, which has no scene words, so every heading got a dot (`.INT. OFFICE KITCHEN - DAY`): the part of
  a file's name before its extension is its language only when the configuration knows one by it
  (`script.zh.fountain`, `script.de-CH.fountain`, a language of one's own), else it is English. So too a
  `fountain.FountainWriter` with neither scene words nor a language (a program's
  `&fountain.FountainWriter{}`): it writes English Fountain. A forced heading's dot before a numbered heading (`.1. 厨房 晨 内`) was read
  as part of it, so the writer kept the dot on Chinese, Hebrew and Russian numbered headings: the dot is
  the mark, and such a heading is written plain where it reads so.
- **Every cue in a script without capitals keeps its `@`.** Through another format and back, a Hebrew,
  Arabic, Chinese, Japanese or Korean cue lost its `@` where the reading took it as a cue by its context
  (`玛丽亚` before `（轻声）`), while others kept theirs; now all have it, so no edit loses a cue.
- **Full-width parentheticals.** `（轻声）` (and `﹙…﹚`, `｟…｠`) under a cue is a parenthetical in every
  language, as Chinese, Japanese and Korean scripts write it; it was dialogue, also in a KIT project.
- A heading pattern with a number reads a heading before a scene word does (Korean's `S#14.`: scene 14).
- The Fountain writer's check for action that starts with a scene word is in any case, as the parser's:
  `Ext. the pipe bursts.` after a blank line gets its `!`.
- CI: the lint findings since 1.67.2's changes (long lines, repeated strings, an unchecked error); the
  OSF writer's settings and styles are the same bytes, split over lines.

## [1.67.2] - 2026-11-28

### Changed
- **The Fountain writer forces only what needs forcing.** A force mark (`!`, `@`, `.`, `>`) is written only
  where the strict reading of the written text, in its place, would read the line otherwise; the writer
  checks each against the parser itself (its language's rules, `FountainWriter.Language`). `FADE IN:` and
  `FADE OUT.` from an OSF, `.fadein` or FDX come back plain; capitals with text right below them (`!BOB`),
  a line the `TO:` leniency would make a transition (`!CUT TO:`) and text starting with a mark keep theirs.
  `KeepLoose` and the dialect forcing (`Force`) are as before. No golden file changed.
- **Fade In: OSF 5.0 by default.** `.fadein` and `.osf` are written as Fade In 5 writes them (`version="50"`,
  its settings, styles and a draft uuid): written again, a script Fade In 5.0.15 saved
  (`osf/testdata/fadein5.fadein`) has the same settings, styles, paragraphs and title page. Fade In's own
  state (`<fadein_settings>`, the page count) is left to Fade In. Checked in Fade In itself: it opens the
  file with no warning, and the script looks right. `-osfversion 4.0`, `2.0` and `1.2` still write the older
  ones; every version reads as before.
- **Notes stay on their own line through Fade In and Final Draft.** A line of notes before a centred line, a
  transition or a heading came back inside that paragraph's text (`>THE END [[note]]<`). Fade In keeps a
  note on the paragraph after it (as its own save shows), and that note now reads as a line of notes before
  the paragraph; in a speech it stays at the speech's line, and so do a heading's colour and a link to the
  story adapted (`[[from: …]]`). A note in a line's text through OSF also comes back as a line before it.
  FDX writes a line of notes before the paragraph's text and a note in the text after it (not yet opened in
  Final Draft) and reads them back so; notes before the text of an FDX (Final Draft's own place for them,
  and earlier Lexington's) now read as a line of notes before the paragraph, not at the end of its text.
- **Trelby: centred lines keep Fountain's markers.** Trelby can centre no line (no element type or setting
  does), so a centred line is written as action `> THE END <` and reads back as centred, as emphasis is kept.

## [1.67.1] - 2026-11-28

### Changed
- **A transition ending in `TO:` needs no blank line after it.** Since 1.19 the spec's reading wanted blank
  lines around a transition, so `CUT TO:` right above the next scene's text became a character cue and the
  text its speech. Now a line that is a transition in all but the blank line after it, and ends in `TO:`,
  is one (the blank line before it is still needed, and a heading right below it still needs its own).
  Other transitions (`FADE OUT.`, a language's word list) and every cue (`TOBIAS`, `AMOS (CONT'D)`) read as
  before, and so do `ParseLoose` and `KeepLoose`.

### Added
- **FDX: notes, centred text and dual dialogue checked through and back.** Tests take Fountain through FDX
  and back to Fountain for each: a note `[[…]]` is a Final Draft ScriptNote on its paragraph (on the next one
  for a line of notes, the last one at the end), never printed text; `> … <` an Action paragraph with
  `Alignment="Center"`, read back as centred; `NAME ^` and the speech before it one `<DualDialogue>`, read
  back as such. The writer did all three already; the tests hold it to them, by both readers.

## [1.67.0] - 2026-11-27

### Changed
- **Trelby: emphasis and dual dialogue kept.** Trelby's text has no styles and Trelby has no dual dialogue,
  so the writer keeps Fountain's markers in the text (`**bold**`, `*italics*`, `_underline_`) and a caret
  after the second speaker (`MARY ^`), as Trelby's own Fountain import does with its markup kept, and the
  reader reads them back: in Trelby they show and print as they are. Reading a Trelby file now reads such
  markers in every file (`*men*` is italics, where it was text), and an element type the file's config
  exports bold, italic or underlined as styled throughout. A title page value styled as a whole is written
  with the title string's b, i, u flags (before, only the title). A note within dual dialogue is written
  after it, and a plain asterisk or underscore is written without its backslash where it reads as text anyway.

## [1.66.1] - 2026-11-27

### Added
- **`lexington IN [OUT]`: the files without `-i` and `-o`,** the shortest form; the flags before, between
  or after them, one file alone the input (to standard output). Mixed with `-i` or `-o` it is an error.

### Removed
- **`lexington convert IN OUT`, in favour of `lexington IN OUT` and `-i`/`-o`:** one syntax for one
  action, one path. Both do all it did: each file told by its name, the input else by its content (a KIT database, a Fade In zip or
  folder, Trelby's `#Version` line, a PDF, Final Draft's or OSF's XML). `cli.ReadScreenplay`, `cli.Inputs`
  and `cli.Sniff` stay.

## [1.66.0] - 2026-11-26

### Added
- **`lexington convert IN OUT`: any format to any.** Each file told by its name, the input else by its
  content (a KIT database, a Fade In zip, Trelby's `#Version` line, a PDF, Final Draft's or OSF's XML);
  every other flag before, between or after the files. `-i`/`-o` work as before. `cli.ReadScreenplay`
  reads any of them for a program, `cli.Inputs` lists them, `cli.Sniff` tells one by its first bytes.
- **Fade In: `.fadein` and `.osf`, read and written.** The Open Screenplay Format in its versions (1.2,
  2.x, 3.0, 4.0) read, and written in 4.0, 2.0 or 1.2 (`-osfversion`, 4.0 by default); a `.fadein` zipped or
  as a folder, like a `.highland`, what else is in it kept. Package `osf`.
- **Trelby: `.trelby`, read and written** (its formats 1 to 3; written as 3). Package `trelby`.
- **KIT Scenarist: `.kitsp`, read and written.** Its SQLite projects read and a new one written by
  Lexington's own SQLite reader and writer (`internal/sqlite`, checked by `sqlite3`'s integrity check);
  folders are sections, review comments notes, scene colours colour notes. Package `kitsp`.
- **lex.Paragraphs and lex.Builder:** a script as the paragraphs other programs keep it in, and laid out
  from them as Fountain's parser lays it out; `lex.FountainRuns`, styled runs as Fountain's emphasis (what
  the FDX reader had, for every format).

### Fixed
- **A PDF with its names at the margin.** Names with a colon after them at the left margin, the speech a
  little in on the next line and the action further in (a stage play's layout, and an "alternative"
  screenplay one) read as names and speeches; before, such a script read as action and centred lines, no
  one speaking, and Accolade took it for a novel.

## [1.65.0] - 2026-11-26

### Added
- **pdfin.Options.MaxPages: read only a PDF's first pages.** Enough to tell what a PDF is (a screenplay or a
  book: Accolade's file dialog sorts them by kind) without reading all of a 300-page book; Progress counts to
  the pages read.

## [1.64.0] - 2026-11-25

### Fixed
- **A PDF's title page over several lines, its credit in other words.** With a credit line on the title page,
  all the centred lines above it are the title, a line each ("STAR WARS" / "EPISODE IV" / "A NEW HOPE"), where
  before only the first was and the next became the credit and the author. Credit lines in more wordings
  ("Written and Directed by", "Original screenplay by", "Screenplay for the screen by"), and "From a story by
  ..." / "Based on the novel by ..." is the Source, not the contact.
- **A PDF's THE END is not a scene.** THE END (END, FIN), numbered in the margins like a scene or not, is a
  centred line; FADE OUT: / FADE TO BLACK / CUT TO BLACK a transition wherever they stand.
- **Compounds broken at a PDF's line ends stay whole.** "smoke-" / "filled" is "smoke-filled" when the script
  has the compound whole or both its words, not "smoke- filled".

## [1.63.0] - 2026-11-24

### Changed
- **A scene's synopsis is its own, as Accolade's outline reads it.** The breakdown sheets, the scene list and
  the schedule take a scene's synopsis from its first synopsis paragraph (blank lines and notes may come between
  it and the heading), its lines joined, where before they took the first synopsis line anywhere in the scene,
  one after the action included, and only its first line.

## [1.62.0] - 2026-11-24

### Added
- **A vowel on a lam-alef on its own stroke, through `Shaper` too.** `Shaper.ComposeMarks` is `Compose` with
  where each composed mark goes, from the shaping of the text as written (one `MarkPlace` per character of
  the composed text, cut with it), and `Shaper.CellRTLMarks` prints a right-to-left run with them: the fatha
  of لَا on the lam's half of the ligature, of لاَ on the alef's, as the screenplay PDF has placed them since
  1.59.0. `CellRTL`, given the composed text only, places them by reshaping its printed form, as before.
  For Accolade's prose PDF.

## [1.61.0] - 2026-11-24

### Changed
- **The system's own font fallback first, in the script's language.** For the characters the PDF's font
  lacks, the operating system's fallback is asked first and its order is kept: each character comes from
  the first face it ranks that has it, no longer from whichever face has the most of the characters. On
  Linux and the BSDs that is fontconfig (`fc-match` with `:lang=`), on macOS CoreText
  (`CTFontCreateForStringWithLanguage`, in builds with cgo, as Accolade's; the release CLI, built without
  cgo, keeps fontconfig if installed and the folder walk), on Windows DirectWrite's system font fallback
  (`IDWriteFontFallback::MapCharacters` with the locale, through COM without cgo). The folder walk by coverage
  stays, last, for what the system places nowhere. `PDFWriter.Language` (a BCP 47 tag; the CLI passes the
  script's `-scenein` language, from the file name too) picks the Han forms: a Japanese script's characters
  from a Japanese face (Hiragino, Noto Sans CJK JP, Yu Gothic), a Chinese one's from a Chinese face (PingFang
  SC or TC, Noto Sans CJK SC, Microsoft YaHei), Korean likewise; with none, the system's default. Where the
  system's choice is a face of a CJK collection of another region (fontconfig on Arch takes Noto Sans CJK KR
  for every language, as its faces all claim them), the face of the language's region in the same file is
  taken; the folder walk prefers it too. `LEXINGTON_FONT_TRACE=1` names the source and the language.

## [1.60.1] - 2026-11-24

### Fixed
- **CJK on macOS: the computer's fonts are all asked.** A character is "missing" only once every font has
  been asked: those fontconfig ranks (where it is, macOS with Homebrew's too) and then every face of the font
  folders, where before fontconfig's first forty ended the search, and the "none" it left was kept for later
  scripts (the Chinese sample's characters went missing from the Japanese one's PDF too). Fonts are taken by
  coverage: the one with the most of the characters first, then the one with the most of the rest. The macOS
  folders include the downloaded font assets (`/System/Library/AssetsV2/com_apple_MobileAsset_Font*`,
  PingFang's place on recent versions) and `/Network/Library/Fonts`; the folder walk is no longer cut at
  320 faces. Font files are read once and kept, at most 64 open at a time. `LEXINGTON_FONT_TRACE=1`
  writes which fonts were looked in and what each gave to standard error.

## [1.60.0] - 2026-11-24

### Added
- **Characters Courier Badi lacks print, from the computer's fonts.** CJK and any other character the PDF's
  font has no glyph for is taken from a font on the computer (fontconfig on Linux; the system's and the
  user's font folders on macOS and Windows; none in the browser) and added to the font the PDF embeds, which
  gofpdf subsets as before. CFF outlines (Noto Sans CJK's) are made quadratic. Each glyph takes the cells
  the Lekhan width gives its character (a CJK one two, as the editor shows it), centred, narrowed if wider:
  the script is measured, wrapped and centred by them. A character no font has takes its cells blank. A
  Drawing's font has the glyphs, so its pages paint as the PDF prints them; `Rasterizer.Fallback` draws a
  character it has no outline for (the browser's fonts, in the web version). A script whose characters the
  font has all is printed byte for byte as before.
- **`pdf.Unshaped`** names the scripts whose joining letters the PDF cannot shape (Syriac, N'Ko…).

### Changed
- **`pdf.Unsupported` and `cli.PDFWarning`** count a character as missing only when no font on the
  computer has it either; the warning names the scripts it cannot shape.

## [1.59.0] - 2026-11-24

### Fixed
- **Lam-alef with a vowel on the lam is one glyph, one cell.** Courier Badi 1.109 (unhinted, as 1.108)
  ligates lam and alef over the marks between (لَا, لّا, لٰا, فَلَّا, السَّلَام): the PDF prints the
  ligature and its marks, one cell, where 1.108 printed lam and alef apart, two. `lekhan` counts the same:
  a lam-alef is one cluster of one cell, `LamAlef(rs, i)` looking back from the alef over combining marks
  (Mn, Me) to the lam; a tatweel, ZWNJ or ZWJ between keeps the two apart (لـا three cells, ل‍ا two), as
  does alef wasla. `Joins` (two characters) takes an alef after a lam; `Boundary` also after the lam's
  marks. The test vectors are Lekhan monospace 1.1's (Courier Badi's docs), with the rule's Arabic section.
- **A tatweel joins in the PDF.** It is of no script of its own and ended the Arabic run, so the letters
  on each side of it were printed in their isolated forms (لـا as ل ـ ا); it is shaped with the run.
- **A ZWJ in an Arabic word prints nothing.** The shaper hides it as a space glyph in the letter's
  cluster, and the PDF printed that space: a blank cell in ل‍ا, three cells instead of two.
- **A vowel on a lam-alef sits on its own stroke.** لَا and لاَ both print as the ligature and a fatha
  (U+FEFB U+064E), and the marks were placed by shaping that printed form again, which puts every mark on
  the alef. A mark's place now comes from the shaping of the text as written (the font's ligature anchors:
  the fatha of لَا on the lam's half, of لاَ on the alef's), carried to where the line is printed; where
  it is not known (text composed apart from its source, through `Shaper.CellRTL`), the printed form is
  reshaped as before. The text read out of the PDF is unchanged (pdftotext reads لَا as ﻻَ).

## [1.58.0] - 2026-11-24

### Fixed
- **Devanagari's headline overlaps from piece to piece.** Courier Badi 1.108 (unhinted, as 1.107): each
  headline end, a cluster's and a pad's, runs 20 units (of 2048) past its edge, so neighbours overlap by
  40 instead of nearly meeting edge to edge; ी's headline reaches its cell's edge (in हिन्दी it stopped 16
  short of द's). A test shapes words in all four styles and checks that the pads with the headline are
  chosen and that every join of the headline overlaps by 30 units at least.

## [1.57.0] - 2026-11-24

### Changed
- **Courier Badi 1.107, unhinted.** The embedded fonts are Courier Badi's unhinted TTFs (the installable
  fonts' outlines, metrics and OpenType tables without the TrueType hinting, which go-text, poppler and
  pdf.js do not run): 10.4 MB for the four styles instead of 17.8 MB, and each PDF about a third smaller.
  Rendered at 600 and 96 dpi (poppler), the PDFs of the Hindi, Arabic, Hebrew, Russian and English
  samples are identical to the pixel, and pdftotext reads the same text. Ghostscript runs the hinting:
  there glyph edges move by a fraction of a pixel (not visible side by side at 96 or 600 dpi).
- **Devanagari shapes in two thirds of the time** (Courier Badi 1.107 writes its contextual lookups as one
  format-2 subtable instead of one format-3 subtable per rule); the glyphs and positions are the same.

## [1.56.0] - 2026-11-24

### Fixed
- **The PDF's embedded font has a sound cmap.** The font Lexington embeds (each glyph given a character, so
  shaped glyphs can be printed) had its first Unicode cmap record pointing at the cmap's own header: an
  offset written into the table before it grew was lost. gofpdf and the viewers read the Windows record and
  printed right, but a strict reader (fontTools) refused the font.

## [1.55.0] - 2026-11-23

### Fixed
- **Devanagari's headline in the PDF.** Courier Badi 1.106: the headline between two clusters of a word
  showed as a gap in poppler (Evince, Okular) and Ghostscript at text sizes; the font draws it so they
  show it now.
- **A styled, right-aligned or centred Devanagari piece of a line** is placed by its Lekhan width:
  `cellWidth` counted a spacing vowel sign as a cell of its own, so the piece after a styled word, or a
  right-aligned or centred line, sat off by those cells.
- The shaped-width test takes every Lekhan test vector, and marks without a letter, in all four styles.

## [1.54.0] - 2026-11-23

### Changed
- **Devanagari in Lekhan monospace.** Courier Badi 1.105 (embedded) draws a simple Devanagari cluster
  (a consonant or a vowel with its signs: आ कि ला) in one cell and a conjunct (two or more consonants
  joined by the virama: क्ष त्न स्क्री र्य) in two, as one double-width glyph; 1.103 gave every letter and
  spacing vowel sign a cell. The PDF wraps Devanagari by the same count.
- **More glyphs than private-use codes** (1.105 draws Devanagari at several widths): the PDF's glyph
  codes go on in CJK ideographs the font lacks; they are only shown, the text is read from the ActualText.

### Added
- **Package `lekhan`**: the Lekhan width (Courier Badi's docs/LEKHAN.md), the one cell count Lexington's
  PDF wrap and Accolade's editor share: `Width`, `Cells` (each character's share of its cluster's
  cells), `ClusterEnd`, `ClusterCells`, `Boundary` (extended grapheme clusters with Unicode 15.1's virama
  rule), `RuneWidth`, `Joins`; tested against the spec's vectors. `pdf.JoinsBefore` is `lekhan.Joins`.

## [1.53.0] - 2026-11-23

### Added
- **A title page template that travels with the script.** An `.accolade` names its template in `info.json`
  (`"titlePage"`) and carries one of its own in `assets/lexington/lexington.toml`'s `[TitlePages]`;
  `lexington -i film.accolade -o film.pdf` prints with it, `-titlepage` still wins, and a template named
  but not there prints as `standard`, with a word on the log. `rules.TOMLConf.Items`, `Of` and `Renamed`
  know a title page template (kind `rules.ItemTitlePage`), with the item kinds as constants.
- `docs/TITLEPAGE.md`, which 1.49 named but did not have.

### Fixed
- **The formats made with other programs print the chosen title page template:** `htmlpdf`, `latexpdf`
  and Calibre's e-books (pandoc's had it) start from the HTML and LaTeX Lexington's own writers make,
  with the page size and title page pictures too.
- When another program fails, the error says which and why (a TeX error's `!` line, else its last).
- The LaTeX uses Latin Modern only where it is installed (Debian and Ubuntu have it apart).
- CI: the lint findings of 1.49–1.51 cleared (unchecked errors, long lines, a shadowed name); the
  spelling check no longer takes British spelling (colour, centred) for a misspelling.

## [1.52.0] - 2026-11-23

### Added
- **`pdf.Shaper` prints right-to-left text for a program's own layout** (Accolade's prose PDF), as the
  screenplay PDF prints it, without its `Tree` or `rules.Format`:
  - `Compose` joins Arabic (each letter's contextual form, lam-alef, as presentation forms) and gives
    pointed Hebrew letters their presentation forms, in logical order, before the text is measured and
    wrapped;
  - `Levels` resolves a paragraph's bidi levels (UAX #9), `VisualRuns` gives a wrapped line's runs in
    visual order (rule L2), `Mirror` a bracket as a right-to-left run shows it;
  - `CellRTL` prints a right-to-left run turned around, its brackets mirrored, its marks (Arabic vowels,
    Hebrew points) where the font's GPOS puts them, a copy of them invisible in place so the text reads
    back whole. The PDF holds such text in the order it is seen, as browsers print it: pdftotext gives it
    back as written.
  - `Width` leaves out what takes no room (marks, joiners, direction controls); `Cell` prints no
    direction controls.
  The screenplay's mark placing and drawing are the same code (`placeMarks`, `drawMarks`).

## [1.51.0] - 2026-11-23

### Added
- **An `.accolade`'s own settings on the command line.** The part of Lexington's settings an `.accolade`
  carries (`assets/lexington/lexington.toml`: its language's words; `assets/lexington/formats/<key>.toml`:
  a format of one's own) is laid over the machine's for that script, and the format `info.json` names is
  `-e`'s default: `lexington -i film.accolade -o film.pdf` prints as Accolade shows it. `-e` still wins.
  A format of Accolade's that the bundle does not carry (TV series, the screenplay with buttons) prints as
  the screenplay, with a word on the log. Other bundles carry nothing.

### Fixed
- **Emphasis next to apostrophes and quotes, FDX both ways** (a Highland user reported "John's" turning
  into "John**s" between Highland and Final Draft). Generated round trips, Fountain → FDX → Fountain and
  FDX → Fountain → FDX, with straight and typographic quotes beside `*` and `_`, now find no text changed.
  What they found:
  - Fountain's emphasis follows Markdown's rule of three: `**,*’s***` is bold with `’s` bold italic, no
    longer `,’s` italic and a stray `**`.
  - A Final Draft run whose emphasis Fountain cannot write (part of a word underlined) loses only its own
    emphasis; the paragraph's other runs keep theirs (before, the whole paragraph's emphasis went).
  - An underline stops at spaces that are not underlined: `_one_ _two_` stays two, not `_one two_`.
- **FDX quotes as themselves:** Lexington's FDX has `John's "coat"` in its text, as Final Draft writes it,
  not `John&#39;s &#34;coat&#34;` (in attributes they stay escaped).
- `lexington check`'s note on a `.highland` folder says only what is known: Highland 2's zip is from its
  maker's description, its inner folder from others'; no Highland 2 file has been tried.

## [1.50.0] - 2026-11-23

### Added
- **`pdf.Shaper`: Devanagari shaped for a program's own layout.** `ShaperOf(fontFile)` (one a file, by its
  contents) measures (`Width`) and prints (`Cell`, as `CellFormat`) text in a font added with `AddFont`, each
  Devanagari run shaped as the screenplay PDF shapes it, its `ActualText` the text as written. With
  `HasDevanagari`, `DevanagariRune`, `DevanagariRunEnd` and `JoinsBefore` (where a line may break), so
  Accolade's prose PDF prints Devanagari as the screenplay does. `shapedCell` and `Shaper.Width` share one
  measure.

## [1.49.0] - 2026-11-23

### Added
- **Title page templates** (docs/TITLEPAGE.md). A template places each title page key (centred under the
  title, at the top, at the foot left or right, or at a free position) in its own size, font, style, capitals
  and spacing; keys of one's own (Logline, Registration, …) get a place too, `*` stands for every key it does
  not name. Templates are named `[TitlePages.name]` entries of `lexington.toml`, layered as the element sets
  are; `rules/describe.go` describes them. Presets: **standard** (Fountain's), **bold** (a big title, the
  logline, spaced credits) and **poster** (a picture above a big title). `-titlepage NAME`, `-titlepages`.
- **A picture on the title page**: a field whose value is a Markdown picture (`Logo: ![Logo](logo.png)`), or
  under a key the template marks `Picture`, printed from beside the script or its bundle (`assets/`); never
  fetched from the web. PDF, HTML (as data), Word and ODT (as PNG).
- `Language.TitleCentred`: the keys a language prints centred, in order (Fountain's Title, Credit, Author,
  Source when empty): what places a key with no template, or one the template does not name.
- Package `titlepage`: the layout every writer uses (`Fields`, `Place`, `Layout`, `Stream`, `Format`).

### Changed
- **The title page is placed by key, never by the order the keys are written in.** `Contact:` above `Title:`
  no longer drags the title to the foot. The parser keeps the rows in the text's order and no longer makes a
  `metasection` row (an old `.lex` file's is read and passed over); the writers (PDF, HTML, Word, ODT, LaTeX,
  Markdown) lay the page out. A title page in Fountain's order prints as before in the PDF.
- HTML: the title page's places as blocks (`title-top`, `title-centre`, `title-meta`, `title-meta-right`,
  `title-free`); Source and keys of one's own now print (they were left out).
- `rules.TOMLConf.Part` takes the title page templates a script uses, after its languages and sets.

## [1.48.1] - 2026-11-23

### Fixed
- **Title page: one section at the foot.** Keys for the foot of the page (Draft date, Contact, …) mixed with
  the centred ones (Title, Credit, Author) opened a second foot section, printed over the first.
- **Source is centred** under the author, where Fountain puts it, no longer at the foot.

## [1.48.0] - 2026-11-23

### Added
- **Devanagari in the PDF, shaped** (Courier Badi 1.103, which adds Devanagari from Noto Sans Devanagari,
  monospaced by cell). A Devanagari run is shaped with go-text (HarfBuzz's Indic shaper, through the font's
  own features) where it is printed: conjuncts (क्ष, ज्ञ, श्र), half forms, the i-matra before its consonant
  (कि), reph and rakar (धर्म, ट्रेन), the eyelash ra (र्‍य), marks placed by the font's anchors. Its glyphs are
  printed where the shaper puts them, in a span whose `ActualText` is the run as written: `pdftotext`, a
  copy and Lexington's own PDF import (`-from pdf`, `pdfin.Pages`) read the text back. Headers and footers
  (`{{HEADER}}`, `{{FOOTER}}`) shape theirs too; underlined, a run is underlined across its cells. A page
  view (`Recorder`, `Rasterizer`) draws the same glyphs.
- The PDF's fonts give every glyph a character: a glyph no character maps to (a conjunct, a half form, a
  word's end form) gets a private-use one (U+E000 on) in the cmap of the copy the PDF embeds (`AddFont`), so
  gofpdf, which prints characters, can print it. The copy is made once a font; a `Recorder`'s drawing holds
  it.

### Changed
- **Line width by cells.** A line printed piece by piece (right to left, or with Devanagari) is wrapped by
  its cells as Accolade's editor counts them: a joiner, a zero-width space, a direction mark or control, a
  combining mark takes none (Courier Badi gives a joiner a blank cell's advance, so Hindi dialogue with र्‍
  wrapped early). A word longer than the line breaks between its clusters, never inside one.
- Courier Badi 1.103 (Devanagari; its `OFL.txt` credits the Noto Project).
- Arabic is shaped in the font's default language system, not as `ar`: the text may as well be Persian or
  Urdu, and Lexington does not know which.
- `pdfin` reads a span's non-empty `ActualText` in place of the glyphs shown in it, spread over their width.

### Fixed
- The shaper of a font file's bold or italic face shapes with that face, not the regular one.
- A `Recorder` records the underline of invisible text, which gofpdf draws (a placed mark's copy).

## [1.47.0] - 2026-11-23

### Added
- **Highland's directives done** (Joop: "add the inclusion feature and match other features to Highland's
  codification"), as Highland 2 does them: [highwater-too](https://github.com/eugenefischer/highwater-too)'s
  `directives.ts` and `includes.ts` (MIT), checked against Highland's PDFs, with their tests' cases ported.
  - `{{INCLUDE: file}}`, on a line of its own: the file's text prints where the line is, its title page left
    out, read as the including script is (a `.highland` or other bundle its text, an `.fdx` as Final Draft).
    Paths are relative to the including file. Includes nest; a cycle (`Include cycle: a → b → a`), nesting
    over 16 deep, and a missing file (`Included file not found: "x"`) each print a line saying so, are
    logged, and are warnings in `lexington check`, which now takes plain scripts as well as bundles. The
    included lines lead back to the include line (`Line.Source`). Every output that prints does it (PDF,
    HTML, FDX, DOCX…, the pages, locks and reports); Fountain, lex and a bundle written keep the line.
    `lex.ResolveIncludes`, `lex.IncludeLoader`, `cli.ResolveIncludes`, `cli.IncludeLoader`,
    `Options.IncludeFrom`.
  - `{{HEADER: …}}` and `{{FOOTER: …}}` in the PDF: one segment on the default side (a header's right, a
    footer's centre), `A | B` left and right, `A | B | C` left, centre and right; `%p` the page's number,
    `%pp` the last page's, `%#` the section the page is in, `%none` off. A page has the header in effect at
    its first text and the footer in effect at its end. A header takes the place of the page number, on the
    first page too. A footer takes the page's last line. In HTML, the script's first header and footer are
    the printed page's margin boxes (`%#` left out); in FDX, its `<HeaderAndFooter>` (`%p` Final Draft's
    `Page #` label, `%pp` the number Lexington's PDF ends on, `%#` left out).
  - `{{PAGENUMBER: n}}`: the page it is on is page n, and those after count on (PDF, not under a lock).
  - `{{SERIES}}` (one counter for the whole script, its includes with it; `{{SERIES: 5}}` sets it, any other
    value counts on) and `{{TIMESTAMP}}` ("Sep 28, 2026") print their values in every format.
  - `{{TOC}}` and `{{TOC: # ##}}`: the sections (of those levels) as lines, each with the page it prints on
    at the right in the PDF (drawn twice to know them).
  - `-header` and `-footer` (`Options.Header`, `Options.Footer`): a header and footer for a script without
    its own; the script's own wins.
  - `lex.ParseDirective`, `lex.FindDirectives`, `lex.Series`, `lex.FormatTimestamp`, `lex.ExpandValues`,
    `lex.PageTexts`, `lex.TOCLines`, `lex.FillPage`; `Line.Directives` (the page directives `Printable`
    takes out, carried to the next line printed) and `Line.TOC`. `bundle.Report.Warnings`.
  - `bundle/testdata/highland/IncludedScene.fountain` (highwater-too's), beside ScreenplayEdgeCases.
  `TestHeaderFooterSegments`, `TestOtherDirectives`, `TestSeries`, `TestExpandValues`,
  `TestPrintablePageDirectives`, `TestResolveIncludesNested`, `TestResolveIncludesProblems`,
  `TestHeaderFooterPrinted`, `TestTOCPrinted`, `TestHighlandDirectivesFDX`, `TestHighlandPageBoxes`,
  `TestIncludesPrinted`, `TestPageTextsFromOptions`, `TestHighlandSampleInclude`.

### Changed
- A PDF with Highland's header, footer, page numbers or TOC is drawn whole, not again from a page's start
  (`Resume`): its pages' numbers depend on all of them.
- `%#` prints the section in a screenplay too, as highwater-too reads it; Highland 2's own PDF of
  ScreenplayEdgeCases left it empty.

## [1.46.0] - 2026-11-23

### Added
- **Real Highland files** (Joop): five `.highland` samples from
  [eugenefischer/highwater-too](https://github.com/eugenefischer/highwater-too) (MIT) are in
  `bundle/testdata/highland/`, with their licence. MarkerTest was saved by Highland 2 itself. Highwater-too's
  scripts wrote the others the way Highland 2 writes a new document, and Highland 2 opened and printed them.
  Each one, and all 30 upstream files when `LEXINGTON_HIGHLAND_SAMPLES` names a folder of them, goes through
  these steps: read, `check`, copy to another name, zip → folder → zip, a save in place under a new file name,
  print to PDF and HTML, and Fountain written back. Every file and `info.json` survive byte for byte.
  `TestHighlandSamples`, `TestHighlandSamplesCLI`.
- **Plain text**: `bundle.Kind` (Fountain, Markdown, plain text) and `Bundle.Kind()`. `text.txt` with
  `public.plain.text` (Highland's Plain Text template) is plain text. Before, it was read as Fountain and
  printed as a screenplay. It is now repacked only, as Markdown is. `Bundle.Template()` is the Highland template
  `info.json` names. `check` shows both: `text.md (Markdown, Highland's Manuscript template)`.
- **Highland's directives are not printed**: `{{HEADER: …}}`, `{{FOOTER: …}}`, `{{PAGENUMBER: n}}`,
  `{{TOC}}`, `{{INCLUDE: file}}`, markers `{{%m: …}}`, and the tags of `{{REVISION: #…}}…{{/REVISION}}` (the text
  between them stays). A line with nothing else is left out, as a line of notes is. Before, they printed
  literally in PDF, HTML and FDX. Lexington does not do what they ask: no header or footer, and no included
  file. `{{SERIES}}` and `{{TIMESTAMP}}` still print as written. Fountain written back keeps all of them.
  `lex.StripDirectives`, `lex.IsDirectiveLine`; `TestStripDirectives`, `TestPrintableDirectives`.
- FDX tests for apostrophes and quotes next to emphasis, in both directions: `John's`, `*John*'s`,
  `it's _not_`, `O'Brien's **"word"**`, and the same with ’ “ ”. They all passed as they were, so Lexington
  does not turn `John's` into `John**s`. `TestQuotesBesideEmphasis`, `TestQuotesBesideEmphasisFromFDX`.

### Changed
- A bundle's zip folder is named after the file it is written to, also when saved in place: a renamed
  `Draft.highland` is saved with `Draft.textbundle/`, which is how Highland names it. Files at a zip's root
  stay there.
- A written `.highland` has no zip entries for folders that hold files (Highland writes none). Empty folders
  keep theirs.
- When a `.highland`'s text changes, its `revisions/current.json` is left out, as highwater-too does.
  Highland builds that file again from the `{{REVISION}}` tags.
- `check` on a `.highland` folder no longer says Highland opens only the zip, which no one had verified. It
  now says that Highland 2's files are zips holding one `Name.textbundle/`, and that whether Highland opens
  the folder form is not known.
- FDX → Fountain escapes only the emphasis markers that need it. In `John's *star* and snake_case`, the
  underscores are no longer escaped.

### Fixed
- `bundle/testdata/textbundle`'s three sample folders were missing from 1.44.0. `.gitignore`'s `*.md` and
  `*.json` had kept their files out, so `TestCheck` failed on a fresh checkout. They are now restored from
  Accolade, and `.gitignore` lets `bundle/testdata` keep them.

## [1.45.0] - 2026-11-23

### Added
- **A heading's own number** (Joop: number-based heading formats "easily auto-numbered"): `Dialect.HeadingNumber`
  reads the number a heading has in its words by a pattern with `{n}` (`场景12 厨房 日 内`, `12. פנים. משרד – יום`),
  in Western digits (`١٢` and `十二` read as `12`); `Dialect.WithHeadingNumber` writes it there: in place of the one
  there is, put in by the pattern a heading without one is that pattern without its number (`厨房 日 内` →
  `场景5 厨房 日 内`, a Hebrew heading by its scene word `פנים. …` → `7. פנים. …`), or left out with its label
  (`""`), every other character of the line as typed; a Fountain `#n#` at its end is kept equal. A number in
  Arabic-Indic, Persian or Chinese numerals is written in them again. `Dialect.TakesNumber` tells whether a
  heading's words have a number or can have one. `rules.FillParts`/`FillKept`: `FillPattern` over a pattern
  taken apart, with other text between its slots. `TestHeadingNumber`, `TestHeadingNumberRead`.

### Changed
- A heading pattern's `{n}` reads the letters a locked script gives on either side (`10AA`, `10aA`, `AB11`), not
  only one. `HeadingParts` prefers a pattern that reads a number: `3. रसोई/दिन/अंदर` is scene 3 in `रसोई`, not a
  place `3. रसोई`.

## [1.44.0] - 2026-11-23

### Added
- **Bundles** (Joop): package `bundle` reads and writes the TextBundle family. A bundle is the same files either
  zipped or as a plain folder: `.textpack` ⇄ `.textbundle`, `.accolade` ⇄ `name.accolade/`, `.highland`
  ⇄ `name.highland/`. Reading tells a zip from a folder by what is on disk. Writing keeps a bundle's form and
  layout (files at a zip's root, or in one `Name.textbundle/` folder) unless told otherwise, and copies every
  entry it does not write as it was: zip entries raw, `info.json` edited as text. A form changes in place too.
  Also in the package: `PickText` (`text.fountain` before a language's `text.eo.fountain`), `TextMarkdown`,
  `InfoValue`/`SetInfoValue` and `Check`. Moved here from Accolade, which now uses it.
- The command line reads a bundle as `-i` for every output, and writes one as `-o`: the script as Fountain
  (byte for byte when no option changes it), with the rest kept from the existing output, else from the
  input bundle. `-form zip|folder` picks the form, and `lexington check bundle…` validates one (exit code 1
  on a problem). An `.accolade` with only `text.<lang>.fountain` is read in that language, and a plain-text
  `.highland` is read as Fountain. `TestBundleOut`, `TestBundleKeepsTheRest`, `TestRoundTrips`, `TestCheck`.

## [1.43.0] - 2026-11-23

### Changed
- **Hindi, English first** (Joop): `hi` writes English Fountain's words
  (`INT. … - DAY`, `V.O.`, `CUT TO:`, `FADE OUT.`, the standard title keys,
  `NewHeading` Fountain's) and reads Hindi's in either script; `hi-Latn`
  writes its time words (`DIN`…) and Latin-letter title keys first;
  `hi-Deva` its Devanagari. Each reads English's too (`hi-Deva` now
  English's time words as well). `TestHindiWrites`.

## [1.42.0] - 2026-11-23

### Changed
- **Partial headings read**: a heading pattern also reads a heading with
  slots left out (no time, no place, no number), with the text that
  belonged to them, as long as what is left still says it is a heading
  (a word of the language's or the pattern's opening text, and a second
  sign): `场景2 厨房 内`, `KÜCHE INNEN/TAG`, `रसोई/अंदर`.
  `rules.PatternVariants` lists them.
- `rules.FillPattern` leaves an empty slot out with the text that is
  its own: `INT. DAY` (not `INT. - DAY`), `12. 日 内`, `○（朝）`; a
  number's label goes with it, other opening text stays.

## [1.41.0] - 2026-11-23

### Changed

- Courier Badi 1.102: Arabic fits the 12 pt screenplay line (ascenders shortened, descenders flattened below the body, marks smaller and closer, so single-spaced Arabic lines no longer touch in the usual case); a larger Hebrew dagesh, clearly visible in yod and lamed. Very heavily vowelled lines (a shadda with a vowel on a tall letter above a kasra under a deep letter) can still touch.

## [1.40.0] - 2026-11-23

### Added
- **Hindi's missing words**: `hi-Deva` reads the extensions `वॉयस ओवर`
  (`वायस ओवर`), `ऑफ़ स्क्रीन` (`ऑफ स्क्रीन`) and `जारी` before English's
  `V.O.`, `O.S.`, `CONT'D`, and has title keys for every standard field
  (`श्रेय` Credit, `मसौदा` Draft, `मसौदे की तिथि` Draft date, `दिनांक`,
  `टिप्पणियाँ` Notes, `कॉपीराइट` Copyright beside the ones it had);
  `hi-Latn` has title keys in Latin letters (`Sheershak`, `Lekhak`,
  `Pataktha`, `Masaude ki tithi`…); `hi` reads both. docs/LANGUAGES.md says
  which are sourced (वॉयस ओवर and the transitions, from a MANUU course
  book) and which are Lexington's own.

## [1.39.0] - 2026-11-23

### Added
- **Writing a heading**: a language's `NewHeading` is the pattern a new
  scene heading is written by (Accolade's Insert › New Scene…); empty, the
  first of `Headings`, else Fountain's `{io} {place} - {time}`
  (`rules.SceneForm`). Japanese's is `○{place}（{time}）`.
  `Language.HeadingForm` and `IOWords`, `rules.FillPattern`,
  `ParsePattern`/`JoinPattern` (byte for byte) and `PatternSlots`.
- `fountain.Dialect.HeadingParts`: a heading read back into its slots
  (io, place, time, n, any), by a scene word or a pattern.

### Changed
- A pattern's `{n}` reads a letter before the digits too (`A11`), as
  after them (`11A`).

## [1.38.0] - 2026-11-23

### Changed
- **Vowel marks placed by the font**: in right-to-left text, the PDF
  prints each Arabic vowel and Hebrew point where the font's GPOS
  (`mark`, `mkmk`) puts it on its letter: a fatha on alef with hamza over
  the hamza, a fatha over a shadda; drawn apart (and in the drawing, so
  the page view shows them so), with the text still read as written:
  the marks also print invisibly in place, and the placed ones are
  marked content with an empty ActualText. `pdfin` leaves such content
  out and gives combining marks no width.
- **A centred right-to-left line stays centred** where a left-to-right
  one is: a format aligned "C" (the title page, centred text) is not
  mirrored; its margins were swapped, half an inch to the left.

### Added
- The `Drawer` has gofpdf's `SetTextRenderingMode` and `RawWriteStr`; a
  `Recorder` records no invisible text (mode 3).

## [1.37.0] - 2026-11-23

### Added
- **`cli.Options.Pictures`**: the storyboard frames' files for a PDF
  (`pdf.PDFWriter.Pictures`), so a program going through the CLI's
  options prints them too.

## [1.36.0] - 2026-11-23

### Added
- **Pictures in a PDF** (`pdf.AddImage`, `pdf.DrawImage`): PNG, JPEG, GIF
  and WebP; what gofpdf cannot read as it is (GIF, WebP, interlaced or
  16-bit PNG) goes in as an 8-bit PNG, and a file that is no picture is
  `AddImage`'s error (`ErrImage`), never the whole PDF's. `pdf.ImageSize`
  reads a picture's size. The `Drawer` has gofpdf's
  `RegisterImageOptionsReader` and `ImageOptions`.
- **The drawing has pictures**: an `Image` mark (its rectangle and name)
  and the pictures decoded in `Drawing.Images`; the `Rasterizer` paints
  them as Poppler does (smooth, in blocks when enlarged more than four
  times; within a pixel or two of pdftoppm's). `Reflow` and `Redraw` keep
  them.
- **Storyboard frames** in Storyboard Fountain's notation
  (`[[board: shot.png, duration: 2.50, continued: true]]` alone on its
  line): `lex.ParseBoard`, `Board.String`, `lex.BoardOf`,
  `lex.WithPictures`, and `PDFWriter.Pictures` (the frames' files by name)
  prints them under the lines they illustrate, at the action's margin,
  `PictureLines` high (12: two inches; smaller when wider than the
  action), never broken over pages; a missing file prints as a box with
  its name. Without `Pictures` the PDF is as before. A PDF with frames
  cannot be drawn again from a page's start (`ErrNotResumable`).

## [1.35.0] - 2026-11-23

### Fixed
- **`Knows` is a language of that name again**, in any case (`hi-deva`),
  not one a tag only falls back to: 1.33.0 had `Knows("xq-2")` true for a
  configuration with `xq`, so a new language's name beside one (Accolade's
  keep both) was always taken, and `Part` carried a fallen-back language
  under the tag's name. `Language` and `Scenes` still read by `Lookup`.

## [1.34.0] - 2026-11-23

### Added
- **Title page keys in every language**: the default languages have their
  own title page keys (`TitleKeys`), each the standard key it is —
  Esperanto `Titolo`, `Aŭtoro`; Dutch `Titel`, `Auteur`; German `Titel`,
  `Drehbuch`, `Fassung`; French `Titre`, `Scénario`; Italian `Titolo`,
  `Sceneggiatura`; Russian `Название`, `Сценарий`; toki pona `nimi`,
  `jan sitelen`; Hebrew `כותרת`, `תסריט`; Chinese `片名`, `编剧`; Japanese
  `題名`, `脚本` — as Arabic had Hekaya's. The English keys are read in
  every language as before. Lexington's own words (docs/LANGUAGES.md).

### Fixed
- **Two languages alike but for their title page keys or direction** were
  read with one dialect (the first one read): the dialect cache's key now
  takes `TitleKeys` and `Direction` in.

## [1.33.0] - 2026-11-23

### Added
- **Hindi**: three languages, `hi-Latn` (Hindi in Latin letters: English
  Fountain's words, Hindi time words beside them), `hi-Deva` (Devanagari:
  headings `place/दिन/अंदर` as Hindi scripts write them, `कट टू`,
  `(डिजॉल्व टू)`, cues without capitals, English's words kept) and `hi`
  (both at once). Where each word comes from, and that no Devanagari
  standard was found, is in docs/LANGUAGES.md.
- **Language tags with a script or region**: `TOMLConf.Lookup` reads a
  BCP 47 tag as itself in any case (`hi-deva`, `hi_Deva`), else without its
  last subtag down to the language (`hi-Deva-IN` → `hi-Deva`, `de-CH` →
  `de`); `Language` and `Scenes` follow it (`Knows` takes any case), so
  `script.hi-Deva.fountain` and `-scenein de-CH` read right. `rules.Tag`
  writes a tag as BCP 47 does.

## [1.32.0] - 2026-11-23

### Added
- **A scan's garbled text layer**: `pdfin.TextLayers` says how each page's
  own text reads (`TextQuality`: words that look like no word — stray marks
  of the scan as | _ ~ alone or at a line's ends, glued punctuation, case
  or script changing inside a word, letters and digits mixed, letters
  spread by spaces — and lines whose words sit at two heights, as a skewed
  scan's layer has them) and whether the page is a scan OCR can read;
  `GarbledPages`/`CountGarbled` count the scans whose layer scores below
  `GarbledBar` (0.97; printed text scores 1), when the layers together do.
  `Options.OCRText` has OCR read those scans in place of their layer (a
  page OCR cannot read keeps it): a program offers it, never on its own.
- **Layered scans (the Internet Archive's)**: a JPEG 2000 foreground shown
  through a 1-bit mask is read through the mask, which is the ink; JPEG
  2000 itself still cannot be decoded.

## [1.31.0] - 2026-11-23

### Fixed
- **Vowelled Arabic in the PDF is joined**: the vowel marks (fatha, kasra,
  shadda, sukun…) are of the Inherited script, not Arabic, so a vowelled
  word was shaped letter by letter and printed unjoined (اِفْتَحْ يَا
  سِمْسِمْ). An Arabic run now goes on over the marks.

## [1.30.0] - 2026-11-23

### Added
- **Hebrew fades**: `פייד אין` and `פייד אאוט` are Hebrew transitions
  (with or without `:`), beside `קאט ל`, `קאט`. Lexington's own words
  (docs/LANGUAGES.md).

## [1.29.0] - 2026-11-23

### Added
- **The `/* Fix-Up */` end block** (`fountain.EndFixUp`): the rules
  Accolade's pattern fixer applied to an imported script, one a line, to
  apply again after a re-import. `EndBlocks` finds it, `-strip` takes it
  out with Accolade's other blocks.

### Reads differently (check your PDF imports)
- **PDF import, older and unusual layouts** (`pdfin`), each only where it
  is sure, the line left as printed otherwise:
  - headings numbered with a word, "Scene 12 - int. kitchen, day -", read as
    `INT. KITCHEN, DAY #12#` (the number kept as the scene number);
  - a scene number on the line above its heading joins it, and a heading
    whose scene word and next word are in capitals is one
    ("EXT – MARKET in OLD TOWN – DAY");
  - a name with a blank line before its speech, a short speech centred
    under it, a parenthetical under the name wherever it stands: a cue, its
    parenthetical and its speech;
  - a name in capitals at its speech's indent (a typescript's), and a name
    glued to its parenthetical, `THE GUARD(quietly)`: the cue and the
    parenthetical apart;
  - a scan's stray marks alone on a line ("•") dropped, and they no longer
    halve the line step (which made every line a paragraph of its own);
    an action margin that wanders over two tenths of an inch is found;
  - a line of action much shorter than the next, at the same indent with no
    gap, keeps its line break (a book's name above its speech);
  - a word broken with a hyphen at a line's end is joined where the script
    has the whole word elsewhere ("sol-" "diers" and "soldiers"); the rest
    stay as printed ("bas- kets").
- **Fountain writer**: action that starts with one of Fountain's marks
  (". .. and then", "> a sign", "#7 is the house") is written forced with
  `!`, so it reads back as action.

## [1.28.0] - 2026-11-23

### Added
- **What every setting is** (`rules/describe.go`), for programs that show the
  configuration to people: `rules.ConfFields`, `LanguageFields`,
  `ShapeFields`, `CueRuleFields`, `FormatFields`, `ElementKeys` (the
  elements of a set, in a script's order) and `FormatFileFields` give each
  setting's key, kind, what it does and the values it takes;
  `rules.Describe` finds one. A test checks that every field of the
  configuration, a language, a format and a format file, every element key
  and every cue rule is described. Accolade's settings and format editors
  and its Settings Files help page are made from them.

## [1.27.0] - 2026-11-22

### Reads differently (check your scripts)
- Hebrew, Chinese and Japanese character cues no longer need `@`: a name in
  the script's character list, followed by a parenthetical or an extension,
  or one that keeps recurring is read as a cue (each language's `Cues`).
- Each language's transition words are read as transitions (e.g. Arabic
  `قطع إلى`, German `SCHNITT AUF:`), not only English " TO:" lines.
- Numbered headings are read in Italian, Russian, Hebrew, Chinese and
  Arabic, and place-first headings in German and French (`Headings`
  patterns); a German line starting `INNEN`/`AUSSEN` after a blank line is a
  heading.
- Breaking for library users: `rules.TOMLConf.Scenes` is a method now and
  the old table fields are `Legacy*` (Accolade is the only known user).

### Added
- **Language rules in the configuration** (`[Languages.xx]`, docs/LANGUAGES.md):
  every language carries its whole definition — scene words, heading
  patterns with slots (`{n}`, `{place}`, `{io}`, `{time}`, `{any}`) for the
  word orders real scripts use (researched and cited per language), cue
  rules (`forced`, `caps`, `list`, `parenthetical`, `extension`, `shape`,
  `repeat`), extensions, transition ends and words with their marks, title
  keys, direction. Hebrew, Chinese and Japanese read cues without capitals
  (`list` takes the names in the script's `/* Characters */` block and every
  earlier cue). `fountain.NewDialect` reads lines by a language's rules;
  `ParseIn`, `ParseLinesIn`, `ForceIn`, `UnforceIn`, `StripIn`,
  `KeepLooseIn` take a `rules.Language`; `fountain.ListedNames`,
  `fountain.CueName`. Force marks a transition a reader would not see with
  `>`.
- **Hekaya** (Fountain in Arabic, MIT): the default Arabic is Hekaya's full
  set (plus numbered Arabic headings); the fixed language `hekaya` reads a
  `.hekaya` file (also as `-i x.hekaya`, `-o x.hekaya`) whatever the
  configuration's Arabic says; `Direction:` on a title page
  (`lex.TitleDirection`, `cli.Options.Direction`). Where Hekaya's spec is
  open, Lexington's choices are documented and tested; drafts of issues
  for Hekaya in docs/hekaya-issues.
- `fountain.CastCache` (`Dialect.NewCastCache`): a text's cast kept
  between edits for an editor, updated from the changed lines;
  `Dialect.CastOfLines`, `Dialect.HasPatterns`. A paragraph (over 240
  bytes) is read as no pattern heading, transition or cue.
- **File extensions of a language** (`[Extensions]`, Hekaya's `hekaya` by
  default; one's own in lexington.toml, carried with a script's language):
  `TOMLConf.ExtensionLanguage`, `ExtensionOf`, `FileExtensions`; the
  command line reads `-i`/`-o` by them.
- **Arabic prints shaped in the PDF**, through Courier Badi's own OpenType
  features (go-text's HarfBuzz port, Arabic runs only): joining forms and
  lam-alef as the characters the font maps them to, before wrapping and
  bidi, so a Recorder records the shaped text. `pdf.Unsupported` and
  `cli.PDFWarning` no longer warn for Arabic (only for letters whose joined
  forms have no character, and for other joining scripts). Marks stacked by
  GPOS (a vowel on a shadda) stand at their default places.

### Changed
- `rules.TOMLConf`: `Scenes`, `Matchups`, `Directions` are now
  `Languages` (the old tables are read, as `LegacyScenes`…, and moved into
  it); `Scenes(lang)` is a method; `Language(lang)`, `Knows`,
  `LanguageNames`, `rules.Words(scenes)` (English's rules with other words).

## [1.26.2] - 2026-11-22

### Fixed
- `pdf.AddFont` hands a `Recorder` the font's own bytes (the Recorder copies
  for gofpdf itself), so a drawing keeps the font's identity and pages drawn
  again with the same font still compare equal (1.26.1 copied first, and
  every redraw looked new to a page view).

## [1.26.1] - 2026-11-22

### Fixed
- **Making a PDF no longer changes the embedded fonts.** gofpdf writes into
  the font bytes it is given (its table checksum pads with `append`, which
  wrote zeros past the table into the rest of the shared Courier Badi when
  the slice had room), so every PDF after the first used a slightly damaged
  font, and two PDFs made at once raced on it. gofpdf now always gets a copy:
  `pdf.AddFont(d, family, style, b)` for any font handed to a `Drawer`, and
  the `Recorder` copies too. `TestPDFLeavesTheFontsAlone` hashes the embedded
  faces around making PDFs (it fails without the fix).

## [1.26.0] - 2026-11-22

### Added
- **Links in a drawing.** `pdf.Drawer` has gofpdf's link calls (`AddLink`,
  `SetLink`, `Link`, `LinkString`; `CellFormat`'s link and address
  already were), and the Recorder keeps each page's links,
  `DrawnPage.Links` (a `pdf.Link`: its rectangle in points, an address,
  or a place in the document — the page and how far down it, known once
  `SetLink` sets it, before the link or after). A link is not a mark: a
  page's look (`Equal`, the Rasterizer) is the same with or without one.
  The PDF is the same byte for byte through a Recorder (tested with
  links); a screenplay's PDF has no links and is as before.

## [1.25.0] - 2026-11-22

### Added
- **Drawing again from a page (what an edit invalidated, as OpenLoco
  redraws its dirty rectangles).** Each recorded page has its start,
  `DrawnPage.Start` (a `pdf.PageStart`: the page's number, the script's
  line and word its text starts at, and, unexported, what the pages before
  leave to it — the scene it continues and its CONTINUEDs so far, the page
  numbers, the colour of the block it is in, the rows pagination looks
  back at), and the script's lines
  printed on it, `First` and `Last` (`Drawing.PageOf(line)` is the page a
  line prints on; the script parsed with `fountain.ParseLines`).
  `PDFWriter.Resume` / `cli.Options.Resume` (a `pdf.Resume`) draws the
  screenplay as it is now from such a start — refused with
  `pdf.ErrNotResumable` when the rows up to it changed — asking at each
  later page's start whether to go on (`Drawing.Next` is where it
  stopped); it makes no PDF, and reads only the fonts it sets.
  `PageStart.Same` tells that the pages drawn from two starts are the
  same (the same page number, the same carried over, the same script from
  there). `pdf.Reflow` makes a drawing again after an edit: from the page
  before the edited one (pagination looks ahead), stopping where a page
  starts as before, the old pages kept after it (their starts and lines
  moved), cancelled by its context between pages. `pdf.Redraw` draws the
  edited page alone, as if the pages after it started where they did (for
  a view to show at once). `DrawnPage.Equal` compares two pages' looks;
  `Rasterizer.Paint` paints any page in the drawing's fonts. A page can be
  started from when it is in the body and not in a dual dialogue, nor
  within a row that prints otherwise from its words (a heading, a row with
  a prefix or emphasis, a line reordered for its direction): on a made-up
  feature of 113 pages 109 can. Locked pages and revisions are drawn
  whole. Tested: from every start, the pages are the whole drawing's
  (default, CONTINUEDs with numbers, A4, Keep only, no pagination, colour
  bars with tint, markers over blocks, colour backgrounds, Hebrew); twelve
  edits in a row (a word, a line, a line deleted, a heading that moves
  the scene numbers after it, a paragraph that adds a page, a speaker's
  name deleted, a page's first line), each reflowed from the drawing
  before, are the whole drawing of the script as edited, and so is a
  heading's colour changed (bars, markers and backgrounds over its block); a word typed
  redraws its page in some 30 ms (the two fonts it reads are most of it),
  where the whole feature takes 400.

### Fixed
- A dual dialogue's opening row has its line (`fountain.ParseLines`): it
  had none.

## [1.24.0] - 2026-11-22

### Added
- **The PDF's pages as drawn, to show without a PDF reader.** The PDF
  writers draw through `pdf.Drawer`, the gofpdf calls they make (which
  `*gofpdf.Fpdf` satisfies); a `pdf.Recorder` forwards each to gofpdf and
  records each page's text runs (baseline, font, size, colour, the string
  as printed: after bidi, with the Hebrew presentation forms; alignment
  and cell margins resolved) and boxes (fills, borders, underlines, alpha
  and blend), in points. MultiCell and Write it runs itself over
  CellFormat, line by line as gofpdf does, so that it sees each line: the
  PDF is the same byte for byte (tested over every case below).
  `PDFWriter.Record` and `cli.Options.Record` give the `pdf.Drawing` in
  the same pass as the PDF (a PDF of revised pages only, only those
  pages); `PDFWriter.Render` gives the PDF's bytes; the reports have
  `DrawSheetsPDF`, `DrawOneLinerPDF`, `DrawDOODPDF`.
- **`pdf.Rasterizer`** paints a Drawing's pages with the embedded fonts
  (golang.org/x/image), a glyph at a time at gofpdf's advances, fills on
  whole pixels; the standard fonts, not embedded, in the Go fonts. Its
  pages match pdftoppm's of the PDF (ink within a pixel, colours) on 99.9%
  of the ink at worst, over the examples, the test inputs, Hebrew (A5
  too), the four colour styles with block, tint and patterns, revisions
  (marks, revised pages only, page colours) and the three reports; the
  standard fonts (Helvetica, Times), painted in the Go fonts, on 90%.

### Changed
- `pdf.Tree.PDF` is a `pdf.Drawer` (was `*gofpdf.Fpdf`).
- Parsing no longer sets `fountain.Scene` to the words it parsed with: two
  scripts parsed at once (a program making two PDFs) raced on it.
  `fountain.Scene` stays the English words, `CheckScene`'s default.
- The PDFs list their fonts in the order of their names (`pdf.NewFpdf`):
  the same script makes the same PDF, but for its date.

## [1.23.0] - 2026-11-21

### Changed
- **Pointed Hebrew prints with its points in place.** The PDF does no
  shaping, so the font's mark positioning is never applied and every point
  stood where its glyph draws it, the same on every letter: a shuruq's
  dot hid in the vav (and a dagesh in zayin, yod, final nun). A letter
  with points now prints as its Hebrew presentation form (U+FB1D–FB4F:
  letter + dagesh or mapiq, shin + shin or sin dot, shin + dagesh + dot,
  vav + holam, alef + patah/qamats, …) when the font has that glyph — in
  the embedded Courier Badi and in a font file given as the Font setting.
  The points are matched in any order; the form taking the most of them
  wins and the others follow it. The forms are composition exclusions, so
  NFC never makes them; the table is their canonical decompositions.
  Text copied from the PDF gives the presentation forms (gofpdf's
  ToUnicode maps each glyph to its own character); NFKD or NFD gives back
  letter and points.
- **Courier Badi 1.101** embedded: the shin dot over shin's right arm, the
  sin dot over the left, the holam male beside the vav's head instead of
  on its stem, also where the PDF prints them without a presentation form.

## [1.22.0] - 2026-11-21

### Added
- **`-strip`: a clean copy of a Fountain script** (`fountain.Strip`). It
  always takes out Accolade's data — its end blocks (Notes, Source,
  Adaptation, Production, Characters), the language line after them and
  the `[[from: …]]` source links, in a kept boneyard too — and, as a comma
  list says, more: `notes`, `boneyard` (as Parse reads one: from a line
  starting with `/*` to the line that closes it; an omitted scene's kept
  text too), `numbers`,
  `omitted` (the OMITTED headings with the scenes kept under them),
  `titlepage`, `outline` (sections and synopses), or the presets `clean`
  (Accolade's data only), `reading` (notes, outline) and `writer` (scene
  numbers, OMITTED); they add up (`writer,notes`). Fountain out (the
  default with `-strip`) is the text as it was, byte for byte where
  nothing went; other formats convert what is left. A line left with
  nothing goes, with a blank line where two would be left; a line that
  would read as another element gets its force mark. Never over the
  input. `fountain.StripOptions`, `StripKeys`, `StripPresets`,
  `ParseStrip`.
- **Accolade's end blocks in one place**: `fountain.EndBlocks` (the
  blocks a script ends with, from the notes back, in any order, and where
  the script proper ends), `EndBlockNames`, `EndBlockMarks` /
  `BlockMarks.At` (the plain scan Accolade used), `LanguageLine` and
  `IsSourceLink`. Accolade finds its blocks with them, so what counts as
  one is said once.

## [1.21.0] - 2026-11-21

### Added
- **The PDF prints right to left** (scripts that need no shaping:
  Hebrew). A line reads right to left by its own direction mark or first
  strong letter, a line with neither (`…`, `12.`) by its language's
  `[Directions]` (`pdf.PDFWriter.RTL`, set from `-scenein`). Its levels
  are resolved over the whole row by the Unicode bidi algorithm
  (go-text/typesetting's `bidi`, a new dependency, already Fyne's), each
  wrapped line reordered (L2) with brackets and `<>«»` mirrored, so mixed
  Hebrew/Latin lines and numbers read right both ways; a Latin line with
  Hebrew words in it keeps its side. Points stay with their letters (a
  point is reversed with its letter, and Courier Badi draws a point over
  the cell after it). A right-to-left line's element is mirrored: its
  margins swapped and its alignment turned (action and dialogue end at
  the right margin, a transition starts at the left, the scene numbers
  follow the heading), a speech's (MORE) on its side, a scene's
  CONTINUEDs mirrored, a dual dialogue whose first speaker reads right to
  left mirrored with that speaker on the right. Lines wrap where the
  pagination counts them, so pages, locks and scene lengths are the same
  in either direction (a speech broken after a sentence keeps its
  direction on the next page). Direction marks and other bidi controls
  on a reordered line set the order and print as nothing (Courier Badi
  gives them a blank cell). Scripts with no right-to-left text print as
  before (the examples' text, positions and page images unchanged). The
  page number, the revision marks and the color bar stay where they are.
  GPOS mark positioning is not applied: each point stands at its default
  place, so the shin and sin dots both sit over the letter's middle (the
  sin dot a little higher) and are hard to tell apart, a holam stands
  over the vav's stem, a dagesh in a vav (shuruk) is hidden in its
  stroke.

### Changed
- **`pdf.Unsupported` reports shaping, not direction**: its second result
  is true for letters that join (Unicode Joining_Type D, R or L, from
  ArabicShaping.txt: Arabic, Syriac, N'Ko, Mongolian…; `pdf/joining.go`,
  `go generate`), and `cli.PDFWarning` says those print unjoined. A
  Hebrew script no longer warns, so it makes its PDF natively.

## [1.20.0] - 2026-11-21

### Changed
- **Courier Badi 1.100** is the embedded font (Regular, Italic, Bold,
  Bold Italic): Hebrew letters, final forms, points and cantillation
  (from Cousine, fitted to Courier Badi's width), U+05EF and Bold
  anchors for the marks. Hebrew no longer counts as missing from the
  font in `pdf.Unsupported`; the PDF still warns that right-to-left
  text prints left to right (native PDF bidi comes next).

## [1.19.0] - 2026-11-21

### Changed
- **Fountain is read as the spec has it** on four points where Lexington
  read more loosely: a scene heading needs a blank line before it (a line
  starting with `INT.` right under action is action); so does a
  character cue (capitals right under action are action); a transition
  is in capitals, ends in `TO:` and has blank lines around it (`cut to:`,
  `... and DISSOLVE TO:` at the end of action are action); a line of two
  spaces (or more) within dialogue keeps the speech going, as a blank
  dialogue line (`lex.TypeDialog` with no text; the Fountain writer
  writes it as two spaces again, Final Draft as an empty Dialogue
  paragraph and back; PDF, HTML and DOCX print it as a blank line). Forced elements (`. @ > ! ~`) are unchanged, the
  scene words are still each language's from the configuration, the
  title page and the rest read as before. Over ~24,000 lines of real
  scripts, examples and documentation 13 lines read otherwise, nearly all
  where the old reading was wrong (dialogue starting "Open…" read as a
  heading through another language's word, "We CUT back to:" ending
  action read as a transition).
- **The Fountain writer writes spec-valid Fountain**: a heading or a
  name without a blank line before it gets its force mark (`.`, `@`), a
  transition that would not read as one bare gets `>`, action that would
  read as a heading `!`.

### Added
- **Scripts that relied on the old reading:** `fountain.ParseLoose` and
  `ParseLinesLoose` read as Lexington did before; `fountain.KeepLoose(text,
  scenes)` writes a script so that the spec reads it as the old reading
  did — a blank line before a heading or a name that had none (or its
  force mark, where a blank line would change the line before), `>` for
  a transition, a line of spaces that ended a speech emptied — and says
  in how many places (0, and the text unchanged, when both read it
  alike). Accolade's *Keep It As It Was* is this.
- **`-keeploose`** writes the Fountain input so (`-o`, or over the input
  with `-o ""`; CR LF line ends kept), and **`-loose`** reads it the old way for one conversion.

## [1.18.0] - 2026-11-20

### Added
- **A language's direction, as the last resort only**
  (`rules.TOMLConf.Directions`, `[Directions]` in the configuration:
  `"rtl"` or `"ltr"`; the default configuration has `ar` and `he` right
  to left, the rest left to right). `RTL(lang)` and `Direction(lang)` read
  it; a language a configuration does not name has the default's. A line takes it
  only when it has no direction of its own — no direction mark, no strong
  letter (`lex.OwnDirection`, `lex.LineRTL`): `…`, `2.`, a bare number.
  Every other line follows its own characters.
- **The HTML writer** (`HTMLWriter.RTL`, set by the command line from the
  script's language, `-scenein`) gives such a line `dir="rtl"` in a
  right-to-left language; the others keep `dir="auto"`.
- A language's direction travels with it: `Part` carries it (`"ltr"`
  too, the language in full), `With`, `Items`, `Of` and `Renamed` know it.

## [1.17.0] - 2026-11-20

### Added
- **A configuration that travels with a script** (`rules/layer.go`).
  `TOMLConf.Part(langs, sets)` is what a script in those languages, laid
  out with those element sets, uses (their scene words and matchups, the
  sets, the `Standard`); `Encode` writes a configuration as TOML (empty
  parts left out), `Decode` reads one from bytes; `With(layer)` lays one
  over another (the layer's languages, sets and Standard win; neither is
  changed). `Items`, `Of`, `Same` and `Renamed` list a configuration's
  languages, sets and Standard, take one out, compare and rename it: a
  program can copy a script's settings into its own without knowing the
  fields. A field added to `TOMLConf` travels by being added there.
- **`rules.WithPresetFiles(list, files)`:** format files given as text by
  key, as in a folder of `PresetsIn` (a Base among them resolved first).
- **`TOMLConf.WithPresets()`:** the presets among a configuration's
  element sets, the configuration itself unchanged.
- **`cli.Options.Conf`:** the settings themselves, in place of
  `ConfigFile`'s (a program with its own, layered ones).

### Changed
- `TOMLConf`'s fields are `omitempty` in TOML: an encoded part has only
  what it holds.

## [1.16.0] - 2026-11-20

### Added
- **`fountain.Force` and `fountain.Unforce`: a language's script as
  standard Fountain and back.** A script read with one language's scene
  words is a dialect of Fountain; `Force(text, from, to)` adds Fountain's
  force marks (`.` heading, `!` action, `@` character) to each line the
  words `to` would read as another element, deciding by parsing both ways
  line by line, the lines otherwise as written (no writer round trip,
  which would put headings in capitals and rewrite the title page).
  `Unforce` takes back exactly those marks: one the other words need too,
  or that the writer put where they need none, stays. Dialogue has no
  force mark: such a line stays as it is. Only the first line of a run that
  reads otherwise is marked before reading again, so a line that only
  followed a misread one gets none.
- **`Standard` in the configuration** (`rules.TOMLConf.Standard`,
  `StandardLanguage()`): the language whose scene words are standard
  Fountain's, `"en"` by default.

### Fixed
- The Fountain reader reads with the scene words it is given, also for
  telling a title page field from a scene heading, instead of the shared
  `fountain.Scene`, which it still sets for `CheckScene`'s callers: a
  script is read with its own words even while another is read in
  another language (the write to `fountain.Scene` itself is still shared).

## [1.15.0] - 2026-11-20

### Removed
- **v1.13.0's merged OMITTED form is no longer read.** `lex.OmittedRange`,
  `lex.SplitOmittedRanges`, `fountain.SplitOmitted`, the Fountain
  reader's splitting of `.OMITTED #12-14#` into its scenes, and
  `NumberOptions.Omitted` (NumberScenes/NumberLabels/Renumber reading
  "12-14" on an OMITTED heading as a run of numbers) are gone. Such a
  heading is now one scene labelled "12-14", a fixed label like any other
  dashed one: read, numbered and printed as written, never split, never
  renumbered or dropped, never a neighbour. Nobody used the form in
  production, and undoing it could break legitimate dashed labels.
  Printing a run of OMITTED scenes as one (`-mergeomitted`,
  `lex.MergeOmittedRuns`) stays: a print option, not a text form.

## [1.14.0] - 2026-11-20

### Changed
- **Scene numbers are labels.** The numbering engine (`NumberScenes`,
  `NumberLabels`, `SceneNumberBetween`, `Renumber`) reads one scheme: a
  whole number (no leading zero) with letters after it (10A, 10AA, 10aA)
  or capitals before it (A11, AB11, A11B); `lex.InNumberScheme` tells.
  Every other label (Fountain's I-1-A, 1-A, 1., 1.1, PROLOGUE, 01, 10a,
  Storyboarder's 3-x2k9q) is fixed: never renumbered (by any strategy,
  OMITTED or not), never given to another scene, never a neighbour (the
  nearest scheme numbers are).
- **No ranges as scene numbers.** v1.13.0's `.OMITTED #12-14#` form is
  superseded: the text keeps one `.OMITTED #n#` a scene. `OmittedMerge`,
  `Renumbered.Merged`, `NumberRange` and `CompareNumbers` are gone.
  An old merged heading (`lex.OmittedRange`: an OMITTED heading, both
  ends scheme numbers) is read as its scenes when Fountain is parsed
  (`lex.SplitOmittedRanges`: one heading a `/* Omitted n` block, its first
  and last kept), and `fountain.SplitOmitted` rewrites it in the text;
  until then locked numbering never gives a number inside it.
- **Number lists by the script's order** (`lex.ParseNumberSet(s, labels)`):
  a range X-Y is every scene from the one labelled X to the one labelled Y
  as they appear, whatever their labels ("4-2" where 4 comes first);
  Y before X is an error, not swapped. Ranges join with "–", "..", "…"
  or a spaced " - "; a lone "-" only where both sides are labels of the
  script and it splits one way. `Has` takes a scene index; `Unknown`,
  `Errors` and `Read` say how the list was read. `RenumberOptions.Reserved`
  are labels only.

### New Features
- **OMITTED runs printed as one** (`lex.MergeOmittedRuns`,
  `pdf.PDFWriter.MergeOmitted`, `cli.Options.MergeOmitted`,
  `-mergeomitted`): consecutive OMITTED headings print as one
  `12-14 OMITTED 12-14` line in PDF, HTML, DOCX, ODT and the rest, its
  pages, lock and measures alike (`lex.OmittedRunSizes` gives the
  measures back to each heading); FDX, Fountain and lex keep one heading
  a number.

### Fixes
- A long scene number in the PDF's right margin (a run printed as one,
  `I-1-A–I-1-C`) is moved in to end a quarter inch before the page's
  edge instead of running off it.

## [1.13.0] - 2026-11-20

### New Features
- **Renumbering strategies** (`lex.Renumber`, `lex.RenumberOptions`): the
  scenes that get a new number (`Free`; the others keep theirs), letters
  folded or kept (10, 10A, 11 → 9, 9A, 10), OMITTED dropped, kept or
  merged (`OmittedDrop`, `OmittedKeep`, `OmittedMerge`; never a range
  holding another scene's number), reserved numbers never given (a range
  reserves its whole numbers, its letters stay free). Free scenes count on from the pinned scene before them, and
  get a letter between their neighbours where a pinned number forces it.
- **Ranges of scene numbers**: `.OMITTED #12-14#` for a run of omitted
  scenes (`lex.NumberRange`, `lex.CompareNumbers`); prints as
  `12-14 OMITTED 12-14`, FDX `Number="12-14"`. Locked numbering never gives
  a number inside a range, and takes a range as a neighbour (its last
  before, its first after). `fountain.SplitOmitted` makes a merged run one
  OMITTED heading a block again.
- **Number lists** (`lex.ParseNumberSet`): `5, 12A, 20-24`, a range for
  every number from its first to its last.

### Fixes
- Locked numbering looks for letters up to two more than its neighbours
  have, then takes the next number past those taken, rather than looking
  for ever where a range takes every number between two scenes.

## [1.12.0] - 2026-11-20

### New Features
- **Strips** (`Report.Strips`, `report.StripColour`): each scene's strip,
  INT/EXT (by the language's place words: EXT., INT./EXT. and EST. are
  outside) and day or night (NIGHT, EVENING, DUSK … in the known
  languages; CONTINUOUS and LATER take the scene before's), coloured as the
  generic stripboard convention has it (white INT. DAY, yellow EXT. DAY,
  blue INT. NIGHT, green EXT. NIGHT: Wikipedia's "Production board",
  StudioBinder), with its cast by number.
- **The shooting schedule's reports** (`report.Schedule`, `report.Day`):
  the one-liner (`Report.OneLinerTable`, `report.WriteOneLinerPDF`: each
  day's head, its strips in their colours, the day break with its total in
  eighths) and the Day Out of Days (`Report.DOOD`, `Report.DOODTable`,
  `report.WriteDOODPDF`: SW, W, WF, SWF and H as Movie Magic Scheduling
  codes them, days worked and held, start and finish), as CSV (stable
  layouts, golden files) and PDF.
- **Shoot days as iCalendar** (`report.WriteICS`): an event a dated day
  (from the call for 12 hours, floating local time; a whole day without a
  call), the scenes in the description, the notes as its location; RFC
  5545 folding and escaping.

## [1.11.0] - 2026-11-20

### New Features
- **Breakdown categories** (`lex.TagCategories`, `lex.TagCategoryOf`):
  Final Draft's tag categories as Final Draft 13 writes them (Ids, names,
  numbers; Movie Magic's names), with the colours Final Draft (a Version 5
  file) and Fade In's OSF 4.0 share; older names, Ids and Beat's keys read
  as the same categories.
- **FDX tags** (`FDXWriter.Tags`, `FDXWriter.LineTags`, `fdx.ParseTags`):
  `<TagData>` (categories, definitions, tags) and `TagNumber` on the
  tagged words' runs, as Beat writes them; read back with the words and
  their place in the line (`lex.LineTag`, `lex.TagPlain`, `lex.TagIndex`).
  Movie Magic Scheduling reads only headings and speaking characters from
  an FDX (its documentation); the tags are for Final Draft and the others.
- **Scene lengths in FDX** (`FDXWriter.Scenes`, `cli.Options.SceneLengths`,
  `-lengths`): each heading's `SceneProperties Page` and `Length` in
  eighths, as the PDF prints them.
- **Breakdown sheets and element reports** (`report.Breakdown`,
  `Report.Sheets`, `Breakdown.SheetTable`, `Report.ElementTable`,
  `report.WriteSheetsPDF`): a sheet per scene (number, INT/EXT, location,
  time, page, eighths, synopsis, cast by number, elements by category) as
  CSV and as a PDF in the classic layout; each element with its scenes.
  `Scene.Synopsis` is the scene's first synopsis.

## [1.10.0] - 2026-11-20

### New Features
- **Locked pages and A-pages** (`lex.PageLock`, `lex.LockedPage`,
  `pdf.PDFWriter.Lock`): once a script goes out, each page keeps its
  number and its first line. Text that grows past a locked page goes onto
  A-pages, named as A-scenes are (`lex.PageLabelBetween`: 12A, 12B; 12AA
  between 12A and 12B; 12aA between 12 and 12A, as Final Draft writes it);
  text that shrinks leaves the page short; a page whose text is gone gives
  its number to the page before ("12-13", as Scripto and Final Draft do).
  Pages after the last locked one count on (121). A page is anchored by
  words, not offsets: the scene it starts in, its first words and the words
  before it (`lex.PageAnchor(s)`, `lex.LocatePages`), so edits elsewhere,
  in any program, do not move it; it is found by its first words, else
  after the words before it (its first line edited), else it is gone.
  `pdf.PDFWriter.LockPages` locks the pages as printed (with a lock:
  locked again, its A-pages kept, Final Draft's Lock A Pages);
  `pdf.PDFWriter.Pages` lists the pages with their numbers and revisions.
  A lock carries its paper and CONTINUEDs, and the writer prints a locked
  script so. `PageLock.Text` / `lex.ParsePageLock` are its text form
  (`pages: locked, letter` and a line per page).
- **Revised pages with locks**: a changed page's A-pages are revised
  pages too, numbered so ("12A" in the header and in revised pages only);
  so is a "12-13" page, and a page before one whose first line is marked
  (a deletion at its foot).
- **Scene CONTINUEDs** (`pdf.PDFWriter.Continueds`, `-continueds`):
  "(CONTINUED)" under a page's last line when its scene goes on, and
  "CONTINUED:" (then "CONTINUED: (2)" …) at the next page's top, with the
  scene's number in both margins. A page keeps its last line for it.
- **Page numbers** are printed without a title page too (from the second
  page on), and a page no longer starts with a blank line.
- **FDX `<LockedPages>`**: `FDXWriter.Lock` writes each page found at its
  `Position` (characters of the text runs plus one per paragraph end, as
  Final Draft's own file has them; `LockLevel` and `LevelIndex` for an
  A-page are a guess); `fdx.ParseLockedPages` reads them back as anchors.
- **Command line**: `-lockpages` writes the lock of the script's pages
  (as printed; with `-lock`, locked again), `-lock file` keeps them in
  the PDF and the FDX. Programs: `cli.Options.Lock`, `.Continueds`,
  `cli.LockPages` and `cli.Pages` (the pages as the options print them).

## [1.9.0] - 2026-11-20

### New Features
- **Production revisions** (`lex.Line.Revision`, `lex.Revisions`,
  `lex.RevisionSet`): a line's revision set, printed in the PDF as an
  asterisk at the right margin (7.75" on Letter, as Final Draft; right of a
  numbered heading's number) on every line it prints on, and the changed
  pages' header on the page number's line ("Blue Revision – 20/11/26";
  `Revisions.Header` with `{set}` and `{date}`, `DateLayout`).
  `Revisions.PagesOnly` writes only the changed pages, numbered as in the
  whole script (`pdf.PDFWriter.RevisedPages` lists them;
  `pdf.ErrNoRevisedPages` when there are none); `Revisions.PageColors`
  tints them in their set's paper colour. `cli.Options.Revisions` passes
  them to the PDF and FDX writers.
- **The revision colours** in the WGA's order (`lex.RevisionName`,
  `lex.RevisionIndex`, `lex.RevisionColor`, `lex.RevisionPaper`,
  `lex.RevisionInk`): White, Blue, Pink, Yellow, Green, Goldenrod, Buff,
  Salmon, Cherry, then Second Blue … Second Cherry, Third Blue
  (Quote-Unquote's "The WGA script revision order"; Final Draft's knowledge
  base "Per the WGA west…", seen as a search snippet only).
- **FDX revisions**: `FDXWriter.Revisions` writes `<Revisions>` (Final
  Draft's attributes, its paper colours, a set named "Blue Rev. 20/11/26")
  and each revised paragraph's runs' `RevisionID`; no `<DeletedText>`.
  `fdx.ParseRevisions` reads a line's set from its runs' `RevisionID` (the
  latest) or a `<DeletedTextLocation>` in it (its Offset counts the text
  runs' characters and one per paragraph end), and the sets the text uses
  ("Blue Rev. (mm/dd/yy)" read as Blue).
- **`fountain.ParseLines`**: Parse with each row's `lex.Line.Source`, the
  text's line it was read from, so that what a caller knows per line (a
  revision) can go on the rows.

## [1.8.0] - 2026-11-20

### New Features
- **Page eighths** (`lex.Eighths`, `lex.EighthsOf`): a length of script in
  eighths of a page, written as productions write it (`4/8`, `1`,
  `1 3/8`, never reduced): to the nearest eighth, and at least one.
- **Scenes measured as printed** (`pdf.PDFWriter.Measure`, `pdf.Measure`):
  each scene's page and length, laid out as the PDF prints it (its rules,
  paper and pagination; nothing is written). A scene runs from its
  heading to the next one's; the room the pagination leaves at a page's
  foot is the scene's before it, the rest of a page after a forced break
  (`===`) no one's.
- **Production reports** (the `report` package, `cli.Report`, `-report`):
  scenes (number, heading with INT/EXT, location and time apart, page,
  eighths, who speaks, OMITTED kept as such), locations (their scenes,
  INT/EXT, times, eighths), characters (scenes, first and last, speeches,
  words, eighths; other names merged with `report.Options.Aliases`) and
  the cast list numbered by size (`Report.Cast`). Each is a `Table`,
  written as CSV in a fixed layout (`report.SceneColumns`, ...: a header
  row of the columns' keys, lists joined with `; `, CRLF) or as an HTML
  page to print (`report.WriteHTML`).

## [1.7.0] - 2026-11-20

### New Features
- **Scene numbers for a locked script** (`lex.NumberScenes`,
  `lex.NumberLabels`, `lex.SceneNumberBetween`, `-number`,
  `cli.Options.Number`): number the scenes without a number, on from the
  last whole number (`count`, what Accolade's export did), or keeping
  every number there is, as a shooting script must. A scene between 10
  and 11 is then 10A, the next 10B, one between 10A and 10B 10AA, and
  between 10 and 10A 10aA (`lex.NumberAfter`, the default, Final Draft's
  form); or A11, B11, AB11 between A11 and B11, AA11 between 10 and A11
  (`lex.NumberBefore`, Movie Magic Screenwriter's "flipped"). A scene
  before the first is A1, one after the last the next number, and no
  number is given twice (OMITTED scenes keep theirs).
  `lex.WithSceneNumber` puts `#n#` in a heading, before its notes.
- **Omitted scenes** (`fountain.OmitScene`, `fountain.RestoreScene`,
  `lex.OmittedNumber`): the heading becomes `.OMITTED #12#` and the scene
  goes into a `/* Omitted 12 … */` boneyard under it, to come back whole.
  FDX writes it as a Scene Heading `OMITTED` with `Number="12"`.

### Fixed
- FDX wrote Fountain's boneyard (`/* … */`, notes blocks too) as General
  paragraphs, which Final Draft prints. It is left out now, as in print.

## [1.6.0] - 2026-11-19

### New Features
- **Text color over the whole block** (`-colorstyle text -colorscope block`,
  `text+block`): a scene's or section's lines in its color, not only its
  heading, in HTML, PDF, DOCX and ODT.
- **Page breaks as screenplay software makes them** (`-pagination`,
  `rules.Pagination`, `cli.Options.Pagination`; on by default): scene
  headings, sections, character names and parentheticals are never the
  last thing on a page and keep the first two lines of what follows; a
  transition never starts a page; dual dialogue is never broken; a
  paragraph keeps two lines on each side of a break (widow/orphan
  control); in the PDF a speech breaks after a sentence with `(MORE)` and
  `NAME (CONT'D)`. Word gets keepNext/keepLines/widowControl, Writer
  keep-with-next/keep-together/widows/orphans, printed HTML
  break-after/break-inside/orphans/widows. `-pagination none` (or a
  hidden `pagination` rule) prints as before; `keep`, `widows` and `more`
  can be chosen apart.
- `pdfin.Pages`: the text lines of each page of a PDF, where printed.
- **PDF as prose** (`pdfin.ReadProse`, `pdfin.ReadProseFile`): a story,
  article or book read as running text, not as a screenplay, OCR included.
  Lines wrapped by the page become paragraphs again (a hyphen-broken word
  joined), headings are told by their size or a bold line of their own,
  bulleted and numbered lists kept, page numbers and running headers and
  footers left out (a chapter's number in large or bold type is kept). In
  scans, a line's size is Tesseract's line height (hOCR `x_size`).
  `Prose.Markdown` writes it as Markdown.

### Fixed
- Text in the PDF's standard fonts (Times, Helvetica), which need not
  give their glyphs' widths, was measured at Courier's: lines seemed to
  end too far right. Their widths come from gofpdf's metrics now.
- A dot in a folder's name no longer reads as a scene language: the
  formats and languages come from the file's own name
  (`script.en.fountain`), not its path. Scene headings in such folders
  were read as action.
- A scene heading, character name or parenthetical could be the last line
  of a PDF page; in docx and odt the heading kept only with the blank
  paragraph after it.

## [1.5.1] - 2026-11-15

### Fixed
- **Colour bands and bars over every element**: the background band and the
  bar were placed by the action's margins only, so in formats that put names
  or dialogue further out (Inverse, the radio and stage play formats) text
  stood outside the band and left of the bar. They now span the leftmost to
  the rightmost margin of the elements.

## [1.5.0] - 2026-11-15

### New Features
- **Color blocks apart, and patterns** (`-colorpatterns`, `+patterns`):
  a gap (the blank line) between two color blocks, also of the same
  color, in every format (`lex.ColorBlocks`, `Line.Block`); each of
  Beat's twelve colors' bars in a pattern of its own, others by a hash
  (`lex.BarPattern`), Word's and ODF's nearest border styles in docx
  and odt.
- **Color blocks** (`-colorscope heading|block`, `-colortint`; schemes
  such as `marker+block`, `background+block`, `line+tint`): a marker or
  background over the whole scene, or section, with the color, page by
  page, and a light tint under a line's block, lighter than a background
  but as readable (`lex.ColorScheme`, `lex.ColorTint`).
- **Color styles** (`-colorstyle line|marker|background|text`, the
  `notecolors` rule's `Style`): a bar beside the scene down every page
  (the default), a marker behind the heading, a band across it, or the
  text. Colors on sections color their scenes. Tints and text colors
  keep WCAG contrast (`lex.ColorFor`): 7:1 for black text on a tint,
  4.5:1 for colored text, 3:1 for the bar.
- **Colors** (`-colors`, a set's `notecolors` rule; off by default):
  scene headings and sections in the color their notes give them, as
  Beat reads and shows them, in PDF, HTML, DOCX and ODT. FDX reads and
  writes Final Draft's scene color (SceneProperties Color).
- **Tags** (`-tag`, `lex.FilterTags`): only the scenes and sections
  with a note such as `[[London]]` (or a color), with all under them.
- **Sides** (`-character NAME -sides full|cue|isolated`, `-cuewords`,
  `lex.Sides`): a character's scenes, their speeches after their cues,
  or their speeches only.
- **Layout** (`layout` package): a screenplay laid out as printed lines,
  for front-ends that draw it themselves (Accolade's preview, a
  terminal): each line with its column and width in characters (Courier,
  ten to the inch, from the action's left margin), its alignment, and
  its text as styled spans (Fountain's bold, italic and underline); page
  breaks; the title page's title block and meta block; dual dialogue as
  two columns. The margins, alignment, style, prefix, postfix and hidden
  elements come from the same rules as the PDF writer.
  `Line.Padded()` gives the line as fixed-width text.
- **Presets** for other kinds of scripts, with `-e`: `stageplay` and
  `stageplay-uk`, `musical`, `radio` (BBC radio drama, hoorspel),
  `comic` (full script), `bd` (bande dessinée), `transcript`, and
  `inverse`, the "Character: text" layout from 2022. They need no
  configuration file (one can still override them by name); `-presets`
  lists them, `rules.Presets` gives them to programs. Each is a small
  TOML file in `rules/presets`. docs/presets.md describes them and how
  to write each kind of script, with examples in `examples/` (also a
  TV episode).
- **PDF input** (`pdfin` package, `-from pdf` or a `.pdf` input): a
  printed screenplay read back into a script, from Lexington, Final
  Draft, Highland, Fade In, Word or LibreOffice PDFs. The elements are
  told apart by their indents from the action's margin (dialogue,
  parentheticals, names, transitions at the right, centred text), blank
  lines by the gaps, wrapped lines joined; dual dialogue, scene numbers
  in the margins, the title page and forced page breaks are recognised;
  page numbers, (MORE), CONTINUED and the repeated NAME (CONT'D) at page
  breaks are dropped. Scanned scripts are read with OCR
  (`pdfin.Options.OCR`, hOCR in): the page images (JPEG, fax, plain
  pixels) go to tesseract when it is installed (`pdfin.Tesseract`, the
  command line uses it), or to any other OCR, such as the built-in
  WebAssembly one of the `ocrwasm` module. Scans in JBIG2 (most
  scanned PDFs) are decoded by a pure Go port of pdf.js's decoder
  (`internal/jbig2`, Apache 2.0), checked pixel for pixel against
  poppler and against the SerenityOS conformance files.
  The PDF reading is github.com/ledongthuc/pdf, vendored in
  internal/pdf with fixes: fonts that map the code 0x0A, 40-bit RC4
  encryption (old PDFs that only restrict copying), text drawn in form
  XObjects. A page that cannot be read is left out (and reported)
  instead of failing the import; running headers and footers are
  dropped.
- The **Fountain writer** keeps dual dialogue (`^`), centred text
  (`>...<`) and transitions that need `>`; dual dialogue lost its `^`
  and gained blank lines.
- **DOCX and ODT** written natively (`office` package), no pandoc
  needed: every element a named paragraph style (Scene Heading,
  Character, Dialogue, ...) for easy restyling in Word or LibreOffice,
  the rules' margins, alignment and styles, scene numbers at the right
  margin, page numbers from the first page after the title page, dual
  dialogue as a borderless table. `-page letter|a4|a5` sets the paper;
  a preset can suggest one (the musical: A5, a folded booklet), and
  positions scale with the page's width. The PDF takes `-page` too
  (`PDFWriter.Page`).
- `layout.Paragraphs`: the printed elements before they are broken into
  lines, for writers that leave that to a word processor.
- Toki Pona scene headings (`tok`).

### Fixed
- **Hidden lines leave no blank lines**: sections, synopses, the
  boneyard and notes, where a format does not print them, are "ignored
  completely" as Fountain has it: blank, section, blank prints one blank
  line, a run of them the same, none at the top of the script or a page
  (`lex.Printable` takes the format's `hides`, `rules.Set.Hides`).
  Formats that print sections keep them and their blank lines.
- **Color bars beside text only**: a block's bar, band or marker is
  drawn on a page from its first line of text there to its last, never
  on into blank lines at a page's foot or top, nor as a stub beside
  nothing; in the PDF following where the text lands (it may break over
  pages), in HTML, DOCX and ODT none on blank lines at a block's or a
  page's edge (`lex.TrimBlocks`).
- **Emphasis** follows fountain.io exactly, in every writer, through one
  reader (`lex.Emphasis`): bold, italics and underlining mix and nest
  (`_**THE END**_`), `\*` is an asterisk, a marker with a space on its
  inner side is text (`He dialed *69 and then *23`), nothing goes over
  a line break, and an underscore within a word is text. The PDF no
  longer reads a `<` in emphasised text as a tag.
- **FDX** is read as Final Draft shows it: in capitals where it says
  AllCaps (`edward (v.O.)` is `EDWARD (V.O.)`), with scene numbers
  (`#12A#`), script notes and hidden text as Fountain notes, Final
  Draft 13's outline, summaries and notes as sections, synopses and
  notes, act breaks centred. Literal asterisks and underscores are
  escaped. Written FDX has scene numbers, the paragraph types' settings
  and notes as script notes.
- **Fountain notes** (`[[...]]`) are never printed any more, in a line
  (a heading, action, dialogue, a section, a synopsis) or on a line of
  their own, over several lines too (an unclosed `[[` is left as it
  is). They stay in the text: Fountain and lex written back keep them.
  `lex.StripNotes` takes them out, every writer prints through
  `lex.Printable`, and `lex.SceneNumber` and `lex.SectionText` leave
  them out, so `INT. HOUSE - DAY [[red]] #12#` is still scene 12.
  `lex.NoteColor` gives a heading's, section's or synopsis's color the
  way Beat reads it (`[[COLOR BLUE]]`, `[[red]]`, `[[#3366ff]]`).
  Lines of notes print only with a `printnotes` rule; the old `note`
  rule is gone from the defaults. Fountain written back now keeps the
  `=` of a synopsis, and Markdown no longer prints the boneyard.
- **Dual dialogue** in PDFs was printed too far left: the dialogue of
  the left column started at 1" from the page's edge, left of the 1.5"
  margin. The columns are now those of afterwriting, Better Fountain and
  screenplain: 2.5" wide at 2" and 5", with the dual rules' left
  margins counted from 1" (dialogue at the column's edge, paren 0.3",
  speaker 0.5" in). Lines wrap within their column (the speaker and
  paren no longer run 0.3-0.5" past it, and styled lines no longer wrap
  at the page's margin across the other column), and the block is
  followed by the usual blank line only.
- **Scene numbers** (`INT. HOUSE - DAY #1A#`) are printed in both
  margins of the PDF, as in other screenwriting software, instead of as
  part of the heading; the layout has them as `Line.SceneNumber`.
- **Sections** print without their `#`s.
- A section or forced scene heading with a colon right after the title
  page (`# Part 1: the kitchen`) was taken for a title page field.
- Fountain's **boneyard** (`/* ... */` on lines of their own) was
  printed as action. It is now kept as `boneyard` lines, written back by
  the Fountain writer and hidden by the others.
- An all-caps line in a speech (`GOTCHA!`, `KRAKOOM!`) was taken for
  a new character instead of dialogue.
- The layout counts from the set's leftmost margin, so elements left of
  the action's (radio's names) no longer give negative indents.
- An unknown `-e` set is an error instead of an empty PDF.
- **Fonts** in the PDF: the rules' `Font` was ignored (always Courier).
  Now Helvetica (Arial), Times and Courier name the PDF's standard
  fonts, for Western European text (a line with other characters stays
  in Courier Badi), and a `.ttf`/`.otf` path loads that font with its
  -Bold/-Italic/-BoldItalic siblings. The default lyrics are in
  Helvetica, as the default rules always had it.

## [1.4.0] - 2026-10-03

### New Features
- **Real bold in PDFs**: the font package now bundles Courier Badi Bold and
  Bold Italic (`font.CourierBadiBold`, `font.CourierBadiBoldItalic`), so
  scene headings and other bold text are bold instead of regular.

### Changed
- Courier Badi updated to v1.010 for all four styles (same metrics,
  13 more glyphs, smaller files).

## [1.3.0] - 2026-10-03

### New Features
- **FDX writer**: Final Draft documents now have `DocumentType="Script"`, a
  `<TitlePage>` (title, credit and author centred, other fields below),
  `<DualDialogue>` for dual dialogue, Final Draft style names
  (`Italic`, `Bold+Italic`), `Alignment="Center"`, page breaks
  (`StartsNewPage`) and `Lyrics` paragraphs. Blank lines between blocks no
  longer become empty paragraphs; extra blank lines are kept. The default
  output is written by the XML encoder; custom templates still work.
- **FDX reader**: `fdx.ParseWithError` reports invalid files (the CLI now
  says so instead of writing an empty script); the title page, dual
  dialogue, bold/italic/underline, centred text, page breaks and lyrics are
  read back, and blank lines are added between blocks for Fountain output.
  Fountain -> FDX -> Fountain round trips are tested on all test scripts.

### Bug Fixes
- **Fountain title page**: `FADE IN:` after the title page or opening a
  script is no longer dropped as an empty title field; a scene heading with
  a colon no longer starts a title page; indented lines continue a field's
  value (multi-line Title, Contact); leading blank lines no longer make an
  empty first page.
- **Fountain parser**: indented parentheticals are parentheticals, not
  dialogue; indented forced transitions and centred text (`> FADE OUT.`)
  are recognised; `NAME ^` pairs only with the dialogue block directly
  before it.
- **PDF**: title page fields other than title, credit and author (Contact,
  Draft date, ...) are printed instead of hidden.
- **HTML**: script text is escaped (a `<` or `&` broke the page); the whole
  title page is shown; no empty page after the title page.

## [1.2.1] - 2025-07-09

### Bug Fixes
- **Title Page Processing**: Fixed title page element processing to work without explicit TypeTitlePage marker
  - Title and author metadata now correctly extracted for epub/pandoc output from all fountain files
  - Added support for additional title page elements: Source, Contact, Draft date, Notes, Copyright
  - Removed dependency on inTitlePage state that was preventing some fountain files from working correctly
  - Ensures proper metadata extraction for pandoc-based outputs (epub, mobi, docx, etc.)

## [1.2.0] - 2025-07-09

### New Features
- **Enhanced Markdown Writer**: Improved dialogue block formatting with blockquote markers
  - Dialogue elements (speaker names, dialogue lines, parentheticals) are now grouped in blockquotes
  - Action lines remain separate from dialogue blocks for better visual distinction
  - Uses `> ` prefix for all dialogue elements creating clear visual hierarchy

### Bug Fixes
- **Dual Dialogue HTML**: Fixed width styling in dual dialogue HTML output (removed double %% in CSS)

### Testing
- **Complete Test Coverage**: Added comprehensive test suite for markdown writer
  - Tests for dialogue block formatting, dual dialogue, inline markup processing
  - Edge case handling for empty screenplays, title pages, and special elements
  - 100% test coverage for all markdown writer functionality

## [1.1.0] - 2025-07-06

### Major Features
- **Complete Inline Markup Support**: Fixed and enhanced inline formatting across all output formats
  - Fountain-style markup (`**bold**`, `*italic*`, `_underline_`, `***bold-italic***`) now works consistently
  - Fixed critical regex capture group issue that was preventing markup conversion
  - All output formats (HTML, LaTeX, PDF, Markdown, FDX) now properly process inline formatting

### New Features
- **FDX Inline Formatting**: Added complete inline markup support for Final Draft XML format
  - Bold text: `**bold**` → `<Text Style="Bold">bold</Text>`
  - Italic text: `*italic*` → `<Text AdornmentStyle="-1">italic</Text>`
  - Underline text: `_underline_` → `<Text Style="Underline">underline</Text>`
  - Multiple Text elements for complex formatting within paragraphs

### Fixed
- **Regex Capture Groups**: Changed all `$1` references to `${1}` in regex replacements
  - LaTeX Writer: Now generates proper LaTeX commands (`\textbf{}`, `\textit{}`, `\underline{}`)
  - HTML Writer: Now generates proper HTML tags (`<b>`, `<i>`, `<u>`)
  - PDF Writer: Now processes HTML-style markup correctly
  - Markdown Writer: Now preserves Markdown formatting with HTML fallback for underline
- **FDX Writer**: Previously showed raw fountain markup, now generates proper Final Draft styling
- **Template Processing**: Fixed placeholder approach in LaTeX to prevent conflicts with escaping

### Enhanced
- **Code Quality**: Refactored complex functions to reduce cyclomatic complexity
- **Linting**: Fixed all linting issues including line length and complexity warnings
- **Testing**: Comprehensive testing across all output formats with various markup combinations

### Technical Improvements
- Consistent inline markup processing across all writers
- Proper XML attribute handling in FDX format
- Enhanced template readability with proper line breaks
- Better error handling and code organization

## [1.0.5] - 2025-07-05

### Fixed
- **HTML Template Issues**: Fixed whitespace control and unknown element handling
  - Added proper whitespace control using `{{- .Contents -}}` for all content elements
  - Unknown elements are now properly ignored instead of displaying debug information
  - Improved HTML output readability with strategic newlines for easier debugging
- **Template Consistency**: HTML template now follows same patterns as LaTeX template fixes
- **Debug Output**: Enhanced HTML template structure for better debugging experience

### Technical Improvements
- Cleaner HTML output with proper line breaks and formatting
- Consistent whitespace handling across all HTML elements
- Better template debugging capabilities without affecting functionality
- All existing tests continue to pass with no functionality changes

## [1.0.2] - 2024-01-06

### Fixed
- **Go Version Compatibility**: Updated from Go 1.24 to Go 1.23 for better ecosystem compatibility
- **Code Quality Issues**: Fixed all golangci-lint errors and warnings
  - Resolved 18 errcheck issues by properly handling error return values
  - Fixed 7 staticcheck issues by using switch statements instead of if-else chains
  - Removed 1 unused function from fountain/parse.go
- **Error Handling**: Improved error handling in deferred file operations
- **CI/CD Compatibility**: Updated GitHub Actions workflows to use Go 1.23

### Technical Improvements
- Enhanced golangci-lint configuration for modern linter versions
- Better error propagation in temporary file handling
- Improved code maintainability with proper error checking
- All tests continue to pass with no functionality changes

## [1.0.1] - 2024-01-06

### Changed
- **Code Quality**: Significantly reduced cyclomatic complexity across the codebase
  - Refactored `main()` function from complexity 33 to <10 by breaking into focused functions
  - Refactored `fountain.Parse()` from complexity 25 to <10 using state-based approach
  - Refactored `fountain.Write()` from complexity 21 to <10 using helper functions
  - Improved code maintainability and readability without changing functionality
- **Function Organization**: Split large functions into smaller, single-purpose functions
  - `parseFlags()`, `setupIO()`, `parseInput()`, `convertOutput()` for main functionality
  - State-based parsing with `ParseState` struct for fountain parsing
  - Helper functions for each output type in fountain writing

### Technical Improvements
- Better separation of concerns with focused, testable functions
- Improved error handling with clearer error propagation
- Enhanced code structure following Go best practices
- All existing functionality preserved with 100% test compatibility

### Fixed
- **Go Report Card**: Addressed gofmt complexity warnings
- **Code Maintainability**: Reduced technical debt from high-complexity functions

## [1.0.0] - 2024-01-06

### Added
- **Dual Dialogue Support**: Complete implementation of side-by-side dual dialogue formatting
  - PDF output with proper column positioning using industry standards
  - HTML output with table-based dual dialogue structure
  - Support for parentheticals within dual dialogue
  - Multiple dual dialogue blocks within a single screenplay
- **Modern Go Features**: Updated to Go 1.24 with modern language features
  - Generic utility functions (Filter, Map, Find, Contains, Unique, GroupBy)
  - Type aliases and constants for better code readability
  - Enhanced error handling with better context and wrapping
  - Context support for graceful shutdown
- **Enhanced Output Formats**:
  - HTML-to-PDF conversion via wkhtmltopdf
  - LaTeX-to-PDF conversion via pdflatex/xelatex/lualatex
  - Configurable HTML writer with industry-standard margins
  - Improved LaTeX writer with dual dialogue support
- **Font Management**: Modern font loading using Go's embed directive
- **Configuration System**: Enhanced TOML configuration with validation
- **Version Information**: Added `-version` flag to display build information
- **GitHub Workflows**: CI/CD pipelines for testing and releasing

### Fixed
- **Dual Dialogue Rendering**: Fixed overlapping columns in PDF output
- **Title Page Detection**: Proper handling of files with and without title pages
- **Scene Heading Parsing**: Improved scene detection logic using generic utilities
- **Error Handling**: Better error messages with context throughout the application
- **Memory Management**: Fixed slice allocation issues in generic utilities

### Changed
- **Go Version**: Updated minimum requirement to Go 1.24
- **Dependencies**: Updated all dependencies to latest versions
- **Code Structure**: Modernized codebase with generics and improved patterns
- **Testing**: Enhanced test coverage with comprehensive dual dialogue tests
- **Documentation**: Updated README with improved installation and usage instructions

### Removed
- **Deprecated Code**: Removed old bindata.go in favor of embed.go
- **Legacy Patterns**: Replaced outdated error handling patterns

### Technical Improvements
- Industry-standard dual dialogue column positioning (left: 1.5"-3.5", right: 4.5"-6.5")
- Proper X/Y coordinate positioning instead of margin manipulation in PDF output
- Type-safe configuration handling with validation
- Context-aware operations with signal handling
- Comprehensive test suite with 100% coverage for critical functionality

### Performance
- Optimized dual dialogue buffer handling using generic utilities
- Improved error propagation with proper error wrapping
- Enhanced template rendering with better error context

---

This release represents the first stable version of Lexington with complete dual dialogue support and modern Go features. The application now meets professional screenplay formatting standards and provides a solid foundation for future enhancements.