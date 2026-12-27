# The same few commands work on the map

## Result

An assistant works on an open map with the same few commands as on the pages of a mod.
It can find, read, change, add, copy, move and remove every kind of record, and paint the ground.
Reading an address first tells which values and actions it takes.
A change to many records at once happens whole or not at all, and one undo takes it back.
Clients must refresh the command list, since the old command names are gone.

## Authority

- Owner: «generic > specific; часть тулов вообще выкинуть».
- Owner: «Перейти сразу, без старых имён».

## Rules

1. A read of the map lists its addresses. Every address gives the verbs it takes and, verbose, their arguments.
2. A record reads with values, kinds, bounds and choices. Its set, move, copy and remove write the window's bytes.
3. Every such edit is one undo step. A verb that no record of the kind takes is not offered.
4. Records are picked by a rule or by a list, never by both. A list names addresses, as the answers do.
5. A batch is one undo step. One record that refuses leaves the map and the history as they were. Dry changes nothing.
6. A drag or a delete of a selection still moves or removes what it can and names the rest.
7. A trigger is added from ready parts. A longer rule is made of condition, action and trigger records.
8. Dialogues, messages, zones, goals, groups, variables, layers and map fields are set at their own addresses.
9. Paint owns brush strokes, heights and the random redraw of a whole map.
10. A copy between open maps by offset can bring the triggers of the copied records.
11. The 53 replaced names are unknown tools. The names of the project, window, check and save commands remain.
12. An address on another open map reads there, takes a record's fields and answers with its tab. Others ask to show it.

## Code

| kind | its one builder | change |
|---|---|---|
| tool list | `editorCommandRows`, `editorReaders` | five new verbs replace 53 rows |
| address | `resolveAddress`, `addressView` | targets of the map beside records and pages |
| form of an address | `verbForms` | one list of verbs and arguments gives the reply and its schemas |
| edit | the `command` functions of the window | `writeAt` chooses one by verb and address |
| record field | `fieldState`, `recordValues` | read, preview, set and batch share it |
| selector | `selectionOf`, `mapInput.selector` | rule or addresses for find and every batch |
| batch | `commandApplyToRecords` | takes the fields of set |

## Proof

| test | rules |
|---|---|
| `TestMapRecordCommandsWriteTheWindowsBytesInBothGames` | 1, 2, 3 |
| `TestMapRecordBatchIsWholeOrNothingInBothGames` | 4, 5 |
| `TestEveryMapAddressReadsAsAFormInBothGames` | 1, 8, 12 |
| `TestMapEditorCommandsMatchTheWindowRoutes` | 2, 3, 7, 8, 9 |
| `TestMapEditorCommandEditsMatchTheWindowRoutes` | 6, 8 |
| `TestMapEditorCommandEditsRefuseBadArguments` | 4, 6 |
| `TestMapEditorMCPBuildsAPlayableMapFromEmpty` | 7, 9 |
| `TestApplyToRecordsSetsAFieldOnAllAsOneUndoStep` | 5 |
| `TestCopyBetweenMapsCopiesRecordsAndTheirTriggers` | 10 |
| `TestEditorCommandToolsComeFromTheTable` | 11 |
| `TestEditorMCPKeyRowsHaveNoTools` | 11 |
| `TestEditorMCPListsAndShowsOpenMaps` | 12 |

Release tests at the release: `TestReleaseSecondMapWizardOffersTheDropZone`.

## Open debt

- The project, graph, window, check and save commands await the next steps of the editor command migration.
- A form offers what the kind takes. One record can still refuse, as a player who owns units refuses removal.
- A read of the map does not list `selection`, and `state` still gives its selection as kind and index.
- `readMapTarget` and `writeAt` each know the verbs of an address. Only a test holds them together.
- `scriptareas.go` calls `UniqueScriptNode`, so the story lands only on a base that holds this name.
- `TestMapEditorMCPPaintReportsHeightsBeforeAndAfter` fails until the base gets its new line of that test.
