# A building on a map can carry its own name

## Result

In the map editor you open a building that stands on the map and type its name.
The game then shows that name on the building's card and in an inn errand that names the building.
Before, only the name of a whole kind of building could be changed, and only for a kind the mod had added.
The name stays when the building is ruined and after you load a saved game.
A map with no names plays and saves as before.

## Authority

- Owner: «Надо позволить переименовывать здания на карте», «В редакторе я имею в виду».
- DIV-6924: the name is the project's own; no claim gives one placed building a name in either game.
- `MENU-071` (High for the lines): the readout of a structure shows the text line of its class.
- `ALM-TRIG-046` (Medium for this field): the word a script names a structure by; it is the key of the page.

## Rules

1. When a placed building's window is open, in either view and either game, it has a Name line.
2. When the Name is empty, the line shows the class's name and the building keeps it.
3. When a name is over 32 characters, it is refused, as a unit's is.
4. When a building has a name, the list, the title, the tip and the script's choices show the name and the class.
5. When a name is saved, it is one line `<number>=<name>` of `structures.txt`; the map file does not change.
6. When a building's number is 0, no name is taken; buildings that share a number share the name.
7. When a building is copied or pasted, the copy has a number of its own and no name.
8. When a building is deleted, its line stays; when its number is changed, the line follows it.
9. When the game shows a named building on its card or in an errand, it shows the name, not the class's.
10. When the building is ruined or a SAVE is loaded, the name is the same.
11. When a line of either names page is bad, the map check names the file and the line.
12. When a map is copied to another mod, the page goes with it.
13. When a Russian second-game install reads a names page in UTF-8, CP866 or CP1251, the right letters show.
14. When a names page starts with a byte-order mark, its first name stays in the editor, the save and the check.
15. When a second-game map's texts folder holds another file, the map opens and shows its names.
16. When an edited second-game mission text is saved outside a mod, the save says so and the text stays unsaved.
17. When a name is undone after a save, the next save takes its line off the page.

## Code

| kind | its one builder | change |
|---|---|---|
| own name of a placed record | `pkg/game/mapplacednames.go` placedNameRows | units' builder; structures are its second row |
| record field | `pkg/game/mapinspectionedit.go` recordSections | the structure row gets the name field |
| record label | `pkg/game/mapinspection.go` structure records | own name before the class |
| mission page list | `pkg/game/mapmessagestore.go` missionPageFiles | holds the new page |
| map check rule | `pkg/game/mapcheck.go` mod-message-text | names bad lines of both pages |
| mission page serving | `pkg/game/modmission.go` SetModMissions | names pages served in the install's file bytes |
| structure draw | `pkg/game/world.go` structureDraws | carries the own name to the card |
| structure card name | `pkg/ui/inspection.go` structureCardName | own name first |

## Proof

| test | rules |
|---|---|
| `TestEditorStructureNameInBothViewsAndGames` | 1, 2, 3, 4, 5, 8, 14, 15, 16, 17 |
| `TestStructureNameReachesTheGameAndSurvivesSAV` | 6, 9, 10, 11, 14 |
| `TestStructureCardNameIsTheInstalledBuildingName` | 9 |
| `TestUnitNamesPageReadsAndWritesItsLines` | 5, 6 |
| `TestModServesTheUnitNamesPage` | 13 |
| `TestCopyModMapsAddsAMapWithItsTexts` | 12 |
| `TestCopyBetweenMapsPlacesWhatCopyAndPastePlace` | 7 |
| `TestEditorUntouchedMapWritesByteEqual` | 5 |

Release tests at the release: `TestReleaseInspectionLivePanels`, `TestReleaseSecondGameMinimapMarks`,
`TestReleaseMapEditorUnitCardNamesShowRussianLetters`, `TestReleaseModMissionTextsAreEncodedForTheInstall`.

## Open debt

- A second-game unit's window has no Name line, though the game reads a unit's name in both games.
- DIV-6924: the line of a deleted building names the next building that takes its number, as a unit's line does.
- A name undone after a save that also left a mission text unwritten stays in the file until the text is saved.
- No network game was run; each computer reads the page from its own copy of the mod.
