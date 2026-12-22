# A new world-map point gets a full dotted road

## Result

A mission point a modder places on the world map now shows a full dotted road
from the town exit, or from the last mission won, to the point. The road follows
the map's own roads as far as they go and runs straight over the last stretch.
Before, the road to a new point showed a single dot. The map editor's Test path
button and the game draw the same road.

## Authority

- Owner: «я поставил новую точку с миссией на карте, выход из города -- крестик рисуется нормально,
  но видимо тропа путь не находит и показывает только одну точку отрисовки. есть возможность
  рисовать какой-то полный путь?»
- TOWN-119: the road is the road mask's corridor pixels between two node pixels, computed, not stored.
- DIV-129 (straight-line fallback, now pixel-dense) and DIV-6667 (a point off the mask joins it at the nearest node).

## Rules

1. A road to a point that is not on the road mask holds one point per pixel, so the dots are 8 pixels apart.
2. A point off the mask joins the roads at the nearest crossing, on both ends, and the road runs the roads between them.
3. When no chain exists or the way is over three times the straight line plus 40 points, the road is the straight line.
4. A road between two points on the mask is unchanged.

## Code

| kind | its one builder | change |
|---|---|---|
| world map road | `worldMapRoute` in `pkg/game/worldmap.go` | off-node ends join the graph; fallback step is one pixel |

Cause: the fallback line held a point every 10 pixels and the road drawer
(`pkg/ui/worldmap.go`, stride 8) takes every 8th point, so a road under 80
pixels drew one dot. Stored pictures are not involved: the original computes
the road from the mask (`TOWN-119`), so no trail drawing was added.

## Proof

| test | rules |
|---|---|
| `TestWorldMapRouteFallsBackWhenEndpointIsNotANodeOrMaskIsMissing` | 1, 2, 3, 4 |

Release tests at the release: none.

## Open debt

- none
