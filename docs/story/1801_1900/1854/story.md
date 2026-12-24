# A cast at a far target chases it, a cast at a far spot walks to the spot

## Result

A caster told to cast at a unit that is too far away now chases that unit, turning after it as it moves, and casts
as soon as it is in reach. A creature casting at a far spot walks to that spot instead of toward the enemy it picked,
and it never swings at that enemy on the way. The chase and the walk are saved where the original keeps them, so they
go on the same way after a save and a load, also from a save the original game made.

## Authority

- Owner: «Закрытие расхождений»; BACKLOG «Divergence story candidates from the k561, k562 and k564 adoptions», item 2.
- `MAGIC-538`: a kind-8 cast approaches through the pursuit step toward its target with the order reach, a kind-9
  cast through the walk toward its cell; the actor path stores `mover+0x7c`, the point path `+0x6c` and `+9`.
- `MAGIC-239`, `AI-487`: a player's manual cast reaches the same approach arms. `MOVE-219`: `R0178` is the walk.
- `SAV-1465`, `AI-413`, `AI-415`, `AI-417`: the pursuit fields the mover carries and how LOAD maps the key.
- DIV-2033 and DIV-3681 narrowed to the unread callees and store values; DIV-5846 and DIV-5847 opened.

## Rules

1. In the first game a cast at a unit out of reach chases that unit, re-aimed as it moves, and starts once in reach.
2. A creature loads no strike while its cast approach stands.
3. A creature's cast at a cell out of reach walks to the cell, not toward its victim, and keeps its attack order.
4. A human participant's caster takes the same chase for a cast at a unit; a cast at a cell walks with the move order.
5. SAVE writes the chase's key, count, aim, end and pass counts for the target, and mover byte 0x6c for a cell cast.
6. LOAD reads them back, the loaded world equals the saved one, and the approach goes on, also from the original's save.
7. The second game keeps its own approach walk.
8. A creature's approached cast repeats in place as a retained order.

## Code

| kind | its one builder | change |
|---|---|---|
| pursuit state and its step | `pkg/sim/pursuitsearch.go` pursue | entry kind `pursuitEntry`: a cast's target enters it as data; no strike refusal for a cast |
| cast order execution | `pkg/sim/creaturecast.go` armCastApproach, castApproachEntry | the entry of an armed approach; a creature's cell cast aims its walk at the cell |
| movement step | `pkg/sim/step.go` stepWorld body | the attack branch pursues the cast's entry; a caster holding no attack enters it too |
| move order of a human caster | `pkg/sim/creaturecast.go` walkApproach | the re-aim at the target's cell stays only where the profile keeps its walk |
| SAV mover-bytes writer | `pkg/sim/pursuitmover.go` storeMoverPursuit, from `pkg/game/worldsavemotion.go` projectMotion and, each tick, `pkg/sim/currentactions.go` syncCurrentActorCarriers | search fields for the cast entry; `+0x6c` through `moverbytes.go` putPointApproach; the live kept mover takes the same bytes |
| SAV mover-bytes reader | `pkg/game/savmotion.go` importSavedActorMotions | unchanged: the key maps to the cast's target |
| near-search substitute | `pkg/sim/pickerb.go` pickerB | rings around the unit the held search pursues |
| game profile | `pkg/sim/gameprofile.go` castApproach, rows `castApproachRules` | the second game keeps its walk |

## Proof

| test | rules |
|---|---|
| `TestACreatureCastAtAMovingUnitPursuesItsTargetAndCastsWithoutStriking` | 1, 2 |
| `TestACreatureCastAtACellWalksToTheCellNotTheVictim` | 3, 5 |
| `TestACastPursuitEntryProjectsItsSearch` | 4, 5 |
| `TestACastAtAUnitOnlyAnotherMemberSeesWalksUntilTheCasterSees` | 4 |
| `TestACreatureCellApproachRoundTrips` | 6 |
| `TestCastApproachSAVCarriesItsMoverFields` | 4, 5, 6 |
| `TestAnOriginalSAVMidCastApproachLoadsAndContinues`, `TestCastApproachSaveLoadsIntoTheSameWorldWithAStoredMover` | 6 |
| `TestWalkingManualBookCastSAVRetention` | 4, 6 |
| `TestCastRequestRecord` | 1, 7 |
| `TestTheFirstGameCreatureCastsKeepTheirHashedState` | 2 |
| `TestScrollCastWalksIntoReachAsASpellDoesAndStands` | 7 |
| `TestAnApproachedCastRepeatsInPlaceAsARetainedOrder` | 8 |

Release tests at the release: `TestReleasePlayerCastApproachSaveColdLoad`,
`TestReleaseCreatureSpellsAreAimedByTheirArm`, `TestReleaseCreatureCastOutOfRangeWalksAndStaysArmed`,
`TestReleaseCreatureArmedCastSaveColdLoad`, EN and RU.

## Open debt

- DIV-2033, DIV-3681: the callees `R0053`, `R0055`, `R0039`, `R0040`, `R0056` and the register-sourced store values.
- DIV-5846: the width, writers and readers of `mover+0x6c`; DIV-5847: a caster's order fields during the approach.
- Owner-accepted, no debt: DIV-5847.
