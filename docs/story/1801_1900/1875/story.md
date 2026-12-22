# The map editor's MCP server replaces texts, renumbers a mission and compares two mods

## Result

An MCP client of the map editor replaces a text in one call over the open map's messages, trigger texts
and dialogues (every language and hero variant) and the mod's strings, mission titles included, first as
a list of hits that changes nothing; the map's changes are one undo step and the strings one more. A
second call renumbers a mission as the Missions page does, a third answers what differs between two mod
folders, page row by page row. Resizing a map and importing another mod's page rows are not built.

## Authority

- Owner, priority: «Вообще поверхность mcp должна быть не менее чем сам редактор и даже гибче, где
  человеку как раз трудно»; «Да, все делаем»; «Запускай все в параллель».
- Standing rulings: every edit through the one command table; one builder per kind; focused tests only.
- Census `review/mcp-parity-census/RESULT.md`, rows 41, 64 and 86, group 5 after its first two items.

## Rules

1. A dry replace_text lists each hit (where, language, old, new) and changes nothing.
2. A real replace_text changes exactly the hits, in the language asked, the map's as one undo step.
3. The mod's strings a replace_text changes are one more undo step; other languages stay.
4. renumber gives a mission a new number through the Missions page's number field, as one step.
5. A number no mission holds, a taken number and a global are refused; nothing changes.
6. diff_mods answers missions, links, page rows, files and texts that differ, and changes nothing.

## Code

| kind | its one builder | change |
|---|---|---|
| typed editor command | rows of `pkg/ui/mapeditorcommands.go`, `mapeditorcommandmissions.go` | `replace_text`, `renumber` |
| text reader | new: `readTexts` `pkg/ui/mapeditorcommandtexts.go:70` | messages, triggers, dialogues, strings |
| strings files write | `kindFiles.editRows` `pkg/game/mapeditormodterrain.go:531` | `WriteModTexts` `mapeditormodtexts.go:366` |
| undo grouping | host `GroupEdits` `pkg/game/mapinspectionselection.go:511` | page, trigger, dialogue writes |
| mission row write | `writeMission` `pkg/ui/mapeditorcommandmissions.go:251` | `commandRenumber` `:334` |
| mod read | `describedMod` `pkg/game/modmapsave.go:141`, extracted from `SetMod` | `ModFolder` reads another mod |
| page rows as data | `modPageRows` `pkg/ui/mapeditorcommandpages.go:232` | `readDiffMods` compares rows |

The text reader is new; the message, dialogue and strings readers it reads are built unchanged. `SetMod`
opens a mod through `describedMod` with no change of what it opens. No second writer, row encoder or mod
reader was added.

## Proof

| test | rules |
|---|---|
| `TestReplaceTextDryRunListsTheHitsAndChangesNothing` | 1 |
| `TestReplaceTextChangesTheHitsAsOneUndoStep` | 2 |
| `TestReplaceTextInOneLanguageWritesTheModStrings` | 3 |
| `TestRenumberMovesAMissionAndRefusesATakenNumber` | 4, 5 |
| `TestDiffModsAnswersTheDifferencesOfTwoMods` | 6 |

On base 601556e6c with `go test -overlay` over base copies of the three command table files the five
tests fail with `Unknown tool`. The review report has the lines.

Release tests at the release: none.

## Open debt

- resize_map: no map size command exists; a resize rewrites grids, records and script cells of two formats.
- import_mod_rows: an added page row takes the page's own key and a picture from a file; not one write.
- renumber of a global: the mod's maps name it in script nodes; no window route moves them.
- diff_mods needs a mod open in W, whose pages read both mods.
- diff_mods row keys are positions, so an inserted row shows as changed rows.
- replace_text: a refused strings write leaves the map changed.
- replace_text: `lang` skips map texts; the title, briefing and tips pages are not read.
- replace_text: trigger texts are the name label only; the dialogue fit check reads the editor's language only.
- replace_text: a key shared by several citers changes for all, and the hit names mission citers only.
