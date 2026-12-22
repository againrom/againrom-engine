# A mod adds its own objects, trees and decor, to the map editor and to play

## Result

A mod can declare object classes in a data file with PNG pictures: a name, a picture and whether the class is a tree.
The editor lists each in its object palette (Trees or Decor), a map places it by its placement byte, and play and the
editor draw it as the install's own object classes. The map file and the save already carry the placement byte, so
neither format changes.

## Authority

- Owner: mods add structures and objects; story 1985 landed the structures and named objects as its open debt.

## Rules

1. A row gets the next free placement byte above the install's highest class, in key order; an off row keeps its byte.
2. The class draws its one picture, centred on its cell with the bottom edge on the cell's bottom edge.
3. The editor lists the class under Trees when the row says `tree`, else under Decor, with the row's name.
4. A mod with no objects file, and every install class, behave as before.
5. Too many rows, an unreadable PNG or a side over 256 pixels is refused naming the mod, file and line.

## Code

| kind | its one builder | change |
|---|---|---|
| mod data kind | `dataKinds` in `pkg/mod/kinds.go` | one more row: `objects`, read, written and drafted like structures |
| object class set | `staticsOf` result `terrain.StaticSet`, applied by `modDataAppliers` | the mod's classes join a copy of the set; `StaticClass` carries a name and tree flag for them |
| frame from pixels | `cellFrames` in `pkg/game/modstructures.go` | the one palette and pixel conversion, shared with structure pictures |
| editor object list | `objectBrushRows` in `pkg/game/mapinspectionbrush.go` | a class the catalog lacks takes its own name and palette |
| editor context | `editorContext` in `pkg/game/mapeditormodcontext.go` | carries the object set and list beside the structure set |

## Proof

| test | rules |
|---|---|
| `TestModObjectClassIsListedPlacedAndDrawn` | 1, 2, 3, 4 |
| `TestObjectRowsMergeWriteAndRefuse` | 1, 5 |

Release tests at the release: none.

## Open debt

- An editor page to add, edit and delete object rows; the file is written by hand.
- Animation, a destroyed or felled picture, partly blocking footprints and fire or bird behaviour: the install's
  registry holds them as data a row does not express yet.
- A SAV round trip witness of a placed mod object; the map file round trip is witnessed.
