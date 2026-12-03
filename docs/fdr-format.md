# Final Draft 5–7's file format (.fdr, .fdt)

Final Draft saved its scripts as `.fdr` and its templates ("stationery") as
`.fdt` up to version 7; version 8 (2009) moved to the XML of `.fdx`. Final
Draft 8 and later still open `.fdr` and convert it, Final Draft 10 and later
no longer save it. The format was never published. This is what Lexington's
reader (package `fdr`) knows of it, from the files listed under
[Sources](#sources); everything here was worked out from those files' bytes.
What is marked *inferred* was not seen working in a file; what is under
[Unknown](#unknown) is not known.

All numbers are big-endian. Offsets count from 0.

## The file

```
FD FD FD FD                     magic
u32                             offset of the first tagged table (FFFFFFFF: none)
block*                          FF×8, u32 length, that many bytes
tagged tables                   inside the blocks, chained (below)
```

The magic is four bytes. (PRONOM's signature, `FD FD FD FD 00`, takes the
first byte of the offset after it with it: it is FF in files without tagged
tables, such as Final Draft's own text documents.)

The blocks, as Final Draft 7 writes them:

| Block | What it holds |
|---|---|
| 0 | 50 bytes: u32 17, "Final Draft, Inc.", u32 11, "Final Draft", u16 0 for a document or 1 for a template, u16 0, u16 1 for a script or 2 for a text document (outline, treatment, query letter), u16 0, u16 500, u16 0, u16 500 |
| 1 | the script: a text document (below), followed by more blocks: the header and footer documents (three pairs), and the tagged tables |
| 2 | the title page, a text document of its own with its own header and footer documents (absent in text documents) |
| 3… | small binary blocks (22, 2, 0, 24 bytes; a "Splt" block in one template), not read |

## Tagged tables

The four bytes after the magic are the offset of the first table. A table
is u32 offset of the next table (FFFFFFFF for the last), a four-letter tag,
u32 length, u32 count, then its entries. In every script seen the chain is,
in order:

| Tag | What it is |
|---|---|
| `eLEM` | the element types (read) |
| `sTCH` | SmartType: character names |
| `sTCE` | SmartType: extensions ("(V.O.)", "(O.S.)") |
| `sTTR` | SmartType: transitions |
| `sTSI` | SmartType: scene intros (INT., EXT.) |
| `sTST` | SmartType: scene times (DAY, NIGHT) |
| `mCRO` | macros |
| `rVIS` | revision sets ("First Revision", …) |
| `sNTE` | script note settings |
| `aCTR` | not known |

An entry of `eLEM` (and of the SmartType lists) is a block: FF×8, u32
length, then u32 length and the name. In an element's entry, a nested block
of length 10 holds its number twice (u32, u32) and a u16. The numbers 1–7
are always General, Scene Heading, Action, Character, Parenthetical,
Dialogue, Transition (by those names, also in the French, German and Spanish
templates); 8 and on are Shot and the template's own (New Act, End Of Act,
Lyrics, Cast List, Act Break, Scene/Shot, …), with gaps where one was
deleted. A file without `eLEM` (Final Draft's text documents) has only the
first ones.

### Element definitions

Each `eLEM` entry, after its name, has two blocks: the element's font
and its layout. Read on Final Draft 7's 102 templates against their
element styles in the `0006`/`0007` records (1,091 entries, all
agreeing but for four entries' capitals):

```
font block:   u32 length, the font's name; u32 its size in points;
              u16 0; u16 flags: 0001 bold, 0002 italic, 0004 underline,
              8000 all capitals; then colours and zeros
layout block: (a block: u32 number, u32 number, u16 1)
              i32 first-line indent, i32 left indent, i32 right indent
              (points; the right one where its lines end, from the
              page's left edge); u32 space before (lines);
              u32 spacing (16.16: 0 single, 2.0 double, 1.5);
              u16 a page break before (1); u16 0; u16 alignment
              (0 left, 1 centred, 2 right)
```

then the names of the types after it on Return and Tab, and its
shortcut. The paragraph style of the element's own (field 2 positive)
has the same: the indents in fields 3 and 4 (the right one from the
page's right edge, 612 points less), the first line's in 5, the
spacing in 6 (16.16, 0 for single), the space before in 10 (in points:
lines times the font's line height, 12 or 13 or 15), a page break
before as 4 in field 31; its character style the flags in fields 39,
40, 41 and 54. The runs of a paragraph keep the element's style as
their own: a run of an underlined transition is underlined.

Lexington reads the definitions (`fdr.File.Styles`) and hands them on
as FDX's ElementSettings, so that the FDX reader makes the script's
format of them (`fdx.FormatOf`) and leaves out of the text the styles
the element has: an underlined transition is `CUT TO:`, not
`_CUT TO:_`, and the format underlines it. The writer
(`FDRWriter.Elements`) writes a format back into the definitions (the
entries, the elements' own styles and the paragraphs' and runs'),
leaving the fonts Final Draft's Courier.

## Text documents

A text document (the script, the title page, a header or footer, the text
of a script note) is a list of records in ASCII:

```
TTTT LLLLLLLL XXXXXXXX body
```

four hex digits of type, eight of the body's length, eight of a number
whose meaning is the record's (a text record's offset, a style record's
count), then the body, whose last byte is 03. A document starts with a
record of type `FFFF` (`FFFF0000000600020001`, body `01 "77AA" 03`) and ends
with one of type `FFFE` (the same body).

### Values in a body

A body is a list of values:

| Bytes | Value |
|---|---|
| `01` hex digits | a number ("short"); a `-` before the digits for a negative one |
| `02` hex digits | a number ("long") |
| `81`, `82` | the value before, again (a short and a long one) |
| `C1 n`, `C2 n` | the value before, n times |
| `00` hex digits `,` bytes | a string of that many bytes |
| `03` | the end |

The repeats count from the last number written, whatever its kind (0
before any): Final Draft writes a style of four flags on as `01 "-1" 81 81
01 "0"` (bold, italic and underline on, then off), and a run of zeros as
one zero and `C2 n`. (Taken for zeros at first, that read every combined
style as its first flag only; a file of Joop's with bold-and-italic and
italic-and-underline runs showed which.)

### Records

| Type | Number | Body |
|---|---|---|
| `FFFF`, `FFFE` | 00020001 | start and end of the document |
| `0000` | 0 | document settings, not read |
| `0001` | count | layout blocks (offsets into the text, positions), not read |
| `0002` | offset | a string: text, at that offset in the document's text |
| `0004` | count | character runs: pairs of offset and character style |
| `0005` | count | paragraph runs: pairs of offset and paragraph style |
| `0006` | count | character styles, below |
| `0007` | count | paragraph styles, below |
| `0008` | count | fonts (name strings: "System", "Courier Final Draft") |
| `0009`–`000C`, `000F`, `0013`, `0128`, `0129` | | page and layout settings, not read |
| `000E` | 1 | only in documents inside objects; not read |
| `0014` | 0 | an object (script note, dual dialogue, header field), below |

The text is the `0002` records' strings, each at its offset; Final Draft
writes it in pieces of about 1,700 bytes. A paragraph ends with CR (0D); a
line break within a paragraph is LF (0A) (Final Draft's templates have
them, "24" among them), and tabs are kept. A run of an object's anchor
holds the anchor alone: the CR after it is in a run of the paragraph's own
style again. Paragraphs in the same style one after the other are in one
paragraph run. The runs' last
pair is a sentinel two past the text's end.

**Paragraph styles** (`0007`) are 37 numbers each. The first is the
alignment (0 left, 1 centred, 2 right, 3 justified), the third the element
type: an `eLEM` number, positive for the element's own style, negative for
the style paragraphs of that element use (0 on the title page). Others are
the indents in points (fourth and fifth: 108 and 72 for a scene heading, 252
and 90 for a character, 216 for a parenthetical, 180 for dialogue, 396 for
a transition) and spacing; the 21st is how many paragraph runs use the
style (1 for an unused one), the 31st 24. The kinds of the 37:
`sssLLLLLLLLLLLLLLLsLLLLLLLLLLsLsLsssL`.

**Character styles** (`0006`) are one number (not known: 10 to 20 in a
script, 1 on a title page) and then 77 numbers each, of the kinds
`sssssssLLssssssssLLLLLLLLLLLLLLLLLLLLLLssssssssssssssssssssssssssssssssLLsssL`.
Of those:

| Field | Meaning |
|---|---|
| 0 | the font, by its place in the document's font list (`0008`): 3 in a script, 1 on a title page |
| 8 | the element type (as in the paragraph styles) |
| 13, 14, 15 | FFFF, FFFF, FFFF: a colour (red, green, blue, it seems: Final Draft 7 shows a style of FFFF, 0, 0 as a red mark over the text) |
| 18 | the size, 16.16 fixed (C0000 = 12 pt) |
| 30 | how many character runs use the style (1 for an unused one) |
| 37 | an object's serial number |
| 38 | the object the run anchors (its `0014` record's first number), 0 for none |
| 39, 40, 41 | bold, italic, underline (-1 on; any of them together) |
| 47 | -1 on runs in the British soap templates' cues and parentheses: not known (strikeout or word underline?) |
| 54 | all capitals |
| 67 | the revision set the run was written in (its number in `rVIS`), 0 for none |
| 68 | -1 on single words (misspelled or unknown ones, it seems): not known |

A run whose style anchors an object has `[]` as its text, which is the
anchor's, not the script's.

**Objects** (`0014`): its first number is its id (as the character styles
refer to it), its fourth its kind. A scene object (kind 0) is anchored at
the end of a scene heading that has a number (below), and can hold a note:
three strings, 44 zeros, 14 zeros, then u32 length, u32 7, 8 bytes, u32 n
and the note's text (n bytes, CR between its paragraphs; n is 0 in a scene
without a note, as in the templates and Joop's files). Final Draft's
tutorial has two such notes on its scene headings; Lexington reads the text
as a script note. A note with formatted text
(kind 0D, and some of kind 0) has a text document in its body, after some
binary. Dual dialogue (kind 1A7, 1B0, 1C2) has two text documents, one per
column, each a character and the speech. The header's page number is an
object too ("Page #").

Two-document objects are not how Final Draft 7 keeps dual dialogue (the 35
in the samples, in 8 files, 20 of them in the West Wing script, are in the
style table but never in the text: leftovers of edits, it seems; one that
is anchored is still read as dual dialogue). See [Dual dialogue](#dual-dialogue).

## Dual dialogue

Final Draft 7 keeps dual dialogue as a list, the last block of the `sNTE`
table (before the next table's offset): a count, then a block each with
the offset in the text where one starts, the first speech's Character
(u32). The two speeches are what follows from there: the first Character
with the Parentheticals and Dialogue after it, then the next Character
with its own. Nothing else marks them: the paragraphs, their styles and
runs are those of any speech. Without dual dialogue the block holds a
count of 0.

This was found with files Joop saved: he wrote two speeches, put the
cursor on the first Character (JOOP) and chose Dual Dialogue, and the
print of the file has JOOP and COUNTERPART side by side; the list held 0
(JOOP at the text's start), and 27 in a later save where a scene heading
of 27 bytes came before JOOP. A second, ordinary JOOP speech after them
in the same file is not in the list. Three of Final Draft's own templates
have such a list too (Lost's "Sample of dual dialogue" among them), which
Lexington took for plain speeches before.

Before it, in the same trailer, is another block (a block of a count, 0 in
every file seen).

The offsets count as Final Draft 7 does while it shows dual dialogue:
each dual dialogue before as three characters (its anchor and paragraph
end, it seems, "[]" and CR, as if the pair were an object in the text),
not as the two speeches it saves. Joop's save of Lexington's demo, with a
second pair made in Final Draft, has 467 and 496: the first pair starts at
467 and is 87 characters long (its five paragraphs, CRs and Final Draft's
own "(CONT'D)" in them); the second starts at 580 in the text, 580 - 87 +
3 = 496. Final Draft 7 shows both side by side. Lost's two entries (892,
1176) map to its two pairs so too; Lexington's reader and writer count so.

## Scene numbers

The block the tagged tables' block starts with (before `eLEM`) is a block
holding the scene numbers: a count, then a block each with the heading's
start and end in the text (u32, u32; the end after its CR), its number
(u32 length and the text, "1", "2", "7A") and 16 zero bytes. Without
numbers the count is 0. A numbered heading has a scene object anchored at
its end (`[]`). After the tables, a block holds each scene's length in
eighths of a page (a count, then "0" for what is before the first scene and
"1/8", "2/8", …, each a u32 length and the text), then "PAGE" (u32 4 and
the text), then a block of each scene's page ("1", …); Final Draft works
these out again, and Lexington reads neither.

## Revisions and locked pages

`rVIS`, after its tag and length, is a block of a count and a block for each
revision set: its name (u32 length and text: "First Revision" …), its
colour (red, green and blue, a u32 each, 16 bits used: the blank
screenplay's four are red, blue, green and yellow), u32 its number, u32 0,
its mark (u32 length and text, "*"). A run
written in revision mode has the set's number in field 67 of its style;
Lexington reads it as the line's revision (FDX's RevisionID). The writer writes the
script's own sets (their names as FDX names them, "Blue Rev. 12/03/26",
their marks, and as their colour, which Final Draft 7 shows the revised
text in, their paper's tint made strong: its weakest channel 0, its
strongest full: a paper tint is no ink),
then the blank screenplay's after them up to four.

Final Draft 7 shows one revision set at a time (its Revisions dialog
switches which), in the set's colour: the colour is the revised text's
ink, so Lexington writes a strong one. After `rVIS`'s sets come 14 bytes
(`rVIS`'s length counts them) whose 9th and 10th, a u16, are the set shown,
it seems: 1 in Final Draft's own file with a line of set 1, 0 in the blank
screenplay. Lexington writes the latest set the script's text is in, so
that Final Draft opens on the newest revision, and does not read it.
Locked pages: after those 14 bytes, a block of a
block of a count and a block each of 16 bytes: where the page starts in the
text (as FDX's LockedPage Position counts: a paragraph's end one), the
page's index, 8 zeros. The last entry, FFFFFDD5 and an empty block, ends
the list. In Joop's demo save: 0, 961, 1800 (three pages). Lexington reads
them (`fdr.ParseLockedPages`, as `fdx.ParseLockedPages` reads an FDX's)
and does not write them. An A-page (3A) shows in the scene list's pages
after "PAGE" ("3", "3", "3A", "5") but in no lock entry seen.

In the file with a revised line, a block in `sNTE`'s trailer held a count
and (0x187, 1), a later save (0x187, 1), (0x18F, 1): not known (the end of
the revised text?).

## Title page layout

Final Draft places a title page's text with empty paragraphs: in its
template and in Joop's edited one, 54 lines, the title on the 21st (after
20 empty ones, in the left style), the centred block after it, and the
contact ending on the 54th. Lexington's writer lays a title page out so;
the reader passes the empty lines over.

## Header and footer

Block 1's header and footer documents (after the script's, a block of `0001`
and a block of two: the header's document and the footer's, each with its
68-byte trailer block, then 12 bytes of options, then 16 bytes of margins
`48 48 24 24`) hold their text as any document does, the page number and
other fields as anchored objects of kind 2: the object's eighth number is
the field's code (66 page, 64 date, 67 scene, 65 label, 68 revision), its
ninth and the character style's field 36 the field (1 page, 2 date, 3
scene, 4 label, 5 revision), its third string the field's name ("Page #",
"Date", "Scene #", "Label", "Revision"). The 12 bytes of options, in the
blank screenplay `00 01 00 00 00 00 00 01 00 00 00 00`, were `00 01 00 01
00 00 00 01 00 00 00 02` with a header not on the first page and the
footer on every page from page 3: a u16 each, not mapped one by one. The
title page has a pair of its own. Lexington reads neither (it has no header
of a page but Highland's), and writes the blank screenplay's (an empty
footer, the page number in the header).

## Page breaks and acts

A file stores no forced page break seen. "===" before ACT ONE when
Lexington reads its demo is New Act's: package `fdx` gives that element
type a page of its own, as Final Draft's FDX settings do.

## What a print shows

A print of one of Joop's files (through Wine's PostScript driver) has the
scene numbers on both sides of each heading, the revised line's `*` in the
right margin, JOOP and COUNTERPART side by side, and "Final Draft 7 Demo"
on every page: the demo's watermark, which is in the print but in nothing
of the file's, as it seems.

## Title page

An edited title page (a file of Joop's, saved after closing the title page
through Final Draft's menu: the demo does not save it otherwise) has the
same records as the template's: the text, two paragraph styles of element
0 with an indent of 72 (left, and centred with alignment 1), character
style 1 for the text, and the layout numbers of `0000`, `0001`, `000A` and
`000C` worked out for the new text. A title page saved without closing it
so is the template's.

## Codepage

The text is in the codepage of the computer that saved the file, Mac Roman
or Windows-1252: Final Draft's own samples have both (curly quotes as D2 D3
D5 in some, 93 94 92 in others). The second number of the script's `0000`
record says which: 10000001 in every file whose text has the Mac's curly
quotes, 101 in every file with Windows' (48 and 34 of the samples; the
other 32 have no byte above 7F to tell). The reader takes that; for a file
with another number it guesses from what each byte above 7F would be in
each codepage where it stands: a letter of its word's case (a capital at a
word's start), an apostrophe before a contraction's end ("it's",
"CONT'D", "the 20's", counted twice), a quote opening or closing a word, a
dash between spaces; Windows when they tie. On the 82 samples with such
bytes the guess agrees with the number. One template mixes both
codepages' quotes (pasted text), read in the one its number says.
Control characters other than tab and line break (an ESC in one template)
are dropped.

## Unknown

- **Header and footer options**, one by one, and the revision records in
  sNTE (above).
- **Page breaks**: no file seen has a forced one.
- **Scene colours**: not seen (Lexington writes a scene's colour as its
  note).
- **Fonts in the element definitions**: read (`Styles`), not written:
  the writer keeps Final Draft's Courier, whose place in the font list
  the character styles name.
- **Fields 47 and 68** of a character style, and most of the others; the
  layout records (`0001`, `0009`–`000C`) and most of `0000`.
- **Final Draft 5 and 6's files**: the samples are those Final Draft 7
  shipped (the "Ask the Expert" scripts may be older, but are in the same
  format). If 5 and 6 wrote otherwise, the reader refuses or misreads them.
- **The Windows installer's** files were not looked at (a Wise installer);
  the Mac package's were.

## Writing

`lexington -to fdr` (package `fdr`'s `FDRWriter`) writes what package `fdx`
writes for Final Draft in these records: each paragraph's element (the
built-in ones by number, the others as new `eLEM` entries after them, as
General is; a type Fountain has none for, read from an .fdr or FDX, kept
as `lex.Line.Element`), its runs' bold, italics, underlining and capitals (a style for
each combination), revision sets, scene numbers (the list and an object at
each numbered heading), dual dialogue (the list), script notes as notes in
objects anchored where they were, the title page. Around them it writes the settings of Final
Draft 7's blank screenplay (Screenplay.fdt): its document settings, fonts,
the built-in element types, SmartType lists (its characters from the
script), macros, revision sets, note types, header and footer, as
`fdr/skeleton.go` holds them (numbers and Final Draft's default words, no
script text). The text is Windows-1252 (the settings say 101); a
character it has not is "?". Each document's constant records keep their
counts as the blank screenplay has them (the title page's font list `0008`
has 2 fonts, the script's 4: a count of 4 on the title page's had Final
Draft 7 read a font named ""). The layout numbers are the blank screenplay's
and the text's offsets; Final Draft works the layout out again. Dual
dialogue is its two speeches and its start in the list; a page break is
left out.

Every file of Joop's reads back the same after Lexington writes it again.

## Sources

- **Final Draft 7 files Joop saved** (demo, under Wine), kept out of the
  repository: a dual dialogue exchange, scene numbers 1 and 2, a line of
  combined styles and a revised line with the pages locked, and an edited
  title page, and a print of the last. Their bytes settled the repeats,
  the scene list, the dual dialogue list, field 67 and the title page
  above.

- **Samples**: the Final Draft 7 disc ("Final Draft Version 7 Academic",
  [archive.org item `final-draft-7`](https://archive.org/details/final-draft-7),
  `Final Draft 7.iso`): its Mac partition (classic HFS), package `Install
  Final Draft.mpkg/Contents/Packages/Final Draft.pkg`, `Archive.pax.gz`.
  114 files: `Final Draft 7/Tutorial/Out4Life.fdr`, 102 templates in
  `Final Draft 7/Stationery/{Scripts,TV Templates,Text Documents}/*.fdt`, and
  11 scripts and documents in `Final Draft 7.app/Contents/Resources/Ask the
  Expert.app/Contents/MacOSClassic/Data/*.fdr` (WestWing, FrontierWorld,
  BernieMac, SitCom, CSI, Frasier, …). They are Final Draft's and their
  writers', so none is in this repository: the tests build their files
  themselves (`fdr/build_test.go`), and `fdr/testdata/lighthouse.fdr` is
  one of those. Every non-empty paragraph of the 114 files' scripts (9,472)
  is in what Lexington makes of them.
- **Trelby** ([github.com/trelby/trelby](https://github.com/trelby/trelby),
  commit `ded2305b7e2938fbcfc9a245c6f00947d8edc509`, 2025-10-21): has no
  `.fdr` reader. Its Final Draft import, `importFDX` in `trelby/myimport.py`,
  reads FDX only, and its history has no FDR code.
- **PRONOM** [fmt/964](https://www.nationalarchives.gov.uk/pronom/fmt/964),
  "Final Draft Document", versions 5–7, signature `FD FD FD FD 00` (as
  search results quote it; the page refuses automated reading).
- **Final Draft's knowledge base**, "Can Final Draft 13 open scripts written
  in older versions of Final Draft": an `.fdr` (5, 6, 7) is converted to
  FDX when opened; Final Draft 10–13 cannot save `.fdr`.
- **John August**, on Highland (2012): Highland converts `.fdr`; no
  published specification. No open-source reader was found on GitHub (code
  and repository search) or the Internet Archive.
- **Other samples looked for**: the Internet Archive's search (for `fdr`,
  "Final Draft", screenplay collections) found no collection of `.fdr`
  files besides Final Draft's own discs; the Wayback Machine's index has
  no `.fdr` under `simplyscripts.com/` (one query; others, for other
  screenwriting sites, were refused with 429 and not retried). So no file
  saved by a writer rather than by Final Draft, Inc. has been tried.
