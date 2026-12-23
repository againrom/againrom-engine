# Units find their way over bridges and through doorways at the price the original gives them

## Result

A bridge deck and every other cell a building opens are now easy ground for the way search, as in the original.
A unit sent across water or past a wall prefers the bridge where two ways are about equally long.
Before, the search still counted the water, sand or rock below the deck, while the step already walked it at the
deck's speed. The rule holds in both games. A map with its own price for cracked ground now changes these ways too.

## Authority

- `TERR-STRUCT-071` (High, first game): a footprint cell whose blocking bit is clear opens and costs CostCracked.
- `R2-ENGINE-4545` (Medium, second game): the refresh writes the same byte, and the route search adds that byte.
- `R2-ENGINE-1212` (High, second game): the setter and the refresh of a building's cells.
- `MOVE-086`, `SAV-LOAD-057`: no save of the original holds the cost; a LOAD takes the ground's until a recompute.
- `DIV-6475`: our save writes a cell's current cost where it differs from the map's.

## Rules

1. When a building opens a cell, the way search and the step both price it at the installed cracked-ground cost.
2. When a cell has cell planes, the way search reads the plane's cost byte, the byte the step reads.
3. When a building opens a cell, its cell record keeps the cost of the ground below, and a save writes that cost.

## Code

| kind | its one builder | change |
|---|---|---|
| cost a route search reads | `searchCostAt` in `pkg/sim/areacost.go` | reads the cell plane on every cell, not only a layered one |

## Proof

| test | rules |
|---|---|
| `TestRouteSearchPricesAnOpenedBuildingCell` | 1, 2, 3 |
| `TestReleaseOpenedBuildingCellsHaveOneCost` | 1, 2 |

Release tests at the release: `TestReleaseOpenedBuildingCellsHaveOneCost`.

## Open debt

- A World built without an install's `map.reg` holds no cell planes and prices a deck as the ground below it.
  No mission a player starts or loads from an install is such a World.
