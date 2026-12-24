# The units of a step act one after another

## Result

In both games each unit now does its whole action before the next one begins, in the order of the original.
Its spells and wounds come first, then its health is tested, then it walks, then it strikes or casts.
Of two units whose blows fall in the same moment, the first can fell the second before the second strikes.

A fallen unit now counts down and dies in its own turn.
Its things drop there, and the killer gets the experience and the count then, not at the fall.
A lasting spell on the unit ends at that moment too, one step sooner than before.

## Authority

- DIV-7053: effects, casts, movement and strikes each ran over all units.
- `AI-1658`, `R2-ENGINE-6233` (High for the order): effects, health test, order with movement, one arm; the award.
- `MOVE-471`, `R2-ENGINE-6231`: each listed unit runs once, whole, before the next.
- `MOVE-470`, `R2-ENGINE-6230`: a unit linked during the walk goes to the tail; linked by the last, it waits a step.
- `MOVE-472`, `R2-ENGINE-6234`: the order of the list: the map, the party, the hired; a LOAD builds it again.
- `MOVE-473`: the shared areas end before the walk.
- `R2-ENGINE-6232`: the Russian body has the same order.
- `R2-ENGINE-6235`, `MAGIC-435`: an effect laid in the walk is first visited in the next step.
- `R2-ENGINE-3853`: the last of a group or of an owner is read from the list, a fallen body in it.
- `R2-ENGINE-5761`, `R2-ENGINE-5863`: a falling hero takes the arena's -50; a carrier's rune falls at death.
- `MAGIC-399`: a timed effect ends at the teardown.

## Rules

1. When a step runs, it walks the units once, in the order of the world list, in both games.
2. When a unit's blow fells one behind it in the list, that one neither heals nor strikes in the step.
3. When two units die in one step, their things drop in the order of the list, whoever was struck first.
4. When a body's fall ends at -10 or below, its teardown pays the killer, and not before.
5. When a body is torn down, a timed effect on it ends in that step.
6. When a machine loads the World in the middle of a fight, it holds the same World as the other at every step.

## Code

| kind | its one builder | change |
|---|---|---|
| step order | `pkg/sim/steporder.go` stepOrder | one row walks the units in place of seven passes |
| one unit's step | `pkg/sim/unitwalk.go` unitOrder | the old passes are its parts |
| world list | `pkg/sim/actortraversal.go` actorTraversalIDs | the walk reads it and notes a unit linked during it |
| end of a fall | `pkg/sim/decaypass.go` decayPassRows | one body at a time, in its own step |
| kill award | `pkg/sim/itemattribution.go` awardKill | paid behind the teardown |
| kill count | `pkg/sim/diaryknowledge.go` recordDiaryKill | counted behind the teardown in both games |
| cells held by units | `pkg/sim/route.go` routeScratch | brought up to date before each unit moves |

## Proof

| test | rules |
|---|---|
| `TestTwoUnitsStrikeInOneStepInTheOrderOfTheList` | 1, 2 |
| `TestTwoFullLoadoutsFellingOnOneCellConcatenateEachInFR2Order` | 3 |
| `TestDirectItemSpellKillUsesActualSpellForDelayedCredit` | 4 |
| `TestAFlyingDeathPaysAsItsBodyIsRemoved` | 4 |
| `TestStoneOwnerClassesFollowTheResearchedDecayGate` | 5 |
| `TestMachinesAgreeThroughADeathAndARaise` | 6 |

The inn quest rule is in `TestSessionInnBlocksOfferAndSettleEveryKind`.

Release tests at the release: none.

## Open debt

- `DIV-7265`: the order ends and the defence halves at the blow, not in the victim's own step.
- `DIV-7266`: an effect laid in the walk changes its target at once; only its count waits.
- `MOVE-472`: the refill of the party in town by a LOAD was not compared with the engine.
