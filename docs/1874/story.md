# The map editor's MCP server copies records, areas and triggers between open maps, and maps between mods

## Result

An MCP client of the map editor copies units, structures and sacks from one open map to another in one call,
picked by a list, by a rule or by an area with its terrain, each landing a number of cells from where it stood.
With them come the triggers that name only copied records, each with its own pages and dialogues and pointed at
the copies. The copy is one edit that one undo takes back; one refused record refuses it all, and a dry run
answers what would come. A second call adds named maps of another mod to the open mod with their files.

## Authority

- Owner, priority: «Вообще поверхность mcp должна быть не менее чем сам редактор и даже гибче, где человеку как
  раз трудно»; «Да, все делаем» for the remaining groups.
- Standing rulings: every edit goes through the one command table; one builder per kind; focused tests only.
- Census `review/mcp-parity-census/RESULT.md`, rows 38 and 86, group 5, second item.

## Rules

1. copy_between_maps places what the window's copy and paste of the same records place, at the offset.
2. The paste and the trigger copies are one undo step of the target map; the source map does not change.
3. A copied trigger names the copies and own pages; one naming a left record, in a reply too, is listed, not copied.
4. Any record or trigger the target refuses refuses the whole call in the window's words, and nothing changes.
5. A dry call answers each record's cell and the triggers that would come, and changes nothing.
6. copy_mod_maps adds maps through Add maps; a mission number the open mod already replaces refuses.
7. Triggers of the extended and the ordinary script form are not copied across: refused in words, no map changes.

## Code

| kind | its one builder | change |
|---|---|---|
| typed editor command | `typedCommand` / `windowCommand` rows, `pkg/ui/mapeditorcommands.go` | `copy_between_maps`, `copy_mod_maps` rows |
| record rule, record read | `selectionOf`, `ruleRecords` `mapeditorcommandrule.go:58` | read on the source map |
| selection clip and paste | `copyOf`, `commandPaste` `mapeditorcommandedits.go:65`; host `PasteRecords` | called as Ctrl+C and Ctrl+V |
| undo step grouping | host `GroupEdits` `pkg/game/mapinspectionselection.go` | runs the paste and each trigger copy |
| trigger copy with own texts | host `CopyTrigger`, `mapedit.CopyTrigger`, dialogue copier | source map as data (below) |
| mod map add, files copy | `addFolderMaps` `pkg/game/mapeditormodmakemap.go` | `addMaps` extracted: the files as data |
| mission row, speaker rows | `makeMission`, `editSpeakers` | called per copied map |

The trigger copy copied within one map. It now takes the source map as data: `mapedit.CopyTriggerOf` with a
`TriggerCopy` (source, name, condition and action changes), the host's `copyTrigger` with a `triggerSource`, the
page copy reading the source's page, and the dialogue copier reading the source's dialogues. The copy in place is
built unchanged through the same functions. Add maps took a folder path; `addMaps` takes the maps and a reader,
and the folder route and the mod route both call it. No second copier, paster or map adder.

## Proof

| test | rules |
|---|---|
| `TestCopyBetweenMapsPlacesWhatCopyAndPastePlace` | 1 |
| `TestCopyBetweenMapsCopiesRecordsAndTheirTriggers` | 2, 3 |
| `TestCopyBetweenMapsLeavesTriggerWhoseReplyNamesALeftRecord` | 3 |
| `TestCopyBetweenMapsRefusesTriggersOfDifferentForms` | 7 |
| `TestCopyBetweenMapsRefusesWholeOnOneRefusal` | 4 |
| `TestCopyBetweenMapsDryRunChangesNothing` | 5 |
| `TestCopyModMapsAddsAMapWithItsTexts` | 6 |
| `TestEditorEditsGoThroughTheCommandTable` | 2 |

On base aee106829 with `go test -overlay` over base copies of the two command table files the five new tests
fail with `Unknown tool`. The review report has the lines.

Release tests at the release: none.

## Open debt

- No focused test copies a trigger that starts a dialogue into another map, or a speaker record between mods.
- A campaign mission's map arrives as a draft; place_mission places it.
