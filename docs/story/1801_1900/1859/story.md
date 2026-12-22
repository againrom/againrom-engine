# A unit closing on a walking enemy picks its cell from where the enemy stands in its step

## Result

A unit that closes on an enemy and has to settle for a free cell beside it now aims from where the enemy actually
stands while it walks between two cells, not from the cell the enemy is leaving. When the enemy is part way along its
step, the cell the unit settles for can be one column or row further along, as in the original. A save made while the
enemy is between cells keeps that position, and after loading the chase goes on the same way.

## Authority

- Owner: «Закрытие расхождений»; BACKLOG «Divergence story candidates from the k561, k562 and k564 adoptions», item 4.
- `MOVE-230`: picker B reads both actors' live fine centres, the cell and sub-cell bytes plus `(n-1)*128`; the slope
  is spilled to single precision; the native x87 control word stays Unknown.
- `MOVE-087`: a step adds its signed stride to the cell-and-sub-cell value and stores it back; arrival restores 0x80.
- `MOVE-097`, `MOVE-098`: the bearing and the entry rule at control words 0x27f and 0x37f.
- DIV-2559 narrowed to the control word and moved to the authored table as `UNKNOWN`.

## Rules

1. Picker B takes each actor's fine centre from its live sub-cell position plus the footprint offset.
2. SAVE writes a walking victim's cell and sub-cell into its Position block; a cold LOAD restores the step it pays.

## Code

| kind | its one builder | change |
|---|---|---|
| movement state sub-cell | `pkg/sim/stride.go` NativeStride.finePoint; advanced by the transit tick in `pkg/sim/step.go` | unchanged |
| fine centre | `pkg/sim/withdraw.go` moverFinePoint | now also picker B's reader |
| picker B | `pkg/sim/pickerb.go` pickerB | reads both centres through moverFinePoint |
| SAV Position writer | `pkg/sim/currentmotion.go` ProjectActorMotion | unchanged; writes the sub-cell from the stride |
| SAV mover writer and reader | `pkg/sim/mover.go` ApplyMover, adoptMover; `pkg/sim/pursuitmover.go` | unchanged |

## Proof

| test | rules |
|---|---|
| `TestPickerBReadsAMovingVictimAtItsSubCellPosition` | 1 |
| `TestASaveCarriesAWalkingVictimsSubCellPosition` | 2 |

Release tests at the release: `TestReleaseHoldPositionStopsAChaseAndAWalk`, `TestReleaseAttackMoveWalksOnAfterTheFight`,
`TestReleaseMission121BridgeTrollKeepsItsVictimWhenItsRouteIsRefused`, `TestReleaseMilestone2MoverRoutes1160`,
`TestReleaseMoverRecordsSurviveSAVEAndColdLOAD`, `TestReleasePlayerCastApproachSaveColdLoad`,
`TestReleaseCreatureCastOutOfRangeWalksAndStaysArmed`, `TestReleaseMonasteryMissionSwarmReachesTheMonksNotTheOrcs`,
EN and RU.

Evidence: `review/story1859-victim-subcell/RESULT-1859.md`.

## Open debt

- DIV-2559: the native x87 control word at picker B's slope store.
