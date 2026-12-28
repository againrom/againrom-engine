# The map editor grows and shrinks a map by dragging its edge

## Result

In the map editor of both games the map maker can pull any edge or corner of the open map outward or
inward, and the map changes size by one cell for each cell of the drag. The opposite edge or corner keeps
its cells and its place on screen.

The pointer shows which way the edge or corner under it stretches. While
dragging, the editor outlines the new map border and shows the new width and height; on release the resize
is one edit and one undo step. A shrink that would cut off records asks first: it names them and removes them
only on consent. A script node that cannot be removed stays and is counted.

## Authority

- Owner: «надо добавить вариант сужения/увеличения карты. можно просто потянуть и стянуть по краям карты в редакторе»,
  «шаг 1 клетка +-».
- Owner: «растяжение должно быть всегда в одну сторону, а не зеркально», «нужен оверрайд в виде "я все равно хочу
  продолжить" и пусть режет».

## Rules

1. Dragging any map edge or corner outward or inward changes the map by one cell per cell of drag.
2. The opposite edge or corner keeps its cells, and its place on screen, on every side.
3. While dragging, the editor draws the new map outline and its width x height size.
4. One drag is one edit and one undo step; a shrink that cuts off records asks first, a pull outward never asks.
5. Over a border that can be taken, and while it is held, the pointer is the stretch pointer of that side.
6. A condition or action whose removal is refused stays through a cut; its cell moves with the ground, also off the map.
7. The question and the notice after a cut count the nodes left with a cell off the map or a removed record.
8. The map report names each such node under `script-cell` or `script-reference`.

## Code

| kind | its one builder | change |
|---|---|---|
| map edge resize gesture | `pkg/ui/mapeditorcommands.go` `commandResizeMap` | drag calls the one map resize builder on release |

## Proof

| test | rules |
|---|---|
| `TestMapEdgeDragResizesThroughTheOneBuilder` | 1, 2, 3, 4 |
| `TestMapEdgeCutAsksAndKeepsTheOtherSides` | 2, 3, 4, 5, 7 |
| `TestResizeKeepsWhatItCannotRemoveOrDidNotPutOutside` | 4, 6 |
| `TestResizeMapCommandIsOneUndoStep` | 4, 6, 7, 8 |

Release tests at the release: none.

## Open debt

- none
