# The editor opens without the question which game

## Result

One click on Editor in the starter opens the map editor, empty and with no question. Before, the starter
asked which game to edit. The editor now asks when the answer matters: File > New map and File > New mod ask
which game the work is for.

The list of maps shows the maps of both games, each group under the name of its game. A game whose folder is not known
is named there, and the folder can be chosen on the spot.

## Authority

- Owner: one map editor for both games, which opens without a question about the game.
- Decision: DIV-7794, which said when the editor asks for the game, says so now.

## Rules

1. The Editor line of the starter opens the editor at once and leaves the selected game as it is.
2. The editor starts over the selected folder, else the first usable one. With none the starter says what is missing.
3. File > New map asks the game, then the size and the mode, also when one folder is known.
4. File > New mod asks the game, shows the form of a mod of that game, and the manifest names the game.
5. The form names its game and can ask again; the typed ID and name stay.
6. A game with no known folder is named and its folder can be chosen, by the way an opened map uses.
7. The list of maps groups its rows by game. A row that reads like one of the game shown ends with its game's name.
8. A game with no folder has a row that asks for it and shows the list again.
9. The names of a Russian install are drawn by its code page, also beside an English menu.
10. A tool call names the game of a new map or mod. With nothing open and no game named it is refused.
11. A map of a mod with no text pages is not unsaved by being opened.
12. A cancelled question about unsaved work before a new or another mod leaves the window as it was.
13. In the Mod mode with no map open the File menu and its keys act, and a key of the map alone does nothing.
14. Each game keeps its own party of a test play. The party kept before is the first game's.

## Code

| kind | its one builder | change |
|---|---|---|
| starter's plan for the editor | `mapEditorPlan` | `editorBase` picks the folder |
| question about the game | `askNeed`, `gameChosen` | also for new work, from `askNewGame` |
| new map | `askNewMode`, `request` | the source may name the game, by `NewMapOfGame` |
| new mod | `openMod`, the start page | `rom2:` stands for a new mod of that game |
| list of maps | `catalogRows` | goes over `listedGames` |
| a game's maps | `editorMaps` | `EditorGames.GameMaps` marks the other game's |
| a mod's texts | `takePages` | `textsOf` uses it |
| party of a test play | `testPartyKeep`, `testPartyMember` | `testPartyKeptAs` gives the key |

## Proof

| test | rules |
|---|---|
| `TestFrontPageChoices` | 1, 2 |
| `TestFrontPageStates` | 1, 2 |
| `TestNewWorkAsksItsGameAndTheListShowsBoth` | 3, 4, 5, 6, 7, 8, 9, 10, 12, 13 |
| `TestEditorBecomesTheGameOfWhatItOpens` | 6, 11 |
| `TestThePartyOfEachGameIsItsOwn` | 14 |
| `TestModWindowOpensWithNoMapOpen` | 13 |
| `TestParseMapSourceAnswersEachKind` | 3 |

## Open debt

The kind of the hero and the switch between the mission's party and the chosen one stay shared by both games.
