# Second-game fidelity recheck: fresh passability, map.reg costs, wake actors, Light renewal

## Result

In the second game, a mission started fresh now knows where scenery and buildings stand from its first moment, so
amphibious units are stopped there before any save is loaded, as they are after one. A fresh mission prices terrain
from the game's map registry file, and a key missing from it takes the original's own default. A player's fallen or
hidden units and the main character wake nearby computer groups as living units on the map do. Casting Light again
on a creature under Light keeps the stronger sight penalty.

## Authority

- Claims: R2-ENGINE-4390 (passability), R2-ENGINE-4393 (cost keys), R2-ENGINE-4425 with R2-ENGINE-2997 and 2998
  (wake actors), R2-ENGINE-3045, 1164 and 1238 (Light renewal).
- Owner recheck of questions 4 to 8 of the second game's 34-question list: four answers the engine still missed.
- Rows: DIV-6423, 6417, 3093, 3095 and 4949 narrowed; DIV-351, 4502, 2406, 4909, 5126, 5051, 4835 and 3003 unchanged.
- Evidence: `review/story1966-rom2-fidelity-recheck/RECHECK.md`.

## Rules

1. A fresh second-game World holds the cell planes; kind 2 meets scenery and closed building cells closed.
2. A second-game World prices cells from map.reg; a missing key takes its default (Flowers 9, Savanna 11).
3. Every actor of a human player wakes the 5 x 5 coarse block round it, living or dead, on the map or not.
4. A second-game Light renewal keeps the deeper sight cut and the longer duration; Darkness keeps the shallower cut.
5. The first game's cost table, cell planes, group activity and renewal are unchanged.

## Code

| kind | its one builder | change |
|---|---|---|
| passability map | `pkg/sim/cellplanes.go` CellPlanes over `pkg/mapload/originalterrain.go` | built at a fresh start too |
| terrain cost table | `pkg/data/originalterrain.go` OriginalMapRegistry via `pkg/game/table.go` | read in both games |
| game file profile | `pkg/game/gamefiles.go` planeCosts | one address; the sim-only field removed |
| wake sector marking | `pkg/sim/rom2activity.go` rom2ActivityMask | no life or place test |
| spell effect renewal | `pkg/sim/effect.go` attachEffectTransaction | `renewedMagnitude`, Light row `keepsDeeperCut` |

## Proof

| test | rules |
|---|---|
| `TestReleaseSecondGameFreshMissionHoldsTheCellPlanes` | 1 |
| `TestTerrainCostTable`, `TestTerrainCostAddressesOfTheGameRows`, `TestReleaseInstalledTerrainCostTable` | 2, 5 |
| `TestSecondGameActivityKeepsForceProximityAndDamageBranches` | 3 |
| `TestSecondGameRenewalKeepsTheLargerMagnitudeAndDuration`, `TestFirstGameRenewalStillReplaces` | 4, 5 |

Release tests at the release: `TestReleaseSecondGameFreshMissionHoldsTheCellPlanes`,
`TestReleaseInstalledTerrainCostTable`.

## Open debt

- Which actors the original's collection at session `+0x1610` holds stays Unknown (DIV-6423, the claim's run).
- Fury.alm structure 68 leaves cell 0x650c out of the engine's structure occupancy; not traced (RECHECK.md).
- In-play runs of the two-Light case and the kind-2 paths stay with the claims' Unknown lines.
