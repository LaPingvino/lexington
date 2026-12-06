# Scene heading parts, each in its place

Status: steps 1, 2, 4 and 5 built (2026-12-06); step 3 (Accolade) open. Joop: best effort, real samples over copying others.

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

## Decisions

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
5. **Presets from the evidence (step 4).** What real scripts and format guides print (sources in each preset's
   description):
   - **UK television** (`uk-tv`): BBC shooting scripts (Happy Valley, Line of Duty) set a heading's parts off by
     full stops, the time last, then the story day and the clock time: `INT. NEWSAGENTS. DAY 1. 10.00`, the
     numbers in both margins. `Pattern = "{io} {place}. {time}"`.
   - **German, place first** (`drehbuch`): Bühler's Formatierungsregeln (screenwriter.ch) and Austrian shooting
     scripts (Große Freiheit, Landkrimi Kärnten) print `KÜCHE - INNEN/TAG`. `Pattern = "{place} - {io}/{time}"`;
     a scene word's dot gives way to the sign the pattern puts after it. The other German form, `INNEN. KÜCHE -
     TAG`, is Fountain's own and needs no preset.
   - **French, INT/JOUR** (`scenario-fr`): the Les 2 Scènes guide and CNC Scénariothèque shorts join the setting
     and the time (`1- EXT/JOUR - PISCINE`, `SEQ 1 – INT/JOUR – …`). `Pattern = "{n}. {io}/{time} – {place}"`.
     The continuité keeps `{n}/{any}`, its old output.
   - **Dutch and Scandinavian:** every guide and script found prints the American order with the language's own
     time word (`1. EXT. SKOG - DAG`, `INT. KEUKEN - DAG`): the screenplay as it is, no preset.
   - **Story day:** only UK drama prints it in the heading, and always right after the time word (`DAY 1`,
     `NIGHT 1`, `SUNSET 1`); French scripts keep their jours de continuité in the scripte's chronology, German
     software keeps a Spieltag as a field. Typed after the dash it is part of Fountain's `{time}`, so it needs no
     slot of its own. No source prints `D3` or `TAG 3` codes in a heading.
6. **Words are translated in the text, not by a format.** In every source the writer types the words: German
   scripts use INNEN/AUSSEN or INT./EXT., script by script (Bühler: INNEN and AUSSEN are "more usual in Germany");
   the time of day is always in the script's language; no guide has a format print other words than those typed.
   A format is layout, not vocabulary (Joop: keep the translation separate from the format). Translating headings
   is a rewrite of the text, with one model in Lexington (rules/translate.go) that Accolade's Script Language >
   Translate dialog is to call (it has its own copy now):
   - `TOMLConf.ProposedWords(text, from, to)`: the scene words the script uses (`HeadingWord`: INT, I/E, without
     the last dot), how often, and the matchups' proposal for each (`Translate`: INT. to BIN.).
   - The writer changes or clears proposals; the result is a word map (`map[string]string`, word to word, "" to
     keep).
   - `TOMLConf.TranslatedLines(lines, from, to, words)` / `TranslatedHeading(line, …)`: each heading's word
     replaced by its map entry (a key may be written INT. too); a word that is cleared or not in the map stays.
     A heading that is no heading in the new language by itself gets a dot; a forced one keeps its dot.
     `ActionLine` gives an action line a ! where the new language would read it as a heading (and drops one only
     the old language needed).
   - German's matchup has INT./EXT. for inside and outside (one word per role), not INNEN./AUSSEN.: English to
     German proposes INT., and a script typed INNEN. KÜCHE gets no proposal (INNEN has no role). INNEN comes from
     the word map until the language data says otherwise.
   - Times of day stay as typed: the languages list their time words (`Times`) for reading, not by role, so
     there is no table that says TAG is DAY; the dialog would only propose nothing for them, and the writer
     types the time in the script's language anyway.
   - There is no print-time translation (a format or CLI option printing other words than the text has): the
     text is the script, and a printed word it does not have would also have to be read back on import. Mark
     the language or translate the text instead.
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
2. **Pattern on scene (done):** `Format.Pattern`, `Number` read as Pattern (`ScenePattern`), the slot keys `io`,
   `n`, `place` beside `time`; `Set.ArrangeIn` reads headings in the script's language (the writers'
   `ScriptLanguage`); describe; pdfin reads a part set at the right back (a time, or a scene word), `12/` as a
   number, and a pattern's headings by `Options.Pattern` (`Language.Unprinted`; the CLI passes `-e`'s).
3. **Accolade's editor and Page tab.**
4. **Research and presets (done):** `uk-tv`, `drehbuch`, `scenario-fr`; no story-day slot, no word translation by a
   format.
5. **Heading words translated in the text (done):** rules/translate.go, the model of Accolade's Script Language
   dialog (decision 6), for Accolade to call instead of its own copy.
