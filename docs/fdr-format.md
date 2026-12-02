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
| `81`, `82` | a zero (of the short and of the long kind) |
| `C1 n`, `C2 n` | n zeros |
| `00` hex digits `,` bytes | a string of that many bytes |
| `03` | the end |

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
line break within a paragraph is LF (0A), and tabs are kept. The runs' last
pair is a sentinel two past the text's end.

**Paragraph styles** (`0007`) are 37 numbers each. The first is the
alignment (0 left, 1 centred, 2 right, 3 justified), the third the element
type: an `eLEM` number, positive for the element's own style, negative for
the style paragraphs of that element use. Others are the indents in points
(fourth and fifth: 108 and 72 for a scene heading, 252 and 90 for a
character, 216 for a parenthetical, 180 for dialogue, 396 for a transition)
and spacing.

**Character styles** (`0006`) are one number (not known) and then 77 numbers
each. Of those:

| Field | Meaning |
|---|---|
| 8 | the element type (as in the paragraph styles) |
| 13 | FFFF (a colour, not known) |
| 18 | the size, 16.16 fixed (C0000 = 12 pt) |
| 37 | an object's serial number |
| 38 | the object the run anchors (its `0014` record's first number), 0 for none |
| 39, 40, 41 | bold, italic, underline (-1 on) |
| 47 | -1 on runs in the British soap templates' cues and parentheses: not known (strikeout or word underline?) |
| 54 | all capitals |
| 67 | the revision set (1, 2, 3) |
| 68 | -1 on single words (misspelled or unknown ones, it seems): not known |

A run whose style anchors an object has `[]` as its text, which is the
anchor's, not the script's.

**Objects** (`0014`): its first number is its id (as the character styles
refer to it), its fourth its kind. A plain script note (kind 0) has three
strings: 44 zeros, 14 zeros, then u32 length, u32 7, 8 bytes, u32 n and the
note's text (n bytes, CR between its paragraphs; n is 0 in the templates' empty
notes, which are left out). A note with formatted text
(kind 0D, and some of kind 0) has a text document in its body, after some
binary. Dual dialogue (kind 1A7, 1B0, 1C2) has two text documents, one per
column, each a character and the speech. The header's page number is an
object too ("Page #").

*Inferred*: an anchored object with two documents is read as dual
dialogue. Every such object in the files seen (35 in 8 files: 6 in the Lost
template, 20 in the West Wing script) has a character style referring to
it but no run of the text using that style. They look like leftovers of
edits: the West Wing script's 20 hold versions of the same few exchanges,
some repeated, some differing from the text, not one per exchange. The
text itself has its dual dialogue as General paragraphs with the two
columns side by side in spaces ("C.J.          BARTLET (O.S.)"), which
Lexington reads as they are: action lines (forced with `!` in Fountain).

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

- **Scene numbers**: not located, and not read. Whether any file seen has
  them, and where Final Draft 7 keeps them (a field of the paragraph
  styles? an object?), is not known.
- **Dual dialogue's anchor** (above).
- **Revisions**: field 67 of a character style is the set, `rVIS` the sets;
  not read.
- **Header and footer**: read past (their text is `[].` and a space, the
  page number field).
- **Fields 47 and 68** of a character style, and most of the others.
- **Final Draft 5 and 6's files**: the samples are those Final Draft 7
  shipped (the "Ask the Expert" scripts may be older, but are in the same
  format). If 5 and 6 wrote otherwise, the reader refuses or misreads them.
- **The Windows installer's** files were not looked at (a Wise installer);
  the Mac package's were.

## Sources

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
