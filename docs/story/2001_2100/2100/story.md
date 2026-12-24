# Every map of the editor has one home and one save

## Result

A row under the top bar of the map editor names where the open map lies: a mod, or a file of its own.
The row also says when it was saved and lists by name each thing that is not saved yet.
Ctrl+S saves the map and its texts, and a new command saves the whole mod.
A map that is in no mod is added to one, or made into a new one, by its own command that shows the path first.
When a save cannot write something, a window names it, says why and shows where the copy of the work is.

## Authority

- Owner: Ctrl+S writes the map and its texts, "Save mod" the whole mod.
- Owner: a map of no mod closes the open mod, whose unsaved work is written first; one home at a time.
- Owner: the home and the marks stand in a row of their own; known buttons keep their places.
- Owner: «Надо явно показывать, что изменения применились и карта сохранена».
- Owner: «Делай запасную копию и сохраняй сразу без вопроса».
- DIV-3210: the save of a map and the ways into a mod.

## Rules

1. When a map is open, the row names its home, the state of the last save and each unsaved part.
2. When Ctrl+S is pressed on a map of a mod, the map and its texts are written and the mod's other work stays unsaved.
3. When Save mod is chosen, the mod's pages and every open map with changes are written.
4. When a map of no mod is opened, the open mod is saved and closed; its folder is not touched after that.
5. When a map of no mod is saved, only its own file and the texts beside it are written.
6. When a map is added to a mod, the copy is the open map and the first file no longer changes.
7. When a map of no mod needs a thing of a mod, the editor refuses and makes no mod by itself.
8. When a part cannot be written, the rest is written and the part, the reason and the copy are shown.
9. When a map of a mod is saved as a file outside the mod, that file is a copy and the open map stays the mod's.
10. When a step is undone after a change of home, the content goes back and the map stays in its new home.
11. When a mod with unsaved work and no open map is left, the editor asks; a map of no mod still saves it unasked.
12. When an act is refused or undone, the row names only work that is unsaved now.
13. When a map cannot be added to a mod or made into one, it keeps its first home and no new folder stays.

## Code

| kind | its one builder | change |
|---|---|---|
| home row | `pkg/ui/mapeditorhome.go` homeNow | new row of the bar's one builder |
| save into a mod | `pkg/game/modmapsave.go` saveIntoMod | takes the map alone or the whole mod; saveMapAlone writes the map when the mod cannot be written |
| unsaved question | `pkg/ui/mapeditorsavestate.go` unsaved | one rule for the open maps and the mod |
| save of a map of no mod | `pkg/game/mapinspectionedit.go` save | the only route of such a map |
| parts left out | `pkg/game/mapeditorhomesave.go` leaveOut | one list for the row, the window and the tools |
| change of home | `pkg/game/mapeditorhomesave.go` changeHome | add to a mod and make a mod |
| editor windows | `pkg/ui/mapeditorprompts.go` promptTable | four rows, two of them descriptions |
| editor keys and tools | `pkg/ui/mapeditorkeys.go` editorKeyRows | Save mod; three tools of the command interface |

## Proof

| test | rules |
|---|---|
| `TestAMapIsSavedInItsOneHome` | 1, 2, 3, 4, 5, 6, 9, 10, 13 |
| `TestAnIncompleteSaveNamesWhatItLeft` | 8, 11, 12 |
| `TestSaveOfOneMapDoesNotDependOnTheRestOfTheMod` | 2, 8 |
| `TestSaveGoesIntoTheModTheHostNames` | 2, 3 |
| `TestSaveKeepsTheWorkWhateverRefusesIt` | 8 |
| `TestSaveWritesTheOpenMapNoMissionNames` | 6 |
| `TestModSpeakerOnAnInstallMapSavesIntoAWritableMod` | 7 |

Release tests at the release: none.

## Open debt

- The grey switch of the row waits for the Mod mode of story 2101.
- The start page is story 2102.
