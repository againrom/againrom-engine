# Clouds and fire walls of a loaded second-game mission go on

## Result

A mission save of the original second game that holds a cloud or a fire wall loads with it standing where it stood.
It goes on striking who stands in it, is drawn, ends when its time is out, and stays in the next save.
Walking through such a cloud now costs what it cost before the save; until now a unit crossed it at a quarter.
A fire wall cast in this engine goes on after a load exactly as without one.

## Authority

- `R2-ENGINE-5341` (High / Medium): the cells of a loaded area, the overlaid area without cells, the cost plane.
- `R2-ENGINE-793`: shapes, cell slots and pulses. `R2-ENGINE-2752`: the first pulse after a load.
- `R2-ENGINE-660`, `R2-ENGINE-1400`: a loaded area goes on from its stored countdown.
- Owner: a field without a source is ledger debt, never a refused save.
- DIV-1842, owner ruling: a loaded state equals the continuing state. DIV-4427: what still differs.

## Rules

1. When a mission save holds a timed area, the area stands on its saved cells after the load.
2. When another area of its kind overlays it, a loaded area keeps no cell and still counts down.
3. When a loaded area's countdown reaches a multiple of 16, it strikes who stands in it.
4. When a loaded cloud covers a cell, the cell costs what a refresh gives, not the plain cost of the map.
5. When a loaded game is saved, every area that still lasts is in the file and loads again the same.
6. When a fire wall is saved and loaded, cells, countdown, costs and damage equal the run without a load.

## Code

| kind | its one builder | change |
|---|---|---|
| world effects of a loaded file | `pkg/game/savworldeffects.go` bindHeldWorldEffects | refreshes the cell costs after the rows |
| layered cell cost at a load | `pkg/sim/areacost.go` RewriteImportedLayerCosts | none; now also reached by the second game |
| load witness tool | `cmd/savecheck/main.go` reportEffects | names each bound area, its cells and costs |

## Proof

| test | rules |
|---|---|
| `TestReleaseSecondOriginalDarknessAreasGoOnAfterLoad` | 1, 2, 3, 4, 5 |
| `TestSecondMissionFireWallGoesOnAfterLoad` | 5, 6 |

The binding itself came with an earlier fix of the Darkness load; this story adds rule 4 and proves the rest.
The fire wall test passes without the change too: it is a guard for our own save, whose load takes another road.
Release tests at the release: `TestReleaseSecondOriginalDarknessAreasGoOnAfterLoad`.

## Open debt

- DIV-4427: the original keeps the plain cost until a refresh (Medium); a cloud with no identity loads unbound.
- No original second-game file with a fire wall or a poison cloud was found; those two rest on the shared route.
