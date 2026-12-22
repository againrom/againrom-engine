# The map editor grows and shrinks a map by dragging its edge

## Result

In the map editor of both games the map maker can pull any edge or corner of the open map outward or
inward, and the map changes size by one cell for each cell of the drag. The opposite edge or corner keeps
its cells. While dragging, the editor outlines the new map border and shows the new width and height; on
release the resize is one edit and one undo step. A shrink that would cut off objects is refused the same
way the existing resize command refuses it.

## Authority

- Owner: «надо добавить вариант сужения/увеличения карты. можно просто потянуть и стянуть по краям карты в редакторе»,
  «шаг 1 клетка +-».

## Rules

1. Dragging any map edge or corner outward or inward changes the map by one cell per cell of drag.
2. The opposite edge or corner keeps its cells, whether the drag is on a right or bottom edge or a left or top one.
3. While dragging, the editor draws the new map outline and its width x height size.
4. One drag is one edit and one undo step; a shrink that cuts off objects is refused as before.

## Code

| kind | its one builder | change |
|---|---|---|
| map edge resize gesture | `pkg/ui/mapeditorcommands.go` `commandResizeMap` | drag calls the one map resize builder on release |

## Proof

| test | rules |
|---|---|
| `TestMapEdgeDragResizesThroughTheOneBuilder` | 1, 2, 3, 4 |

Release tests at the release: none.

## Open debt

- none
