# The map editor opens on a start page with the last maps and mods

## Result

The map editor now opens on a start page. It has two columns, Map and Mod. Each says in one line what
it is for, has its New and Open buttons, and lists the last maps or mods with where they belong and
when they were last open. A press on a line opens it. A map or mod that was deleted or moved stays
grey with its path, says in one line what is wrong, and can be taken off the list.
The File menu shows the page again at any time without closing what is open.

## Authority

- Owner, on the board: the shown picture of the start page is built as shown, and the program opens
  on the start page every time.
- Owner: a save makes a backup copy and saves at once without a question. The page itself closes and
  saves nothing; opening from it goes through the open route and its save.

## Rules

1. Started with no map and no mod, the editor shows the start page.
2. A map, a mod folder, its manifest or a packed mod on the command line opens at once.
3. The page lists up to 12 last maps and 12 last mods, newest first, kept in the editor's profile.
4. A map of a mod shows the mod's title; a map of no mod shows its path.
5. Two copies of one mod are two lines, and each shows its path.
6. A press on a line opens the map with its mod, or the mod; a map or mod open already is gone back to.
7. A line whose file is gone is grey, shows its path, and a press says the reason above the columns.
8. The Take off button of a grey line takes it off the list; no file is touched.
9. The page shown over an open map closes nothing, and Esc returns to the map.
10. The MCP calls `open_recent` and `forget_recent` do the same by number and tell no path, on a failure too.
11. Every way out of a changed mod asks, and Save writes the mod first; only a map of no mod saves it unasked.
12. The disk is read for each line beside the window; a line not answered yet shows its name and path.

## Code

| kind | its one builder | change |
|---|---|---|
| editor window description | `pkg/ui/screens/start.json` with `popupDesc.build` | the start page |
| list popup | `pkg/ui/mapeditorwindow.go` `listWindows` | the row `start`, a face of the catalogue layer |
| editor profile file | `pkg/ui/mapeditorsidepanels.go` `panelProfile` | the entry `recent` |
| home of a map | `pkg/game/mapeditoropenmaps.go` `modOfMap` | asked for each line of the page |
| contents of a mod | `mod.DescribeMissions`, `mod.MapList`, `readHeldRows` | counted for a mod's line |
| open commands | `Open`, `openMod`, `openAnyQuestion` | asked by the page's lines and buttons |
| unsaved-changes question | `askLeave` with `unsaved` | counts the mod; its Save is `saveModAlone` with no map |
| MCP command | `typedCommand` | `open_recent`, `forget_recent` |

## Proof

| test | rules |
|---|---|
| `TestStartPageOpensAndForgetsTheLastMapsAndMods` | 3, 4, 5, 6, 7, 8, 9, 10, 11, 12 |
| `TestEditorStartsOnThePageOrThePathItIsGiven` | 1, 2 |

Release tests at the release: none.

## Open debt

- Two editors open at once each keep their own lists; the last one to write the profile wins.
