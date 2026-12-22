# The unit window opens on second-game maps

## Result

On a second-game map, opening a placed unit in the map editor shows the unit window of the first game, in its normal
and detailed modes. Its rows are the second game's unit fields; its card and sprite come from the same builder that
draws a first-game unit. An edit made in the window is one undo step and writes the field as the field window writes it.
The field window and the record card keep working where they are reached.

## Authority

- Owner: «сперва достигаем паритета по этим пунктам в rom2 редакторе» — the second-game editor gets what the
  first-game editor has; the unit window is built by the same builder, the first game being profile data of it.
- Owner, on the unit window: the normal mode is a reduction of the detailed one, one code.
- R2-ENGINE-1510, R2-ENGINE-1511, R2-ENGINE-1512, R2-ASSET-313, R2-ASSET-314, R2-ASSET-315, R2-ASSET-316: the
  unit fields the window lists.

## Rules

1. A second-game unit opens the unit window, with its normal and detailed modes.
2. Every second-game unit field is a row of the window, in a section of it.
3. An edit in the window is one undo step and changes the bytes the field window's write changes.
4. The first game's unit window is as before.

## Code

| kind | its one builder | change |
|---|---|---|
| unit window and its modes | `pkg/ui/mapeditorobject.go` objectSpec native branch, `pkg/ui/mapeditorunitcard.go` | none |
| unit field sections | `pkg/game/mapinspectionedit.go` unitSections | applied where the edit row says `unitWindow` |
| unit window seam | `pkg/game/mapeditrow.go` editRows | second row offers the unit settings seam, `unitWindow` set |
| unit fields and writer | `pkg/mapedit/second.go` secondUnitFields | none |
| record card | `pkg/game/mapinspectionedit.go` recordFieldDetails | none |
| unit picture | `pkg/game/mapinspectionunitsettings.go` UnitSettings | none |

## Proof

| test | rules |
|---|---|
| `TestSecondUnitOpensTheUnitWindowInBothModes` | 1, 2 |
| `TestSecondUnitWindowEditIsOneUndoStepAndTheFieldWrite` | 3 |
| `TestEditorUnitWindowNormalModeIsTheDetailedModeReduced`, `TestEditorAnimalOpensThePersonsUnitWindow` | 4 |
| `TestEditRowsHoldBothFormats` | 4 |

Release tests at the release: none.

## Open debt

- `pkg/ui/screens/unitcompact.json` still describes a compact view the editor does not read.
- The unit card of a second-game unit states what the shared builder gives it; the second game's stats are not stated.
