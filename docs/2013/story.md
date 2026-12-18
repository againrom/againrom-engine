# The other game's classes list in the map editor's palettes and are written to the mod on placement

## Result

A mod's main page has a Choose folder button for the other game's install: the choice is checked, and a
Сведения line names the game, its language and how many structures and objects it adds, or why it is refused.
The map editor's Structures and Objects palettes list every class of the other game in a group of their own with
its picture. Placing one on the map writes the mod's row and copies its pictures once, so the mod later works
without the folder; test play plays the placed classes, and an imported class shows its picture at once.

## Authority

- Owner: «где пикер?»; «ТОЛЬКО когда мы ставим что-то из этого списка, ТО ОНО ПРОПИСЫВАЕТСЯ в мод».
- Owner: «такого быть не должно» on the test play refusal of the placed classes.

## Rules

1. The Choose folder button opens the system folder window; a folder that is no install of the other game is refused.
2. The Сведения line names the folder's game and language and its structures and objects, or why it is refused.
3. The Structures and Objects palettes list every class of the other game in one group of their own with its picture.
4. Placing an other-game class writes its row and pictures once; a second one reuses it; a hand-written row stays.
5. Test play plays the mod with its placed imported classes; an imported or placed class shows its picture at once.

## Code

| kind | its one builder | change |
|---|---|---|
| folder dialog | `pkg/pathdialog` Show, the ChooseFolder kind | the main page's button asks it for the second-game folder |
| structure row add | `otherStructureRow` through `structureRowImport` | the palette placement stages the same row and pictures |
| palette tile | `NewRecordPreview` (`structureGridPicture`) | the other game's class and a class with no portrait draw their sheet |
| palette step | `NewRecordStep` "kind" | the other game's classes in one group with their palettes |
| import offer | `otherStructureClass`, `otherObjectClass` | one predicate for the pages, the palette and the count |
| map rules at mod load | `FrontEnd.SetModData`, `modMapInspector` | the rules run after the structures and read the merged set |

## Proof

| test | rules |
|---|---|
| `TestPalettesListTheOtherGamesClassesAndTheMainPageChecksItsFolder` | 1, 2, 3, 5 |
| `TestPlacingAnOtherGamesClassWritesItsModRowOnceAndTestPlayPlaysIt` | 4, 5 |

Release tests at the release: none.

## Open debt

- A first placement's ghost shows no picture until the row is written; the second shows it.
- A mod that fails the late structures view drops the missions' warnings from the report.
