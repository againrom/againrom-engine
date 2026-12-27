# Two commands for the mod window

## Result

A mod author can ask for any page or one row and see the values and choices the window offers.
A proposed change can show which fields the row will offer next.
One edit can change several rows and a single undo restores them.
Clients must refresh the command list and update scripts using the retired page names.

## Authority

- Owner: «generic > specific» and «Перейти сразу, без старых имён».
- Owner: the command surface covers the editor, including operations on several rows at once.

## Rules

1. A page read gives its fields and rows. A verbose read adds choice labels, controls and command schemas.
2. A row key occupies one escaped address segment. A wrong address suggests nearby addresses.
3. The same address names a field edit or a row preview. A preview leaves the draft and history intact.
4. A window field, button or choice uses the window's checks. Later fields see choices from earlier edits.
5. A row batch changes the draft in one undo step. A refused batch leaves the draft and history intact.
6. One question names all held files and placed classes at risk. Only the same page and batch answers it by command.
7. The old page commands are unknown. The other editor commands remain available.
8. Tab-qualified reads and refusals preserve the active tab and selection. Suggestions retain the tab prefix.
9. A row edit waits for the author to finish typing. Refusal preserves the buffer and focus.
10. The selected mission uses its package for adjustment fields and keys. Removal needs an offered action.
11. Open dialogue requires its displayed window control. A row edit refuses it.
12. The field description gives character number limits, terrain name byte limits and inherited item values.

## Code

| kind | its one builder | change |
|---|---|---|
| tool list | `editorReaders`, `editorCommandRows` | `read` and `set` replace the page pairs and scope commands |
| address | `resolveAddress` | tab view through `carry`, window scope, escaped row or map record |
| question | `kindFiles.question` and `confirmedFor` | collect consequences on the draft and bind the answer to the operation |
| adjustment | `adjustmentRecords` | share the selected mission list between keys, reads and writes |
| page, field | `modPageRows`, `InspectionField` | rows, bounds and write access from the draft and the window |
| control | `admitModField`, `commandSetModField` | keep field, button and confirmation checks |
| batch | `writeModPage` | run the same edit on a preview copy or through the workspace transaction |
| record | `recordReadFields`, `objectValues`, `objectEdit` | route single, grouped and popup edits |

## Proof

| test | rules |
|---|---|
| `TestReadDiscoversModPagesAndTheirRows`, `TestReadWriteFilesPage` | 1, 2, 5 |
| `TestSetRowMatchesWindowAndPreviewLeavesHistoryAlone` | 3, 4, 5 |
| `TestModWindowPagesReadAndEditOverGenericTools`, `TestWriteSpellsMakesTheWindowsEdit` | 1, 4 |
| `TestReadWriteSettingsPage` | 4, 5 |
| `TestPageWriteOverAHeldPictureAsksThenReplaces`, `TestRowReplacementNamesBothFilesBeforeConfirmation` | 5, 6 |
| `TestEditorCommandToolsComeFromTheTable` | 7 |
| `TestRecordAndMapFieldsReadThroughOneFieldEncoder`, `TestEditorMCPListsAndShowsOpenMaps` | 2, 8 |
| `TestMapEditorCommandsRefuseZeroInAnInheritingField` | 8 |
| `TestRowWriteKeepsTheFocusedText` | 9 |
| `TestAdjustmentRowUsesTheSelectedMissionDraft` | 3, 4, 10 |
| `TestReadWriteTownsPage` | 11 |
| `TestReadWriteCharactersPage`, `TestReadWriteTerrainPage`, `TestReadWriteItemsPage` | 12 |

Release tests at the release: none.

## Open debt

- The remaining command families await the next steps of the editor command migration.
