# Ctrl+C asks what to copy, Ctrl+V pastes exactly that

## Result

Ctrl+C on a selection box opens a small window with a tick box for each layer the box holds: ground tiles,
heights, trees and objects, and the units, structures and sacks in it with their counts. Ctrl+V then pastes
exactly the ticked layers, in the same map, another open map or a new map, and leaves every other layer of the
place it lands on as it was; the see-through ghost in hand shows only those layers. Don't show again keeps the
ticks for later Ctrl+C; the Tools menu row Ctrl+C: what to copy changes them or shows the window again.

## Authority

- Owner: «по клику ctrl + C открывается окно с предложением, что копировать: ландшафт, высоты, юниты, постройки,
  деревья и тд»; «в окне можно выбрать "больше не показывать" при этом оно запоминает что выбрано»; «само окно
  потом можно настроить где-то еще в редакторе»; «по вставке вставляется ровно то что скопировали».

## Rules

1. Ctrl+C on a selection box opens the copy window and copies nothing until Copy is pressed.
2. A clip of chosen layers pastes those layers alone; each layer not chosen stays as the target held it.
3. With Don't show again ticked, the choice is kept in the editor's profile and Ctrl+C copies it without the window.
4. The Tools menu row opens the window with the kept choice; Save with the box unticked shows it again.
5. Ctrl+C on a record group with no selection box copies the records, with no window.

## Code

| kind | its one builder | change |
|---|---|---|
| question window | `pkg/ui/mapeditorquestion.go` questionSpec | copy window as one question, Copy or Save |
| tick box | `popupGrid` cells, Ticked and Pressed | one column of boxes, as the party window's |
| editor profile file | `pkg/ui/mapeditorsidepanels.go` readPanelProfile, bytes | entry `copy`: skip, quiet |
| copied clip | `pkg/game/mapinspectionselection.go` selectionClip | Only and Layers: the layer filter as data |
| terrain patch paste | `pkg/mapedit/patch.go` PastePatch | a nil plane is left as it stands |
| paste ghost | `pkg/ui/mapeditorplacement.go` pastePlacement | ground and objects by the clip's layers |
| menu row and key row | `pkg/ui/mapeditortoolbar.go` toolButtons, editor key table | Tools row `copylayers` |
| words | `pkg/words/text/en`, `ru` strings.toml | `editor.copylayers.*` |

## Proof

| test | rules |
|---|---|
| `TestHostAreaCopyOfChosenLayersPastesOnlyThose` | 2 |
| `TestCopyWindowKeepsTheChoiceItWasToldNotToShow` | 1, 3, 4 |
| `TestBoxCopyTakesTheTerrainUnderTheBox` | 5 |

Release tests at the release: `TestReleaseMapEditorTerrainPatchPastesTerrainHeightsAndTrees` (EN and RU installs).

## Open debt

- The ghost's layer filter has no focused test (owner: no hard tests for the editor); the window's capture is in
  the review notes.
- The MCP commands `copy_records` and `copy_between_maps` copy every layer; no layer argument.
