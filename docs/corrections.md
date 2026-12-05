# Corrections

A correction sets an imported script right: an explicit rule that says what lines it
matches and what it does to them (README, "Corrections: sed for scripts, -fix"). They
are applied with `-fix name[,name]` and `-fixes file.toml`, one after the
other; `-dryrun` says what each would change and writes nothing. One's own go in
the settings file as `[Corrections.name]` tables, a script's own in its
`/* Fix-Up */` block as `[Corrections.1]`, `[Corrections.2]`… in their order.

This page is made from Lexington itself (UPDATE_DOCS=1 go test ./rules -run TestCorrectionsDoc).

## Fields

What it matches first, then what it does, in the order it does it.

| field | kind | what it is |
|---|---|---|
| `Name` | text | How it is shown; its key if none. |
| `Description` | text | What it is for, in a sentence or two. |
| `On` | choices: scene, action, speaker, dialog, paren, trans, center, lyrics, section, synopse | The elements it looks at (any element of the script's body if none). heading, cue, dialogue, parenthetical, transition and centered are names for them too. |
| `Pattern` | text | What the line's text is like, in plain words with parts in angle brackets: <number>, <int/ext>, <CAPITALS>, <NAME>, <Name>, <unfinished>, <spaces>, <text>. The rest is matched as written, in any case, any dash for a dash. The text is the line's as read: without its emphasis or force marks. None: any text. |
| `Regexp` | text | A regular expression (Go's) matched against the line's text, used instead of Pattern; its groups are parts by their names, or <1>, <2>…. |
| `Text` | text | The line's whole text, exactly as written (its case, its dashes; its notes aside; a cue's, its name, its extensions aside), instead of Pattern: "FURHMANN". Result is then the new text, as written, put in its place, the line's notes and a cue's extensions kept. |
| `Word` | text | A word (or words) the line has, exactly as written, as a word (no letter or digit right before or after it), instead of Pattern: "esperanto". Result is then the word's new text, as written, and Case writes the word so, each place the line has it, the rest of the line kept; the line's import notes rewritten with it, one this settles taken out. |
| `Emphasis` | choice: underline, bold, italic, any | The emphasis the line must have somewhere in it. |
| `Result` | text | The line's new text, the pattern's parts put in ("<text> #<number>#"; a second <text> is <text 2>; <line> is the whole text), the dashes, colons and commas around each part taken off. |
| `RemoveEmphasis` | choice: underline, bold, italic, all | Take the line's emphasis off: only underlining, bold or italics, or all. |
| `Spaces` | choice: collapse | collapse: runs of spaces inside the line made one. |
| `Split` | choice: paren, colon | Put part of the line on a line of its own: paren, a parenthetical at its end (NAME(quietly); an extension such as (V.O.) stays); colon, what follows its first colon (NAME: Hello.), the speech when the line is a cue. |
| `Case` | choice: upper, lower, title | Write the line in capitals (upper), small letters (lower) or each word capitalised (title); a part Split put on its own line keeps its own. |
| `Element` | choice: scene, action, speaker, dialog, paren, trans, center, lyrics, section, synopse | Make the line that element. A cue takes the lines under it as its speech (across a blank line when there is none right under it); a cue made something else gives its speech up as action. A heading's scene word is written as Fountain reads it (EXT – STREET: EXT. STREET), and a heading, a transition or a cue gets the blank line it needs. |
| `Cue` | text | A cue put above the line, made from the parts as Result is (NARRATOR (V.O.)): the line and the rest of its paragraph its speech. |
| `Join` | choice: lines, blank, hyphens | Join the line with others: lines, the lines of its paragraph into one; blank, the next paragraph of the same element across the blank line when it goes on in small letters (a sentence a page break cut), again while the line still matches; hyphens, a word broken by a hyphen at the line's end (or "sol- diers" inside it) joined, the script's own words saying whether the hyphen stays. |
| `Drop` | bool | Take the line out (a page number, a page's header); one blank line is left where it stood between two. It goes with no other action. |
| `Inverts` | choice: scene, action, speaker, dialog, paren, trans, center, lyrics, section, synopse | The element whose same-line format (Join) this correction takes apart again: a parenthetical printed on the cue's line, a speech after the name. For a script printed in such a format and read back. |

## Parts of a pattern

| part | matches |
|---|---|
| `<number>` | a number (12, 12A) |
| `<int/ext>` | INT, EXT, INT./EXT., I/E (with or without the point) |
| `<CAPITALS>` | words in capitals |
| `<NAME>` | a name in capitals, one to four words (DR. BECKER) |
| `<Name>` | one to four capitalised words (Mrs. Schultz) |
| `<unfinished>` | text that does not end a sentence |
| `<spaces>` | two spaces or more |
| `<text>` | any text |

The rest of a pattern is matched as written, in any case, any dash for a dash; a second part of the same name is `<text 2>` in a Result.

## Presets

### Collapse runs of spaces (`collapse-spaces`)

Two spaces or more inside a line, as a PDF's justified lines leave them: one space.

On every line, like “<text><spaces><text>”: make runs of spaces one space.

### Drop (MORE) and (CONT'D) (`drop-more-contd`)

The (MORE) and (CONT'D) a page break printed, on lines of their own: taken out.

On parentheticals, action, dialogue, centred lines, matching /^\((?i:more|cont[’'.]?d\.?|continued)\)$/: take the line out.

### Drop page numbers (`drop-page-numbers`)

A line that is only a number (12, 12., (12)), as a PDF's page numbers come: taken out.

On action, centred lines, transitions, matching /^\(?\d+[A-Za-z]?\.?\)?$/: take the line out.

### Join across blank lines (`join-blank`)

A paragraph that stops mid-sentence and goes on after a blank line, as a PDF's page breaks leave them: joined into one.

On action, like “<unfinished>”: join the next paragraph to it across the blank line where it goes on in small letters, while it still matches.

### Join words broken by hyphens (`join-hyphens`)

A word broken by a hyphen at a line's end: joined again, the hyphen kept where the script writes the word with one elsewhere (self-control).

On action, dialogue: join words broken by a hyphen.

### Long parentheticals as action (`long-parens-action`)

A parenthetical of fifteen words or more, which is really a direction ((TO IMAGES OF …), (he crosses to the window and …)): action, without its parentheses. Before the speech's first words it goes above the cue, between them it parts the speech (the rest under the name with (CONT'D)), after them it follows the speech.

On parentheticals, matching /^\((?:[^\s\[]\S*\s+){14,}[^\[]*\)(?:\s*\[\[.*\]\])*$/: make it action.

### Parentheticals off the cue's line (`paren-own-line`)

A cue with a parenthetical on its line (BOB (quietly)), as a format that prints them on one line does: the parenthetical on a line of its own. An extension such as (V.O.) or (CONT'D) stays.

On character cues, like “<NAME> (<text>)”: put a parenthetical at its end on a line of its own.

### Remove emphasis (`remove-emphasis`)

Bold, italics and underlining taken off every line that has them.

On every line, with emphasis: take its emphasis off.

### Remove underlining (`remove-underlines`)

Underlining taken off every line that has it, the rest of its emphasis kept: a Final Draft template's underlined headings and transitions, read in as text.

On every line, underlined: take its underlining off.

### Scene headings in capitals (`headings-capitals`)

Every scene heading written in capitals.

On scene headings: write it in capitals.

### Split glued cues (`split-glued-cues`)

A name in capitals with a parenthetical glued to it (THE WOMAN(very calmly)), as a PDF's lines often come: the name a cue, the parenthetical on its own line, the lines under it the speech.

On character cues, action, like “<NAME>(<text>)”: put a parenthetical at its end on a line of its own; make it a character cue, the lines under it its speech.

### Split NAME: speech (`split-name-colon`)

A name in capitals, a colon and the speech on one line (BOB: Hello.), as radio scripts and transcripts print them: the name a cue, the speech under it.

On action, like “<NAME>: <text>”: put what follows its first colon on a line of its own; make it a character cue, the lines under it its speech.
