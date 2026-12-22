# Shop, Inn and the pickup key change the world only through commands

## Result

A single-player game plays as before: the shop deal, the worn items, the Inn offers and rewards and the pickup key give
the same result at the same moment. What changes is the path: each of them is now a command that the world's step
applies, the first step toward two people playing one game over a network by lockstep.

## Authority

- Owner: «Да, ставь» to the epic «Игра вдвоём»: every change to the world goes through a command that the step applies.

## Rules

1. A shop deal and a wear change the pack, purse and body only when the world's step applies their command.
2. The Inn's entry and the visitor's choice change the quests only when the world's step applies their command.
3. The pickup key takes the sack, or gives the pickup order, only when the world's step applies its command.
4. A page that holds the world applies its commands at once without a tick, before the page reads the result.
5. A refused deal or choice leaves the world and the page as they were.

## Code

| kind | its one builder | change |
|---|---|---|
| world command | `sim.Command` constructors in `pkg/sim/command.go` | five kinds with constructors |
| command dispatch | `applyCommands` in `pkg/sim/commandapply.go` | phase 1 of Step moved, one switch |
| Shop deal, Inn offer and reward, sack take | `TradeCarried`, `WearCarried`, `OpenInn`, `ChooseInn`, `PickUpSackUnderfoot` | arms call them |
| page apply | `StepHeld` in `pkg/sim/pagecommand.go` | phase 1 alone, no tick |

## Proof

| test | rules |
|---|---|
| `TestPageCommandsChangeTheWorldOnlyWhenAStepAppliesThem` | 1, 4, 5 |
| the existing `pkg/game` Shop, Inn, Pickup, Sack and Mission tests | 1, 2, 3, 4, 5 |

Release tests at the release: none.

## Open debt

- Cheats, setup setters (`SetMainHeroes`, `SetSackDocuments`, `SetBuildingVisits`) and `ReplaceStock` stay direct.
- `Mission.PickUpUnderfoot` and the scenario harness call the take directly: no map drives them.
- Shop stock and the page's deal stay front-end state; per-player pages are a later story.
- The deal lists reach the step through a source the caller hands it; a network needs them on the wire.
- No divergence row: ROM1 behaviour and single-player hashes are unchanged (DIV-6437 to 6446 unused).
