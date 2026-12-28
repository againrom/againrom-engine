# Resume a battle from the second game's records

## Result

Loading from mission records resumes a blow against a known target and keeps the wait after a cast.
Companions can walk past the hero. Health and mana use the saved recovery time.
Hired soldiers with a unique match rejoin the party after the companions.

## Authority

- The owner requires the second game's own records to carry every value they can express.
- R2-ENGINE-3080 and R2-ENGINE-927 describe the route lists, mover and turn.
- R2-ENGINE-5282, R2-ENGINE-5580 and R2-ENGINE-3040 cover the victim, strike and recovery.
- R2-ENGINE-1206 and R2-ENGINE-1209 give the action stamp used by regeneration.
- R2-ENGINE-380, R2-ENGINE-524 and R2-ENGINE-525 identify the selected hires and their templates.
- R2-ENGINE-739 distinguishes a Human's template row from its type. R2-ENGINE-543 covers cast recovery.
- R2-ENGINE-4560 and R2-ENGINE-4957 distinguish current attributes and the stored kill value.

## Rules

1. A blow keeps its active victim, phase, remaining wait and kill credit when their keys resolve.
2. A walk keeps its route and the ground under a unit. Pursuit can follow a target numbered zero.
3. Recovery keeps the action stamp, fractions and a lone cast wait. Retreat keeps the saved limits.
4. The hero leads, then companions in file order, then uniquely matched soldiers in hire order.
5. Saving still includes the engine document. Loading a file with that document still uses it.

## Code

| kind | its one builder | change |
|---|---|---|
| record reader | `pkg/game/savread.go` recordRulesFor | Select the command block, charge duration and party rules. |
| record writer | `pkg/game/savform.go` savedForm | Write the kill value. |
| action | `pkg/game/savactoractions.go` importBoundActorActions | Read both record forms after binding the actors. |
| recovery time | `pkg/game/savmotion.go` importSavedActionClocks | Read each bound actor's stamp. |
| movement | `pkg/sim/recordedwalk.go` ImportRecordedWalks and `pkg/sim/facing.go` resumeRecordedTurn | Distinguish absent keys and resume the saved turn without advancing it. |
| terrain | `pkg/game/currentworldspatial.go` currentSpatial | Keep base cost and flags under a unit. |
| group | `pkg/game/originalgroups.go` applyOriginalGroups | Bind the escort subject and range. |
| party | `pkg/game/originalparty.go` missionHireRecords and restorePartyCharacters, `pkg/game/hire.go` hireMembers | Match the selected bank template by class and hire word. Original records need its row and an empty or matching name. A resaved Human may carry its type number instead of the row only with the exact name. Remove uncapped worn bonuses once. |

## Proof

| test | rules |
|---|---|
| `TestSecondMissionRecordsResumeCombatAndHires` | 1, 2, 3, 4 |
| `TestSecondGameSaveKeepsWalkPursuitCollectAndSupportCast` | 2 |
| `TestSecondMissionSaveHoldsTheBlowAndTheCastThatRun` | 1 |
| `TestSecondMissionGroupWritesItsProgrammeAndPosts` | 2 |
| `TestSecondMissionSavePointsWriteTheSecondGameFile` | 5 |

Release tests at the release: `TestReleaseSecondOriginalPatrolsGoOn`, `TestReleaseSecondDeadUnitHireSavesAndLoads`,
`TestReleaseSecondMissionSaveHoldsMapWordsAndTheWalk`.

## Open debt

- DIV-5386 and DIV-5385 retain movement and command cases without a complete record representation.
- The next save work must carry missing random, campaign, view and actor data before removal of the engine document.
- The next save work needs portrait order across groups, clock presence and the client turn history.
- Entity numbers and item sources can differ. The 640-tick check compares each member and enemy by cell,
  health, mana, attack target, walk goal, pursuit victim, attack phase and stall with the same random stream.
  Only the two loads with the same actor bindings compare whole world hashes.
