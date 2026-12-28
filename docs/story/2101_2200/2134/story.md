# Choose what opens in the map editor

## Result

The editor starts empty and File lists recent maps and mods. A mod opens without choosing a map.
One click selects a unit. A double click or right click opens its small window with Apply.
Hold Ctrl to turn a unit or the selected units together.

## Authority

- Owner: open the editor empty and let the map maker choose the window, map, unit view and direction in both games.
- DIV-4482 covers the authored direction and the random draw it replaces.
- R2-ASSET-313 bounds the installed values at +0x20. R2-ENGINE-2653 covers the two actor builders.

## Rules

1. File offers New, Open and recent lists. A missing entry says why. The last loose map closes to an empty editor.
2. W chooses no map unless the open map belongs to the mod. Closing its last map returns to W.
3. Click, drag, box and Shift select units. Double or right click opens properties. Picks and brushes keep priority.
4. Units open small with Apply. Details and Compact switch one draft independently of the profile.
5. Ctrl and left or right click turn one step clockwise or back. A selected unit turns the selected units in one undo.
6. Opening a map keeps the Map panel open or closed as the author left it.
7. Both games keep authored directions across a map save. Turning never overwrites unknown upper data in ROM2.
8. F1 and window commands describe the same gestures. State names the recent list and unit view.
9. Clicking or dragging the unit already open keeps the view and applies its draft.

## Code

| kind | its one builder | change |
|---|---|---|
| File | `toolButtons` | open either recent list through `recentSpec` |
| mod | `openWorkspace` | leave mission choice to the map maker |
| map | `showDoc` | keep the panel choice |
| pointer | `MapEditor.Pointer` | route free clicks through `unitClick` |
| unit | `unitModes` | two views share Apply |
| batch | `commandApplyToRecords` | one field value per unit |
| direction | `Field` | use the tagged ROM2 word for facing |
| help | `editorKeyRows` | explain File, W, views and turns |

## Proof

| test | rules |
|---|---|
| `TestEditorStartsEmptyOrOnThePathItIsGiven` | 1 |
| `TestRecentListOpensAndForgetsTheLastMapsAndMods` | 1 |
| `TestCloseMapKeyClosesTheShownMapAndTheLastMap` | 1 |
| `TestEditorOpensAMissionModWithNoMapOpen`, `TestLastMapLeavesTheModDraftOpen`, `TestSecondModListsMapsBeforeOneOpens` | 2 |
| `TestEditorUnitClickOpensTheSummaryMode` | 3, 4 |
| `TestEditorUnitWindowIgnoresTheRecordView` | 4 |
| `TestUnitTurnAndRightClick` | 3, 4, 5, 9 |
| `TestUnitSelectionTurnsInOneUndo` | 5 |
| `TestMapPanelOpensFromTheMapMenu` | 6 |
| `TestSecondUnitFieldsEditSingleFieldSaveReloadAndUndo` | 7 |
| `TestMapEditorKeyTableRowsAreComplete` | 8 |
| `TestMapEditorMCPKeepsRealModelHistoryAndSavedBytes` | 3, 8 |

Release tests at the release: `TestReleaseMapEditorUnitWindowFrames`, `TestReleaseMapPanelFrames`.

## Open debt

none
