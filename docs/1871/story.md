# The map editor's MCP server selects records by a rule and changes them all in one call

## Result

An MCP client of the map editor picks the records of the open map by a rule: their kind, owner, unit group,
a name the search field finds, an area of cells and the values of their fields. It reads what the rule picks
without changing the map.

In one call it then sets fields on every picked record, moves them all by a number of cells, or deletes them,
as one edit that one undo takes back, where a person would edit each record in turn. A dry run answers what
each record would change. When one record refuses, the call changes nothing and names each refusing record
with the window's reason.

## Authority

- Owner, priority: «Вообще поверхность mcp должна быть не менее чем сам редактор и даже гибче, где человеку как
  раз трудно»; «Да, все делаем» for the remaining groups.
- Standing rulings: every edit goes through the one command table; one builder per kind; focused tests only.
- Census `review/mcp-parity-census/RESULT.md`, row 41, group 5, first item.

## Rules

1. select_records picks what the window's reads show for each term: record, records, search; it changes nothing.
2. apply_to_records set writes what set_fields on each record writes, as one undo step; the save reads it back.
3. Any refusing record refuses the whole call in the per-record command's words, and nothing is written.
4. apply_to_records move and delete write what move_record and delete_record write in the order the result lists.
5. A dry call answers each record's change and refusal, and changes nothing, history included.
6. A set that moves or removes other records is refused in a multi-record call; one record per call is taken.

## Code

| kind | its one builder | change |
|---|---|---|
| typed editor command | `typedCommand` rows, `pkg/ui/mapeditorcommands.go:86` | `apply_to_records` row (`:280`) |
| record read | `readRecord` `mapeditorcommandread.go:196`, `fieldStates` | fields part extracted as `recordReadFields` (`:289`) |
| record range, search hits | `recordMeets` (`:283`, from `readRecords`), `searchHitsOf` | read by the rule `mapeditorcommandrule.go:58` |
| record field edit, value admission | `commandSetFields` `mapeditorcommands.go:475`, `objectValues` / `fieldValue` | called per record |
| record move, delete | `commandMove` `:534`, `commandDelete` `:565` | called per record, `mapeditorcommandedits.go:829` |
| undo step grouping | host `batchOn` `pkg/game/mapinspectionadd.go:229` | new builder: `addOn` and `GroupEdits` (`mapinspectionselection.go:508`) |
| edit group seam | `ui.InspectionEditGroup` `mapeditorselection.go:68` | new seam; `GroupEdits` is a table-owned host call (archtest) |

A step names its record by its index in the window's document, so `shiftingSet` refuses a set whose write
reorders or deletes other records: a trigger's `order`, an enchantment's `spell` set to 0, and a unit's `book.`
key set to 0 when the call also names an enchantment. These are the keys whose host writers call `Reorder` or
`Delete`; the other writers only add records or change one. The answer and the dry run name each refusing record.

The grouping is the one new builder: `AddRecord`'s fold of several host calls into one history entry,
extracted, and the group's edit runs through `change` once. No second record encoder, edit route or admission.

## Proof

| test | rules |
|---|---|
| `TestSelectRecordsPicksWhatTheWindowShows` | 1 |
| `TestApplyToRecordsSetsAFieldOnAllAsOneUndoStep` | 2 |
| `TestApplyToRecordsRefusesWholeOnOneRefusal` | 3 |
| `TestApplyToRecordsMoveAndDeleteMatchThePerRecordCommand` | 4 |
| `TestApplyToRecordsDryRunChangesNothing` | 5 |
| `TestApplyToRecordsRefusesTriggerOrderOnSeveral`, `TestApplyToRecordsRefusesSpellZeroOnSeveral` | 6 |
| `TestApplyToRecordsMoveTakesNeighboursFrontFirst` | 4 |
| `TestEditorEditsGoThroughTheCommandTable` | 2, 4 |

On base fea7be9c2 with `go test -overlay` over base copies of the six changed source files the five new tests
fail with `Unknown tool`. The review report has the lines.

Release tests at the release: none.

## Open debt

- The second game's map row does not offer the edit group seam; apply_to_records is refused there.
- Group 5's later tools: copy between maps, replace text, renumber, resize, import mod rows, mod diff.
