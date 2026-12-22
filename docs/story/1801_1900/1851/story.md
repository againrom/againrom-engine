# Units ordered to attack together form one new group

## Result

In the first game, units ordered to attack now leave their old groups and stand together in one new group,
as in the original. A unit that was on Guard or in a marching group no longer returns to its old orders once
its target dies; it stays with the attack group until the player gives a new order. A unit ordered to attack
itself stands where it is and fights what comes near. A unit the order cannot take (turned to stone, reading a
scroll, held by a cast) still joins the new group and keeps its state.

Two further changes follow the claims. A
unit whose pursuit was refused follows its target again when the way opens, instead of standing until the next
order. A scripted march of a map group no longer takes a unit the player ordered to attack.

The new group survives a save and a load. A group any order empties and deletes now rebinds its units' source
group in every order, not only the attack.

## Authority

- Owner: «Закрытие расхождений»; BACKLOG item 8 of the k561, k562 and k564 divergence candidates.
- `AI-1111`: the attack order moves the resolved selected units into one fresh order-0 Group.
- `AI-CMD-033`, `SAV-GRPCMD-578`: the prologue deletes at most the first empty Group, then allocates.
- `AI-CMD-054`: each member gets state 3, or on a self-target or guard refusal state 0xc at its own cell.
- `AI-374`, `AI-642`: arm 3 per member. DIV-1440 closes; DIV-5828 holds the remainder.

## Rules

1. A first-game attack order puts its listed units, in command order, into one new group at order 0.
2. The groups those units leave stay listed, with any unit not ordered.
3. A unit ordered to attack itself stands at its own cell in the acquire state, in the new group.
4. A refused member joins the new group and keeps its state and order.
5. A living member stays in the attack group after its victim dies.
6. The attack group and its members come back from SAV.
7. The second game keeps its own regroup and ignores a self-target.

## Code

| kind | its one builder | change |
|---|---|---|
| player order prologue | `pkg/sim/ordermembers.go` resolveTargetOrder | `groupAttackOrder` for attack orders |
| command Group (ctor, add, append) | `pkg/sim/savedgroupcommands.go` newSavedCommandGroup | reused with no order reset; the step resets the units it accepts (`resetCommandOrder`) |
| attack order step | `pkg/sim/step.go` Step attack arm | self-target veto arm; unit regroup is row data |
| game order row | `pkg/sim/targetchoice.go` orderProfile | `attackRegroupsAlone`, set for the second game |
| SAV Group writer and reader | existing Group records | unchanged records |
| actor source Group binding | `pkg/sim/savedgroupcommands.go` syncSourceGroupSelectors | deleted source Group rebinds |

## Proof

| test | rules |
|---|---|
| `TestAnAttackOrderMovesEverySelectedUnitIntoOneFreshOrderZeroGroup` | 1, 2 |
| `TestASecondGameAttackIgnoresASelfTarget` | 7 |
| `TestASelfTargetAttackMemberAcquiresAtItsOwnCell` | 3 |
| `TestARefusedAttackMemberJoinsTheGroupAndKeepsItsState` | 4 |
| `TestALivingAttackMemberStaysInTheAttackGroupAfterItsVictimDies` | 5 |
| `TestAnAttackOrderGroupRoundTripsThroughSAV`, `TestDocument1115ComposedGroupsStructuresMenuSaveFreshProcess` | 6 |

Release tests at the release: `TestReleaseAttackOrderReleasesAnOriginalHoldMember`,
`TestReleaseHoldPositionStopsAChaseAndAWalk`, `TestReleaseAWarriorKeepsItsOrderedVictim`,
`TestReleaseAnAttackedGroupAtKadaganPostFightsAsAGroup`, `TestReleaseALoadedAttackCycleFinishesBeforeAMoveOrder`,
`TestReleaseAMageKeepsItsOrderedEnemyAndResumesAfterASelfCast`, `TestReleaseGroupCarrierSurvivesSAVEAndColdLOAD`,
`TestReleaseMilestone2CurrentProducers1162`, and the scenarios that issue a player attack order.

## Open debt

- DIV-5828: refused members, the self-target heading, `AI-470` removal, `R2284`, the second game's order.
