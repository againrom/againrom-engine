# Control Spirit raises from the corpse the original picks, and a held cell refuses it

## Result

In the first game Control Spirit now raises from the corpse on the target's cell that turned to
bones first, as the original does, instead of from the clicked corpse or the one with the lowest
number. A save keeps the order in which corpses turned to bones. When a living walking unit stands
on the corpse's cell, the corpse is used up and no Ghost appears. A raise from a weapon still
appears one pass after the strike. The second game plays as before.

## Authority

- Owner: «Закрытие расхождений» (BACKLOG item 3 of the k561, k562 and k564 candidates).
- MAGIC-539: the walk takes the first stage-2 actor of the dead list on the target cell; no match stores nothing.
- MAGIC-539 (Medium): a living actor or a shared block bit on the cell refuses the radius-zero placement.
- MAGIC-251: the arm never reads the target; a refused placement leaves the corpse consumed.
- TRIG-REAP-017: the reap appends a torn-down actor to the dead list. MOVE-120: radius zero draws nothing.
- DIV-2157 narrowed to the item-route timing; DIV-5890 holds the placement blockers.

## Rules

1. In the first game a body joins the dead list at its teardown; an earlier teardown stands first.
2. Control Spirit takes the dead list's first bones body on the target's cell; a first-game book target must be bones.
3. With no bones body on the cell, nothing is consumed and the World is unchanged.
4. A living ground actor on the corpse's cell refuses the placement: the corpse is consumed and nothing is raised.
5. A weapon or rider release still raises after the attack pass.
6. The dead list order and the World hash survive SAVE and a cold LOAD, after a raise and after a refused one.
7. The second game's Animate Dead walks the same list and places through the same search, unchanged.
8. The first game pools no unit: a cheat summon takes a fresh id and leaves terminal rows in place.
9. A LOAD of an original SAV ranks its bodies in dead-actor root order, as a cold LOAD of its resave does.

## Code

| kind | its one builder | change |
|---|---|---|
| dead list | `joinDeadList`, `corpseList` | both games rank a body at teardown; the `deadList` game branch is gone |
| corpse pick | `controlSpiritCorpseAt` | walks the dead list only; the target shortcut is gone |
| release | `raiseControlSpirit` (book, scroll), `queueControlSpirit` and `drainControlSpirit` (weapon, rider) | timing unchanged |
| actor placement | `createActor` with `placementCell` through `freeCellSearch` | the raise searches at radius zero by its profile's row |
| second-game search | `secondPlacement` | now `freeCellSearch` on the second game's row |
| World byte form | `formWrappers` dead rank section | now written for first-game Worlds too |
| SAV dead-actor roots | `rootDeadActors`, `importSavedDeadList` | a first-game LOAD now ranks the list; a root also names a dead record's body by its class and Identity key |

## Proof

| test | rules |
|---|---|
| `TestFirstGameRaiseTakesTheEarlierTeardownOnTheCell` | 1, 2 |
| `TestScrollOfControlSpiritConsumesTheFirstCorpseOfTheDeadList`, `TestFirstControlSpiritKeepsRecordedWorld` | 2 |
| `TestControlSpiritTakesNoBodyPastBonesAtTheCell`, `TestItemReleaseOfControlSpiritWithoutACorpseAtTheCellDoesNothing` | 3 |
| `TestItemReleaseOfControlSpiritOnAGroundTargetsCellConsumesTheCorpseOnly`, `TestBookCastOfControlSpiritUnderAGroundActorConsumesTheCorpseOnly` | 4 |
| `TestFighterRiderOfControlSpiritReachesTheArmThroughAStrike` | 4, 5 |
| `TestItemReleaseOfControlSpiritRaisesFromTheCorpseAtTheTargetCell` | 5 |
| `TestFirstGameRaiseDeadListCrossesSAVE` | 1, 2, 6 |
| `TestFirstGameFailedRaiseCrossesSAVE` | 4, 6 |
| `TestOriginalLoadRanksDeadRecordBodiesInRootOrder` | 9 |
| `TestFirstGameCheatSummonTakesNoPooledUnit` | 8 |
| `TestSecondAnimateTakesTheFirstCorpseOfTheDeadList`, `TestSecondAnimateFailedPlacementLeavesTheTakenUnitGone` | 7 |
| `TestSecondDeadRankByteForm` | 6, 7 |

Release tests at the release, on EN and RU: `TestReleaseRaisedGhostSurvivesSAV`,
`TestReleaseRaisedGhostTakesItsWholeUnitsRow`, `TestReleaseRaisedGhostCarriesTheInstalledUnitsRowRotationSpeed`,
`TestReleaseConsumedCorpseSAVLoad`,
`TestReleaseKilledActorsStayDeadThroughRepeatedSaveLoad`, `TestReleaseOriginalResaveKeepsDeadSpellbooks`,
`TestReleaseCurrentCreatureSlotWordsFollowWorldAfterLOAD` (an original SAV, its engine resave and a cold LOAD).

## Open debt

- DIV-2157: the weapon and rider raise waits for the attack pass to hold actor ids across a release.
- DIV-5890: the radius-zero blockers wait for a re-read of the fit routine against the Ghost's mask.
