# An order begins with the next turn of its group

## Result

In both games a unit no longer jumps at an order in the very moment you give it.
A pick-up, an attack, a spell, a scroll or a building order is taken at once and begins a moment later.
The moment is at most sixteen steps, as in the original, and a spell then takes one step more.

A petrified unit now keeps every order you give it and carries out the last one when the stone ends.
Before, a spell, a scroll or a building order given to it was lost.

Host and guest need the same version: the hash of a World with a waiting order has moved.
No queue of orders with Shift was found in the engine, so none was added.

## Authority

- Owner: close the live divergence rows. This closes DIV-7257 and DIV-7295.
- `AI-458` (High / Medium): the setter of an attack stores the order with pending kind 0.
- `AI-356` (High for the stores): so do the setters of a pick-up and of a cast.
- `AI-357`, `AI-617`, `AI-1261`: a scroll goes through the setters of a cast; the group pass writes its kind.
- `AI-STRUCTUSE-306` (High): the setter of a building order stores state 15; the arm copies it.
- `SESS-283` (High / Medium): the group pass runs before the commands, so the wait is 1 to 16 steps.
- `AI-489`, `MAGIC-310` (High / Medium): the step that installs a cast is idle.
- `AI-513` (High / Medium): a stored order waits while the stone holds.
- `R2-ENGINE-541` (High for the setters): every order but a walk is stored with kind 0 in the second game too.
- `R2-ENGINE-555` (High for the table), `R2-ENGINE-543`: its planners write the kinds; a cast begins idle.
- `R2-ENGINE-3745`: the next search of a collect order is a group pass itself.

## Rules

1. When a pick-up, an attack, a cast or a scroll is ordered, the unit begins at the next group pass, in 1 to 16 steps.
2. When a cast or a scroll in reach is read, one step installs it and the next begins it, wherever the target went.
3. When a step, a strike or a paid cast runs, it runs to its end, and the stored order follows it.
4. When a petrified unit is given orders, it keeps the last one of any kind and carries it out after the stone.
5. When an order is given, the voice answers at the press, as before; only the unit waits.
6. When a unit stands beside or on a thing, its pick-up waits one group pass at most.
7. When the pick-up key takes the thing underfoot, it is taken at once, as before.
8. When a collect order goes on to its next thing, it does not wait again.
9. When an attack on the same victim is repeated, nothing stops (DIV-7333); a repeated pick-up or cast waits again.
10. When an order waits, the automatic cast of the unit waits too; its rule is the same in both games.
11. When several orders are given in the wait or in a pause, the last one alone is carried out.
12. When a game is saved while an order waits or is installed, it goes on after the load; an old save has none waiting.

## Code

| kind | its one builder | change |
|---|---|---|
| stored order | `pkg/sim/storedorder.go` storesOrder, storeOrder, readStoredOrders | new; the order kinds are its data |
| gate of a unit's actions | `pkg/sim/orderadmission.go` admission | a stored order holds them as a sleeping group does |
| book cast order | `pkg/sim/manualcast.go` orderManualCast | the setter; installApproachedCast installs, beginManualCast begins |
| scroll order | `pkg/sim/usescroll.go` armScroll, stepScrollCasts | always a pending row, then one idle step |
| pending order bytes | `pkg/sim/pendingorderbinary.go` | one bit of the kind byte |
| step order | `pkg/sim/steporder.go` | the group pass reads the stored orders first |
| LOAD of actor actions | `pkg/game/savactoractions.go` importSavedActorActions | a waiting attack and a waiting pick-up |

## Proof

| test | rules |
|---|---|
| `TestEveryStoredOrderBeginsWithTheGroupPass` | 1, 2, 8, 10, 12 |
| `TestACastApproachSavesAndLoads` | 2, 12 |
| `TestAStonedUnitRunsItsStoredOrderWhenTheStoneEnds` | 4, 11 |
| `TestAStonedUnitKeepsTheLastOrderItIsGiven` | 4 |
| `TestMidStrikeManualCastKeepsBodyAndDispatchesAfterProgress` | 3 |
| `TestCommandReplyPlaysTheBankRecordingOfTheGesture` | 5 |
| `TestMidStrikeKnownZeroPickupRowSAVTransferCompletionAndNextDecision` | 6 |
| `TestPickup1117ClickAndUnderfootCompleteOnNextStep` | 7 |
| `TestStructureAttackTaggedIdentityAndReplacement` | 9 |

Release tests at the release: none.

## Open debt

- `DIV-7333`: a repeated attack order at the same victim does not start the wait again.
- `DIV-7334`: a cast that waits in a save of the original second game is not carried out after a load.
