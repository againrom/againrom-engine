# The mod window has a page for the mod's own map objects

## Result

A mod author adds a tree, a bush or a stone of his own from a PNG picture in the mod window, renames it, chooses
the list it stands in, changes its picture and removes it. Before, the file was written by hand. The object stands
in the map editor's list at once and can be placed on the map before the mod is saved. The page works in both games.

## Authority

- Owner: mods add structures and objects («Нужен механизм добавления построек и объектов»).

## Rules

1. Adding an object from a PNG takes its key from the file's name and lists it under Objects.
2. A PNG over 256 pixels on a side is refused in the page's words, and nothing changes.
3. The name and the choice of list, Objects or Trees, are written into the mod's objects file.
4. An added object is in the editor's list at once, under its name, and the brush places it.
5. Saving the mod writes the row and its picture; the game's reader reads them back.
6. Removing an object a map places, or one before a placed one, asks first; confirmed takes out row and picture.
7. The import of an object of the other game stands on the Objects page, no longer on the Structures page.

## Code

| kind | its one builder | change |
|---|---|---|
| mod window page | `modPageWords`, `modScopePages`, `modRowPages` in `pkg/ui` | one more row each: objects |
| page of rows | `workspaceScopeRows` with `pageRows` | one more row, `objectsRows` |
| mod data kind | `dataKinds` in `pkg/mod/kinds.go` | unchanged |
| remove question | `classRemoveAsk` | made from the structures' question; both pages ask by it |
| class key from a file name | `classKeyOf` | takes keys, shared by structures, objects and creatures |
| picture rule | `modPictureRule` rows | the object picture in the page's words |

## Proof

| test | rules |
|---|---|
| `TestObjectsPageWritesAnObjectTheBrushPlaces` | 1, 2, 3, 4, 5, 6 |
| `TestStructuresPageImportsTheOtherGamesClass` | 7 |

Release tests at the release: none.

## Open debt

- The page has no read and write tool of its own, as the adjustments page: the tool list is at its size bound.
- An object that is switched off by hand shows only a line and its removal, as a structure does.
