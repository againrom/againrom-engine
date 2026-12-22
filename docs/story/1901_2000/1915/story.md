# Second-game area spells make their cells dearer to walk round and slow walkers where two overlap

## Result

In the second game a Poison Cloud, Wall of Fire, Light or Darkness now makes its cells cost more for a walking unit's
route, so a walker sent past a cloud goes round it instead of through it, as the original's route search does.
When two areas overlap on a cell, such as a Poison Cloud under Darkness, a walker crossing it slows down; a single
area leaves its walking speed as it was. A Wall of Earth still closes its cells to walkers and leaves them open to
fliers. When an area ends, its cells cost what they did before. The first game is unchanged.

## Authority

- Owner: «Может быть цена прохода меняется?»; the engine follows the original once read.
- R2-ENGINE-3950, 3951: each area register or removal refreshes its cell, P0 = (b << 2n) & 0xff; Wall of Earth ORs 5.
- R2-ENGINE-3952: the step speed's cell term returns P0 >> 2 and stores it back.
- R2-ENGINE-3954, 3955 (Medium): one area keeps the speed, two slow kind 1; kind 1 routes price the cell byte.
- DIV-6257 keeps the Medium readings and the unread terms (held entry, wall under a unit, plane getters, bit 0x10).

## Rules

1. When a second-game area lands on a cell, a walker's route prices that cell at the base shifted left by two per area.
2. When a second-game walker is ordered past a Poison Cloud, its route goes round the cloud's cells.
3. When a second-game area ends, its cells' route cost returns to the base.
4. When a second-game Wall of Earth stands, its cells are closed to ground and ghost units and open to fliers.
5. When a second-game walker steps across one area, its speed is the plain speed.
6. When a second-game walker steps across two overlapping areas, its speed is the rate of the shifted cell terms.

## Code

| kind | its one builder | change |
|---|---|---|
| area spell cell registration | `pkg/sim/celleffect.go:440` addAreaEffect | none: second-game rows already land through it |
| cell cost plane and its refresh | `pkg/sim/areacost.go:40` areaLayerMask (refresh `syncAreaCosts` :223) | a cloud's slot is its row's arm, not its row id |
| route search | `pkg/sim/route.go:53` stepCost over `areacost.go:139` searchCostAt | none |
| step speed | `pkg/sim/step.go:1831` stepRate over `areacost.go:158` readCost | none |
| Wall of Earth closing | `pkg/sim/celleffect.go:484` setWallCells | none |

Hashed state: no new field. A second-game World with a live area now holds entries in the existing area cost table
of the world hash and byte form; a SAV gains no field.

## Proof

| test | rules |
|---|---|
| `TestASecondGameGroundRouteGoesRoundAPoisonCloudAndAWallOfEarthClosesItsCells` | 1, 2, 3, 4 |
| `TestASecondGameStepSpeedUnderOneAndTwoAreas` | 5, 6 |

Release tests at the release: `TestReleaseAreaLayerMovementCost`, `TestReleaseAreaLayerCostRecomputesOnTheCrossingTick`,
`TestReleaseAreaLayerLandsAfterTheActorsOfItsTick`, `TestReleaseAreaLayerCostContinuesAcrossSaveAndLoad`.

## Open debt

- DIV-6257: runs of the original under one and two areas, a held entry, and the route beside a cloud and a wall.
