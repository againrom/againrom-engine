# A mod adds its own structures to the map editor and to play

## Result

A mod can declare structure classes in a data file with PNG pictures: a picture, a destroyed picture, a health, a
footprint, whether the cursor shows an info window and the picture and name that window shows. The editor lists
them in its palettes, a map places them, and play draws, blocks and destroys them as it does the install's own
classes. The second game's import will write rows of this same kind later.

## Authority

- Owner: «Нужен механизм добавления построек и объектов: id, спрайт в игре, разрушенный спрайт в игре, здоровье,
  можно ли навести и показать в инфо-окне, спрайт инфо-окна. А rom2 затем будет таким же способом добавлять.»

## Rules

1. A row gets the next free class id above the install's, skipping the world's behaviour ids; an off row keeps its id.
2. The class draws its picture, and its destroyed picture once the structure is destroyed.
3. The class blocks its footprint and has the row's health; health 0 is indestructible.
4. The cursor shows the info window with the row's name and picture, or none when the row says no hover.
5. The editor lists the class under Structures when it has health and under Objects when it has none.
6. A mod with no structures file, and every install class, behave as before.

## Code

| kind | its one builder | change |
|---|---|---|
| mod data kind | `dataKinds` in `pkg/mod/kinds.go` | one more row: `structures`, read, written and drafted like speakers |
| structure class set | `LoadStructures` set in `pkg/game/structures.go` | the mod's classes join the set copy, same class type |
| Buildings table | `data.NewRowOverlay` | the mod's rows lie over the install's collection |
| editor palette | `structurePalettes` in `pkg/game/mapeditorpalettes.go` | unchanged; reads the context's set |
| editor context | `editorContext` in `pkg/game/mapeditormodcontext.go` | carries the structure set beside the table |
| info window | `inspectionPanel` in `pkg/ui/inspection.go` | the class may admit or refuse it |

## Proof

| test | rules |
|---|---|
| `TestModStructureClassIsPlacedAndDrawnDestroyed` | 1, 2, 3, 5, 6 |
| `TestStructureClassSaysItsInfoWindow` | 4 |

Release tests at the release: none.

## Open debt

- An editor page to add, edit and delete structure rows with the host-file question; the file is written by hand.
- Object classes (the object catalog: decorations and trees) and animated or partly blocking footprints.
- A SAV round trip witness of a placed mod class; the map file round trip is witnessed.
- The second game's import: path setting, palette source and copy on placement, writing rows of this kind.
