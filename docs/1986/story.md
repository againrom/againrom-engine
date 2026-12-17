# The map editor's Structures page edits a mod's structure classes

## Result

The map editor's Structures page adds a mod's structure classes from PNG pictures, edits their name,
footprint, health, info window and pictures, and removes them. A saved game keeps a placed mod class
with its health and its pictures. A class a map places is asked about before it is removed.

## Authority

- Owner: «Нужен механизм добавления построек и объектов (можно пока без деревьев): id, спрайт в игре,
  разрушенный спрайт в игре, здоровье, можно ли навести и показать в инфо-окне, спрайт инфо-окна. А rom2
  затем будет таким же способом добавлять.»
- Owner: «Делаем этот функционал.» «Делай не спрашивай.»

## Rules

1. Adding a class from a PNG takes its key from the file's name, its footprint from the picture's cells and health 100.
2. Editing a class writes its name, footprint rows, health, hover and pictures into data/structures.toml and holds them.
3. A picture whose width or height is not whole cells, and a number outside its range, are refused with no change.
4. Removing a class a map places, or that moves a placed class's number, asks first; confirmed removes it.
5. A saved game loads a placed mod class back with the same class and a damaged or destroyed health and picture.

## Code

| kind | its one builder | change |
|---|---|---|
| mod data kind | `dataKinds` in `pkg/mod/kinds.go` | unchanged |
| structure class set | `setModStructures` | unchanged |
| editor mod page | `workspaceScopeRows` rows with `pageRows` | one more row, `structuresRows` |
| file picker | the `Pick` field of a text field + `modAssets` import | one more asset folder `structures` |
| maps scan | `mapsHolding` | extracted from `groupPainters`, which now calls it |
| palettes | `structurePalettes` | unchanged |

## Proof

| test | rules |
|---|---|
| `TestStructuresPageEditsAClass` | 1, 2, 3, 4 |
| `TestModStructureClassSurvivesSAVRoundTrip` | 5 |

Release tests at the release: none.

## Open debt

- Object classes (the object catalog: trees and decorations) are story 1987.
- Animated and partly blocking footprints.
- The second game's import: path setting, palette source and copy on placement.
