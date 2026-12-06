# Scene heading parts, each in its place

Status: design, 2026-12-06. Step 1 built: rules.HeadingSlots (the heading reader moved from fountain into rules), one heading-slot path. Joop: best effort, real samples over copying others.

## The case

A scene heading is one line in Fountain (`INT. KITCHEN - DAY #12#`), but a format may print its parts in
another order, with other separators, or put one aside. Lexington already knows heading shapes from the
**reading** side: each language has heading patterns with slots (rules/heading.go, rules/languages.go):

| Language | Pattern (Headings / NewHeading) |
|---|---|
| Fountain's own | `{io} {place} - {time}` (SceneForm) |
| Chinese | `场景{n} {place} {time} {io}`, `{n}. {io} {place} {time}` |
| Korean | `S#{n}. {place} ({time})` |
| Japanese | `○{place}（{time}）` |
| Hebrew | `{n}. {io} {any}` |
| French continuité (preset) | `12/INT-CHAMBRE DE JEAN-JOUR` (`Number = "%s/"`, joined by dashes) |

On the **printing** side, a format can only number the heading (`Number = "%s/"`) and put the time aside
(`[Elements.time]`, `Join = "right"`, fixed in 1.76). The time is a special case in three places in
rules/arrange.go: the fallback map, `join` and `Joined`.

## Decisions (proposed)

1. **One grammar for reading and printing.** A format's heading is printed by a **pattern**, in the same slot
   grammar the languages read by:

   ```toml
   [Elements.scene]
   Pattern = "{n}/{io}-{place}-{time}"
   ```

   - **Reading:** the slots are filled from the heading as the script's language reads it (its Scenes and
     Headings). A Fountain heading fills `{io}`, `{place}`, `{time}`; `#12#` fills `{n}`.
   - **Printing:** the pattern is filled in with `FillParts`.
   - **Unfilled slots and their text:** a slot the heading doesn't fill drops out, with the text around it
     (`FillKept` already decides this).
   - **Unreadable headings:** a heading the language can't read by slots prints as typed.
2. **`Number` folds into `Pattern`.** `Number = "%s/"` means `Pattern = "{n}/" + the heading as typed`, and is
   read that way on load so existing settings keep working. `Pattern` is the one way to say it from now on.
   Accolade's format editor writes Pattern. With no pattern the heading prints as typed and the number goes in
   the margins, as now.
3. **A slot can be put aside by its own element key.** The keys are the slot names: `time` (exists), `io`,
   `n` and `place`. Such a key takes `Join` (after, indent, right) and the usual `Caps`, `Style` and `Hide`.
   The time's three special cases in arrange.go become **one heading-slot path** that serves every slot key.
   This rule is not a fifth special case; it replaces the existing ones.
4. **Import reads patterned headings back.** pdfin already joins a right-hand time back onto its heading
   (1.76). That becomes "the slots a format put aside, read back by the format's pattern", so a round trip
   gives the Fountain heading unchanged.
5. **No new presets yet.** A German Drehbuch preset, a UK drama full-stop style and a story-day slot (`D3`,
   `TAG 3`) each need their conventions checked against sources (published scripts, the broadcasters' own
   format guides) before they are presets. The continuité preset moves from Number to Pattern, with the same
   output.
6. **Words are not translated in this step.** Printing `INT.` as `INNEN` for another language's format needs a
   time-of-day mapping across languages. The Matchup table maps only the scene words, by role. That is a
   later step on top of this one.
7. **Accolade:**
   - the Page tab's format editor shows a heading Pattern box under Scene Heading, with the slots offered as
     chips;
   - each slot can be put aside like any element;
   - the editor (0.24 shows joins and AV columns) shows the heading as the page prints it;
   - the text you type stays the Fountain line.

## Lexington: the pieces

- **The reader:** `rules.Language.HeadingSlots(line string) (map[string]string, bool)` reads a heading by the
  language's forms and returns its slots. `fountain.NewDialect` already reads headings by these patterns, so
  this exposes the same reading. `SplitTime` becomes a call to it.
- **Arrange:** `Set.Arrange` fills the scene's Pattern. Slots with a key of their own become Continued rows
  through one heading-slot path that replaces the KeyTime cases.
- **Writers:**
  - the PDF and `layout` (DOCX/ODT go through `layout.ParagraphsWith`, which calls `Arrange`) place Continued
    rows already;
  - HTML and LaTeX get them through `Flat`.
- **Describe:** rules/describe.go lists `Pattern` and the slot keys for Accolade's editor.
- **Import:** pdfin's heading join takes the format's put-aside slots.

## Tests

- **No change:** every existing preset's output is the same before and after (the golden files and the
  format matrix). This is the gate for the groundwork step.
- **HeadingSlots:** Fountain, Chinese, Korean and Japanese headings, notes and number at the end, and headings
  that don't read.
- **Pattern printing:** continuité through Pattern matches its Number output. A time put aside, and an
  `{io}` put aside, are each printed to PDF and read back to the same Fountain.

## Steps

1. **Groundwork (done):** HeadingSlots, with SplitTime a call to it; one heading-slot path in arrange.go. No output
   changes.
2. **Pattern on scene;** Number read as Pattern; describe; the round-trip tests.
3. **Accolade's editor and Page tab.**
4. **Research, then presets** (Drehbuch, UK drama, story day), and word translation.
