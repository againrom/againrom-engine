# The map editor's MCP server copies page rows of another mod into the open mod

## Result

An MCP client of the map editor copies chosen rows of another mod's page (items, spells, towns, bodies,
companions, settings, speakers, globals) into the open mod in one call, as one undo step. A row arrives as
the game reads it: pictures, texts in every language, choices, lines the page shows but does not offer and
its switch off. A row holding more than the page writes, a clash, a held picture and a missing row are
refused with nothing changed; a dry call lists what would come.

## Authority

- Owner, priority: «Вообще поверхность mcp должна быть не менее чем сам редактор и даже гибче, где
  человеку как раз трудно»; «Запускай все в параллель».
- Standing rulings: every edit through the one command table; one builder per kind; focused tests only.
- Story 1875 open debt; architecture audit `pipeline/reviews/arch-audit-9e12c562.md` (three hotfixes first).

## Rules

1. import_mod_rows copies the named rows of another mod's page into the open mod as one edit and one undo step.
2. A new row is made by the page's add field and takes the key the page makes; the result maps each key.
3. A picture a row names arrives with its bytes; one under a name the mod holds refuses unless replace is true.
4. A row's texts arrive in every language, under keys the page makes.
5. A row the page refuses (a global name the mod holds) refuses the call in the page's words; rename renames it.
6. A choice naming a copied row names its copy; one naming a row neither copied nor held refuses, naming it.
7. rename points such a choice at a row of the open mod.
8. A dry call lists rows, files, texts and renames and changes nothing.
9. A line the game reads that the page shows but does not offer is copied; a row that is off arrives off.
10. Any other line or action of a row refuses the call and its dry run, naming the row and the line.
11. A write naming one picture twice imports it once.

## Code

| kind | its one builder | change |
|---|---|---|
| typed editor command | rows of `pkg/ui/mapeditorcommands.go` (`modPageCommands`) | `import_mod_rows` `pkg/ui/mapeditorcommandimport.go:35` |
| mod folder read | `describedMod` `pkg/game/modmapsave.go:141` via `ModFolder` `pkg/game/mapeditormodfolder.go:18` | answers `Dir` |
| page rows as data | `modPageRows` `pkg/ui/mapeditorcommandpages.go:277`; `importPlan` `pkg/ui/mapeditorcommandimport.go:121` | reads the other mod's rows |
| whole-page write, undo | `WriteModPage` `pkg/game/mapeditormodpage.go:300` via `commandWritePage` `pkg/ui/...pages.go:544`, one step of `editKindReplacing` `pkg/game/mapeditormodterrain.go:462` | picks; step's files kept |
| per-page key map | new table `modRowCopies` `pkg/ui/mapeditorcommandpages.go:212` | add, value, name, pictures, texts, carried, shown, off |
| page fields and edit | each page's fields (`dataLine`, `keptLines` `pkg/game/mapinspectionworkspace.go:423`) and draft (`setSpellRowField` `pkg/game/mapeditormodspells.go:775`, `editBody` `pkg/game/mapeditormodbodies.go:769`) | data lines, taken from an import |
| mod picture import | `importModFiles` `pkg/game/modassetimport.go:270` via `kindFiles.importFiles` `:332` | a file the step put asks nothing |
| mod string write | `kindFiles.editRows` `pkg/game/mapeditormodterrain.go:537`, reached by each text field | unchanged |

A pick gives a choice of a written row by its label or by the row it names, resolved at the edit over the
draft's page (`pickedChoice` `pkg/game/mapeditormodpage.go:411`); `itemChoice`
`pkg/game/mapeditormoditems.go:134` marks the choices naming an added weapon (`ChoiceRows`). No second mod
read, row encoder, page write, picture import or string writer was added. Pages make text keys
(`makeTextKey`, never a held key), so no copied row carries a text key that could clash.

## Proof

| test | rules |
|---|---|
| `TestImportModRowsCopiesRowsWithPicturesAndTextsAsOneUndoStep` | 1, 2, 3, 4, 6 |
| `TestImportModRowsRefusesATakenKeyAndRenameMapsIt` | 5 |
| `TestImportModRowsRefusesADanglingReferenceAndRenameMapsIt` | 6, 7 |
| `TestImportModRowsReplacesAHeldPictureOnlyWithReplace` | 3 |
| `TestImportModRowsDryListsAndChangesNothing` | 8 |
| `TestImportModRowsCarriesRowsSwitchedOff` | 9 |
| `TestImportModRowsCarriesASpellsSheetRowsAndImportedMark` | 9 |
| `TestImportModRowsCarriesABodysFrameTimes` | 9, 11 |
| `TestImportModRowsRefusesALineThePageCannotWrite` | 10 |
| `TestModRowCopiesAreAddsOfTheirPage` | 2, 9 |

On base 9c6074b83 with `go test -overlay` over base copies the five MCP tests fail with `Unknown tool`;
on fd4f1b280 the four later ones fail the same way; RESULT.md has the lines.

Release tests at the release: none.

## Open debt

- Terrain grounds: the add takes a png; the other mod holds the ground's strips.
- Characters: the add takes an install character the row does not show.
- Screens: a new screen's body rows go under a key the write makes; the write adds only under shown rows.
- Town offers: the add puts an offer in a free chapter; the row's chapter and character are its key.
- A body for a weapon: the add takes the weapon, which the row shows only in its group name.
- Files: install rows are listed by a filter; a held file is a file, not a row.
- A packed other mod naming a picture: the page imports only a file of the computer.
- A picture the mod held before the call with the same bytes asks, as write_<page> asks.
- Refused, naming the line: a body, join or speaker that is off, a bound speaker, and the file's keys
  no page writes (`kept`: a spell's rays or effect, an armour's layer or figure, a body's selection,
  a town's description, hooks, offers, missions or cite).
