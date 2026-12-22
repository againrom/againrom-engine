# A first-game save keeps the walk refresh counts and the Retreat step

## Result

In the first game, a unit saved during an ordinary walk now writes its live route refresh counts into the save. A
plain first-game save loaded during such a walk continues with both counts, so the next refresh falls on the same
pass as in the uninterrupted walk. A walker waiting at an occupied next tile counts each pass even when no near step
is queued. A chasing unit's counts are still left out, and a loaded walk whose claimed tile is taken starts its
counts again.

Loading a plain first-game save with an active Retreat order now resumes the retreat when the group is active, the
unit has an owner and an unstaged record, and the saved progress is 0 to 4, with or without the strike or cast the
progress waited for. A retreating unit whose cast ends in any way goes on retreating. Waiting for a step or for
petrification leaves the retry count unchanged. The second game is unchanged.

## Authority

- Owner: «вот вопросы, сперва проверить, затем доисследовать, затем внедрить».
- Walk age and refresh counts: `MOVE-130`, `MOVE-119`, `MOVE-219`, `MOVE-REFRESH-012`, `SAV-1406`,
  `SAV-TURNLOAD-822`, `SAV-ACTORCTOR-546`.
- Raw Retreat admission and retained progress counter: `AI-364`, `AI-455`, `AI-456`, `SAV-1262`.
- Divergences: `DIV-5125` and `DIV-1633` narrowed; `DIV-5683`..`DIV-5688` unused and returned.

## Rules

1. A first-game centred walk pass outside the stop radius increments the walk age even with no listed near step.
2. A first-game ordinary walk, a loaded waiter included, writes live counts; idle and pursuing movers keep their bytes.
3. A first-game bare import reads both counts and a landing lists no step; a loaded turn lists its claimed free cell.
4. First-game group order 0 admits raw Retreat: active group, stage 0, nonzero owner, progress 0..4.
5. First-game Retreat arms 1 and 2 count invocations; arms 3 and 4 leave the count alone.
6. Arm 2 ends when no cast holds the actor; first-game arm 1 ends on the completion byte or with no strike left.
7. The second game keeps its walk age, mover bytes, import, raw Retreat refusal and counter, by profile rows.

## Code

| kind | its one builder | change |
|---|---|---|
| walk pass count | `pkg/sim/walkrefresh.go` `countWalkPass` | counts unlisted waits; row `walkAgeListedOnly` |
| mover bytes | `pkg/sim/moverbytes.go` `putWalkRefresh`, `walkRefreshOf` | `+0x09`, `+0x78` |
| mover projection | `pkg/sim/currentmotion.go` `ProjectMotion` over `ProjectActorMotion` | live counts; rows `storeWalk`, `loadWalk`, `listClaim` |
| bare mover import | `pkg/sim/savedmotionroute.go` `beginSavedRouteContinuation`, `listSavedClaim` | counts, claimed step |
| raw Retreat admission | `pkg/sim/savedgroupsai.go`, `savedgroups.go` `savedActorDispatch` | row `rawRetreat` |
| Retreat executor | `pkg/sim/retreatcontinuation.go` `consumeRetreatProgress` | row `retreatProgress` |

## Proof

| test | rules |
|---|---|
| `TestCentredWalkerWaitingWithoutListedStepCountsAgeAndSaves` | 1, 7 |
| `TestProjectMotionWritesLiveWalkRefreshCounters` | 2, 7 |
| `TestSaveMotionProjectsLiveWalkRefreshCountersIntoU154` | 2, 3 |
| `TestLoadedWaitingWalkerIsSavedWithItsLiveCounts` | 2 |
| `TestBareOriginalMoverImportHydratesWalkRefreshCounters` | 3, 7 |
| `TestPlainLoadOfAWalkKeepsItsRefreshCounts`, `TestLoadedWalkersWithOneHeadCellDoNotStall` | 3 |
| `TestRawOriginalRetreatAdmissionFollowsControllerAndActorGates` | 4, 7 |
| `TestRetreatProgressCounterIncrementsOnlyInStrikeAndCastArms` | 5, 6, 7 |
| `TestRawRetreatProgressResumesWithOrWithoutItsCarrier`, `TestRetreatCastEndedInAnyWayLetsTheCasterFlee` | 6 |
| `TestSecondGameImportedMoverKeepsItsCountBytes` | 7 |

Moved tests:
- `TestSavedTactical1115RetreatDispatchAndOriginalUnknown`: stage 7 stays withheld, with the stage message.
- `TestMoverBytesRecordSim` (`walk/1`, `turn/7`, `turn/hash`, `crossing/hash`) and `TestMoverBytesRecordGame`
  (walking Unit `U154` and world hashes): live walk counts are now in `U154`.
- `TestGroupWordsRecord` (`patrol first`) and `TestSackPickupRecord` (`first sack-gone`, ticks 17-25): per-tick
  hashes, walk age without a listed step; final hash equal.

Release tests: `TestReleaseMoverRecordsSurviveSAVEAndColdLOAD`,
`TestReleaseOriginalMoverRoute*1134`.

## Open debt

- `DIV-5125`: pursuit counts, the wait flag, a claim held after its turn, loads that do not continue the walk.
- `DIV-1633`: unrepaired stages, ownerless actors, progress `5..255`, second-game raw Retreat, the completion byte
  of a strike or cast that ended early.
