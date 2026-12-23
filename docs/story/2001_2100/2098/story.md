# The first game's step runs in the order of the original

## Result

In the first game the computer's groups now decide before your orders of the same moment are read.
Then your orders act, then spells and clouds, then the units, as in the second game.

A turn now acts in the step that reads the order.
A scroll and an item underfoot act sooner than in the original, which makes them wait.
A patrol the map or a script gave now acts in its own group's turn; the patrol of a sleeping group stands.
A unit you wounded that a script then kills now pays your hero, once.
In both games a rainbow spray counts its flight from the moment after the cast.

## Authority

- DIV-7052: the first game took the commands behind the effects and the casts.
- `AI-371`, `SESS-283` (High for the order): group pass, command drain, effects, actors.
- `AI-WITHDRAW-026` (High): each group's dispatch ends with the withdrawal of its members, for an active group alone.
- `AI-1579` (High for the step of the release): a temporary caster of a building releases one sub-tick after its pass.
- `AI-474` (High for the local order): the temporary casters run before the shared effects.
- `MOVE-426` (High for the order): the shared effects run before the actors.
- `R2-ENGINE-4980`, `R2-ENGINE-5136` (High / Medium): the same order in the second game.
- `SESS-199`, `AI-ACTIVITY-324` (High): a sleeping group gets no turn, so its patrol does not answer a blow.
- `R2-ENGINE-5136`, `R2-ENGINE-812` (High for the order, Medium for the insert): a new flight is met next step.
- `R2-ENGINE-2236` (High / Medium): the spray's victims; the step of the damage is Unknown.
- `AI-356` (High), `AI-489` (High / Medium): a scroll, a pick-up and a cast wait in the original.

## Rules

1. When an order is given on a group tick, the computer's groups have already chosen; they meet it 16 steps later.
2. When a patrol's group is active, the patrol acts and withdraws in that group's turn, before the next group's.
3. When a patrol's group sleeps, the patrol stands.
4. When an order replaces a turn, the first step of the new turn is made in the step that takes the order.
5. When a unit stands on the cell of the item it is told to take, it takes it in that step, unlike ROM1 (`DIV-7257`).
6. When a script or a building makes a caster on the group tick, the spell lands on the next step.
7. When a script's cloud lands, it has its first update in the same step.
8. When a rainbow spray begins with an order, its flight counts from the next step, in both games.

## Code

| kind | its one builder | change |
|---|---|---|
| step order | `pkg/sim/steporder.go` stepOrder | one list for both games in place of two |
| clock row | `pkg/sim/sessionclock.go` tickClocks | holds the world phase, no order and no patrol hook |
| group turn | `pkg/sim/savedgroups.go` savedGroupPassTraced | a patrol acts in it in both games |
| spell in flight | `pkg/sim/worldeffectorder.go` stepWorldSpellEffects | one an order made waits a step |

## Proof

| test | rules |
|---|---|
| `TestTheStepRunsTheGroupTurnThenTheCommandsThenTheActors` | 1, 2, 3 |
| `TestTurnReplacementRestartsButARepeatedOrderPreservesProgress` | 4 |
| `TestMidStrikeKnownZeroPickupRowSAVTransferCompletionAndNextDecision` | 5 |
| `TestAPendingCastResolvesOnTheNextTickAndLeavesAnAreaEffect` | 6, 7 |
| `TestBookDeliveryPaysOnAdmissionAndSurvivesChargeAndFlight` | 8 |

Release tests at the release: none.

## Open debt

- `DIV-7053`: the effects, casts, movement and strikes each run over all units, not each unit whole.
- `DIV-7257`: a scroll, a pick-up and the install step of a cast do not wait as in the original.
