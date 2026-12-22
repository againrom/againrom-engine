# The map report checks the open file's name

## Result

The map report now warns when an extended second-game map has the ordinary map extension.
This includes maps with embedded texts.
Saving with the recommended extension clears the warning on the next check.
First-game maps use the same check.

## Authority

- Owner «Паритет rom2 map editor». The two formats share the editor's tools and checks.
- DIV-4603 reserves the .almx extension for maps with extended scripts.
- R2-ENGINE-2290 (High for dispatch, Medium for skipping) covers records above type 12 in the second game.

## Rules

1. An open extended .alm file gets one file name warning, including when it holds its texts inside.
2. Save As to .almx clears that warning on the next report and the file reopens without it.
3. A mod mission's declared map name still decides its warning.
4. On an empty second-game map, the Objects palette can place a plain building from the roster.
5. A trap or teleport can move to another cell. A spell bound to a building stays there.
6. The script window offers four checks and seven actions listed below with editable parameters where present.
7. The Map panel edits a second-game name and description up to 63 and 511 bytes respectively.
8. Deleting a trigger keeps its checks and actions. Undo restores the original map bytes.

## Code

| kind | its one builder | change |
|---|---|---|
| Report warning | `mapRules` and `mapCheck.extendedName` | Use `mapHostPath` when the mission supplies no name. |
| Report cache | `mapInspectionEdits.Report` | Include the source in the existing stamp so Save As refreshes the report. |
| Structure palette | `editorPalette` | Existing `secondPlainKinds` entries go to Objects. |
| Structure placement | `placeRecord` and `NewStructureRecord` | Existing roster source for plain kinds. |
| Cell spell | `movePlacement` | Existing trigger coordinate edit through `SetFields`. |
| Script node | `scriptCatalog` and `setParameterWords` | Exercise checks 3, 12, 20, 22 and actions 1, 7, 11, 14, 15, 26, 27. |
| Map text | `setMapMetadata` | Existing `alm.MetaTexts` supplies the two field widths and offsets. |
| Trigger | `deleteRecord` | Existing deletion through the format's section table. |

## Proof

| test | rules |
|---|---|
| `TestEditorReportFollowsTheExtendedMapFileName` | 1, 2 |
| `TestSecondMapReportsAnExtendedRecordUnderAlmName` | 1 |
| `TestCheckModMapWarnsOfAnExtendedMapNamedAlm` | 3 |
| `TestSecondObjectKindsAreThePlainBuildings`, `TestSecondMapPaletteBuildsAPlainStructureFromTheRoster` | 4 |
| `TestSecondMapMovesCellRecords` | 5 |
| `TestSecondMapScriptChoicesWriteTheirParameters`, `TestSecondMapRemainingScriptOperationsAreNamedAndEdit` | 6 |
| `TestSecondMapMetadataEditsNameAndDescription`, `TestSecondMapPanelStatesWhatTheMapHolds` | 7 |
| `TestSecondMapDeletesATriggerAndKeepsItsNodes` | 8 |

Release tests at the release include `TestReleaseSecondMapCheckRunsOnEveryInstalledMap`,
`TestReleaseSecondMapEveryOperationFamilyEdits` and `TestReleaseSecondMapSavesEveryInstalledMapUnchanged`.

## Open debt

- none
