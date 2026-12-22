# A sent hero picks up his sack on his own, one step after he arrives

## Result

A hero sent to a sack now takes it as part of the game's own step, not through a separate pass of the window.
He stands on the sack's cell for one step, takes it on the next, and finishes the pickup on the one after, as
the original does. A game saved in the step between his arrival and his take loads with the order intact,
and the hero takes the sack on the first step after loading. The lines that report a pickup are unchanged.

## Authority

- Owner: «3. закрывай» and «запускай пакет 60» (close divergence rows).
- `AI-CLICK-050`, `ITEM-PICK-016`, `AI-STATE-011` (High): the order, its cell and the arrival test are actor
  state; arrival sets pending 7, the take runs on the next tick and the completion on the one after.
- DIV-337: narrowed to the owner-directed wait for zero Transit and the cell centre, which stays.

## Rules

1. When a pickup order's actor comes to rest on its cell in a Step, the sack stays on the ground in that Step.
2. On the next Step the actor takes the sack inside Step, with no driver call; on the Step after he completes.
3. A SAV written between arrival and take loads with the order held, and the first Step after LOAD takes.
4. Every arrived taker is served on the Step after his arrival, in entity order, and the window posts the lines.
5. The arrival still waits for zero Transit and the cell centre.

## Code

| kind | its one builder | change |
|---|---|---|
| actor order arm in the sim step | `pkg/sim/step.go` stepWorld order dispatch | calls `stepSackPickups` before `takePendingOrders` |
| sack pickup | `pkg/sim/sackpickup.go` | `SettleSackPickup` becomes the Step arm `stepSackPickups` |
| pickup completion | `stepPickupCompletions`, `takePendingOrders` | both skip actors the arm completed in this Step |
| step report | `pkg/sim/step.go` StepReported | adds `SackPickups` |
| quest documents' holder | `pkg/game/world.go` questDocuments | passed once to `SetSackDocuments` |
| SAV order projection | `pkg/game/savactoractions.go` | unchanged |

## Proof

| test | rules |
|---|---|
| `TestAPickupOrderTakesInsideStepOnTheStepAfterArrival` | 1, 2 |
| `TestASAVBetweenPickupArrivalAndTakeLoadsAndTakes` | 1, 3 |
| `TestPickupArrivalWaitsForRatedStride` | 1, 2, 5 |
| `TestThePickupArmServesEveryArrivedTakerOnTheNextStep` | 4 |
| `TestSackPickupRecord` | 2, 4 |

Release tests at the release: `TestReleaseAPickupWhoseSackWentCompletesAfterColdLoad`,
`TestReleaseMidStrikePickupCurrentSAVAppColdLoad`, `TestReleaseHoldStrikeReplacesPickupSAVAppColdLoad`,
`TestReleaseMissionLoadShowsPendingPickupItems`, on EN and RU.

## Open debt

- DIV-337: the owner-directed wait for a finished crossing; DIV-338: destination slot and refusal string.
