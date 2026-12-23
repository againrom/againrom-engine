# Units of a second-game save go on with what they were doing

## Result

A save the original second game wrote now opens with its units still on their way. One who walked finishes his step and
walks on, a patrol keeps its round, one who chased goes on chasing, and a hero who collected sacks goes on collecting.
Before, they dropped it and stood. A save of ours tells the original the same, and also names the spell a helping mage
is casting. In the second game a hero who collects sacks now waits a moment after each one before he looks for the
next, as in the original.

## Authority

- `DIV-5386`, `R2-ENGINE-3080`: a SAVE writes the movement block and both route lists, and LOAD takes them back.
- `R2-ENGINE-872`, `R2-ENGINE-883`, `R2-ENGINE-1108`, `R2-ENGINE-1760`, `R2-ENGINE-1962`: the words of the block.
- `R2-ENGINE-1923`, `R2-ENGINE-1624`: the order codes the unit selector runs, and the patrol's point, latch and ring.
- `DIV-4884`, `R2-ENGINE-3745`, `R2-ENGINE-4952`, `DIV-6571`: the collect order between two takes and on the way.
- `DIV-4894`, `R2-ENGINE-1143`, `R2-ENGINE-1923`: the command fields of a cast.
- `SAV-DEADLOAD-129`: a body at the last stage has given its key back.
- `DIV-4355`, `R2-ENGINE-5227`: the words a unit and a Player take from the map and the template.

## Rules

1. When a unit walks, a second-game SAVE writes its step, its goal and the route left into the original's record.
2. When a LOAD reads only the original's records, that unit finishes its step and walks to the same goal.
3. When a unit attacks another, the record names the target under every order code, and a chase its search and route.
4. When a LOAD reads only the original's records, that unit keeps its target and goes on with the same chase.
5. In the second game a hero who took a sack searches again on the next group pass; in the first game at once.
6. A SAVE writes the collect order on the way to a sack and between two sacks, and a LOAD goes on collecting.
7. A SAVE during a cast under the L order writes the cast's target and spell; without a cast it writes neither.
8. A SAVE writes the last cast prepared at a unit into that unit's command.
9. Creatures and Players of a new mission are saved with the original's map and template words.
10. A unit on patrol is saved with its point and its ring, and a LOAD of the records alone walks the same round.
11. A body at the last stage of decay is saved without a key, so a LOAD of the records alone takes the file.

## Code

| kind | its one builder | change |
|---|---|---|
| second-game record writer | `pkg/formats/sav/engine_form.go` writeCommands | movement, collect, prepared cast |
| fields the writer keeps | `pkg/game/savform.go` secondFormKeeps | the movement of each unit from the World |
| recorded walk | `pkg/sim/recordedwalk.go` ProjectRecordedWalk | block and lists; ImportRecordedWalks reads |
| original LOAD step | `pkg/game/originalrestore.go` originalLoadSteps | one step for the walks |
| saved walk continuation | `pkg/sim/savedmotionroute.go` savedWalkFrom | one rule for both kinds of file |
| member order of a Group | `pkg/sim/savedgroupsai.go` constructMissingOrder | the record's code and ring go over it |
| pending order | `pkg/sim/pendingorder.go` PendingOrder | the kind PendingCollect |

## Proof

| test | rules |
|---|---|
| `TestSecondGameSaveKeepsWalkPursuitCollectAndSupportCast` | 1, 2, 3, 4, 5, 6, 7, 8, 10 |
| `TestReleaseSecondMissionSaveHoldsMapWordsAndTheWalk` | 1, 2, 9 |
| `TestReleaseSecondOriginalPatrolsGoOn` | 2, 10, 11 |

Release tests at the release: `TestReleaseSecondMissionSaveHoldsMapWordsAndTheWalk` and
`TestReleaseSecondOriginalPatrolsGoOn`. No test covers the first game's half of rule 5.

## Open debt

- `DIV-5386`: the leftover movement words of a standing unit, a caster's approach and an attack on a structure.
- `DIV-5385`: the prepared byte of a unit walking under a Group order other than Move, unless it patrols.
- `DIV-4355`: Player +0xa58, whose meaning is not read.
- `DIV-6955`: a flight by Teleport while a cast is ordered needs a run of the original.
