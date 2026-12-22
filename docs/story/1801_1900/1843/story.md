# A click on a placed unit opens a small card with a Details button

## Result

In the map editor, a click on a placed unit opens a small card: the unit's face as the unit window draws it, the
unit's name in the title and one Details button. Details turns the same window into the full unit window on the
same unit, in the mode the map maker last chose; closing it returns to the map. The card is the unit window's third
mode, on first-game and second-game maps alike. Placing units from the Units tab still opens no window.

## Authority

- Owner, thirteen editor items, item 2: a unit click opens a small window with the portrait and a «Подробно» button
  that opens the full unit window; the small window is a mode of the one unit window, not a second window.
- Owner, on the unit window: «"обычный" это просто РЕДУКЦИЯ "детального"» — a mode is the detailed one reduced.
- Owner, Units tab placing: «при клике на юнита не открывать больше промежуточное окно» — a placing press opens none.

## Rules

1. A map click on a placed unit opens its window in the summary mode: the face, the name and Details only.
2. Details turns the same window, on the same unit, to the mode the editor profile chose; Escape then closes it.
3. A unit opened other than by a map click opens in the profile's mode, as before.
4. The summary is a row of the unit window's mode table: the detailed rows less all but the face; no game branch.
5. On the Units tab a map press places a unit and opens no window.

## Code

| kind | its one builder | change |
|---|---|---|
| unit window and its modes | `pkg/ui/mapeditorobject.go` objectFieldRows, `pkg/ui/mapeditorunitcard.go` unitModes | third row: doll section only, no card, no edits, Details as the switch |
| map press on a record | `pkg/ui/mapeditormove.go` selectAt | a chosen unit opens the summary; Select and closing clear it |
| view switch | `pkg/ui/mapeditorplain.go` switchView, viewCaption | the summary's switch turns to the profile's mode |
| person figure | `pkg/ui/mapeditorwindow.go` drawObjectFigure | reads the unit's card where the mode shows none (unitSubject) |
| unit face | `pkg/game/mapinspectionunitsettings.go` UnitSettings, speakerResolver | none |
| editor words | `pkg/words/text/en/strings.toml`, `pkg/words/text/ru/strings.toml` | `editor.unit.details` |

## Proof

| test | rules |
|---|---|
| `TestEditorUnitClickOpensTheSummaryMode` | 1, 3 |
| `TestEditorUnitSummaryDetailsOpensTheUnitWindow` | 2 |
| `TestEditorUnitSummaryModeIsTheDetailedModeReduced` | 4 |
| `TestEditorUnitPlacementPressOpensNoWindow` | 5 |

Release tests at the release: none. Evidence: `review/story1843-editor-unit-card/`.

## Open debt

- The second-game synthetic map gives its units no face; an installed second-game person's face is not checked.
- A size the map maker dragged the unit window to also holds for its card until another record opens.
