# One map editor for both games

## Result

One editor opens maps and mods of both games. Opening a map or a mod turns the window into the editor of its game:
tabs, palettes, lists, checks, pictures, texts and test play follow. Before, a map of the
other game opened over the data of the wrong install, so its units, names and pictures were missing or wrong.

This is the first of two parts. The starter still asks which game to edit, and File > New makes a map of the game shown.
Asking in the editor instead, and one list with the maps of both games, are the second part.

## Authority

- Owner: one map editor for both games, which becomes the editor of the game whose map or mod it opens.
- Decision: a folder chosen in the editor is kept in the starter's list of folders, by the one writer of `starter.ini`.
- Decision: the menu keeps the language and the fonts the editor started with.

## Rules

1. A map file is of the game its header names. A map of an install carries its game in the last maps.
2. A mod is of the game its manifest names. One that names none is of the game all its maps are of.
3. A mod for both games is asked about once while the editor runs, and only when both games have a folder.
4. A game with no known folder is named, and its folder can be chosen. Any other folder is refused and asked again.
5. What does not open changes nothing: the map, tabs, mod, undo, recovery copy and message place stay.
6. A change of game closes what was open, through the question about unsaved work, and clears the copy buffer.
7. The inspector in use alone states the game. The window holds what `dress` sets at each change.
8. A tool call never waits for a person: it is refused and names the argument `game` or the game with no folder.
9. A chosen folder joins the starter's list and no other key moves. If that cannot be written, the editor says so.
10. The menu keeps its language, names of things follow the install shown, and both languages show their letters.
11. Runs without a window (`-check`, `-list`, `-snapshot`, `-out`) keep the one install they are given.
12. The last maps and mods hold those of both games. A map of the other game's install names its game.

## Code

| kind | its one builder | change |
|---|---|---|
| install in the editor | `MapInspector` | `EditorGames` holds one per game |
| what the window holds of an install | `MapInspector.dress`, `MapEditor.SetGame` | made out of `Editor` |
| map source | `ParseMapSource` | reads the game of an install's map |
| open a map, a mod | `MapEditor.request`, `openMod`, `modSetField` | ask `askGame` first |
| question | `promptTable` | rows for the game, its folder and a typed folder |
| starter's settings | `launch.WriteStarterINI` | moved from the starter, with `AddBase` and `BaseOfGame` |
| tool arguments | `recentTargets`, the catalogue, the mod fields | `game` |

## Proof

| test | rules |
|---|---|
| `TestEditorBecomesTheGameOfWhatItOpens` | 1, 2, 3, 4, 5, 6, 7, 8, 10, 12 |
| `TestKeepStarterBaseAddsOneFolderToTheStartersList` | 9 |
| `TestParseMapSourceAnswersEachKind` | 1 |
| `TestRecentListOpensAndForgetsTheLastMapsAndMods` | 5, 12 |
| `TestEditRowsHoldBothFormats` | 12 |
| `TestEditorStartsEmptyOrOnThePathItIsGiven` | 11 |

## Open debt

The second part: New map and New mod ask the game, the starter does not, and the list of maps shows both games.
