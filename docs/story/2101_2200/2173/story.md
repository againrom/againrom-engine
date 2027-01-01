# Scripts give orders and hear of things

## Result

A mod can order a unit of a computer player to move, attack, patrol, guard, defend or follow, in both games.
It also hears when a potion, a scroll or a book is spent, and when a hero changes what he wears.
Two small mods show it: two guards patrol and attack who comes near, and a diary counts the potions that are drunk.

## Authority

- Owner: orders of scripts are for units of computer players for now. What a script causes wakes no event but a death.
- Owner: a script call has one name and form and works alike anywhere.

## Rules

1. `order_unit(unit, order, target)` works in any event of a mission and in a press on a map, in both games.
2. `none`, `guard`, `stand` and `roam` take no target. A wrong word, and a target missing or not wanted, is an error.
3. `move`, `attack_move` and `patrol` take a unit or a cell, `attack`, `defend` and `follow` a unit.
4. An order is carried out at the end of the step, in the order of the calls, as "Order a unit" of a map is.
5. A unit as the target of `move`, `attack_move` or `patrol` is the cell he stands on at the call.
6. `guard`, `defend` and `follow` take the distance the game takes where a map gives none.
7. That is 3 cells for `defend` and `follow`, and for `guard` the unit's own sight, 8 cells at least.
8. An order is dropped when by the end of the step its unit or target has fallen or left, or the unit is a person's.
9. The unit gets a Group of its own. One whose Group a check of the mission names is refused with `mission`.
10. A unit of a person is refused with `owner`, a hired or summoned one too.
11. One not on the map, or unseen in a press, is refused with `unit`, as a target with `target`, as a cell with `cell`.
12. A refusal leaves the World as it was. In a town the reason is `map`.
13. No order waits in a SAVE. Two machines stay equal, and a loaded game plays on as the one that was not saved.
14. `on_item_used` is told once for each potion, scroll or book spent, with the thing and the health it gave at once.
15. A refused use, `take_item`, a trade and a drop are not told.
16. `on_gear_changed` is told once a step for a permanent hero whose worn things differ from those at its head.
17. It lists what he put on and what he took off. A thing that only changed its place is in neither list.
18. It is not told of `enchant_item`, of what `on_weapon` swaps, at a LOAD, or of a hero who fell, left or came then.
19. 64 calls of each event a step. Nothing is kept or compared when no mod listens.
20. The check names an unknown order, a missing or unwanted target and a cell where a unit is needed.

## Code

| kind | its one builder | change |
|---|---|---|
| order of a script | `pkg/sim/unitorder.go` OrderUnit | New: refusals, a list until the end of the step |
| order to a unit by a map | `pkg/sim/script.go` cmdGroupOrder | Called as it is |
| which target an order takes | `pkg/rules/event.go` OrderTarget | New table, read by the call and the check |
| facts of a step | `pkg/sim/stepfacts.go` tellFacts | Two more kinds |
| calls, places and arguments | `pkg/modrt/callplaces.go`, `pkg/modrt/callargs.go` | Row `order_unit` |
| events | `pkg/modrt/events.go` | Rows `on_item_used` and `on_gear_changed` |

## Proof

| test | rules |
|---|---|
| `TestScriptUnitOrders` | 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13 |
| `TestScriptItemUses` | 14, 15, 19 |
| `TestScriptGearChanges` | 16, 17, 18, 19 |
| `TestItemUsedAndGearChangedFields` | 14, 17 |
| `TestEventCallsReachTheWorld`, `TestItemUseAndGearChangeReachTheWorld` | 1, 9, 10, 11, 14, 16, 17 |
| `TestTownCommandsStopAtTheFailingLine` | 12 |
| `TestScriptCheckNamesCallsSettingsAndMemory`, `TestCallArguments` | 1, 2, 3, 20 |

Release tests at the release: none.

## Open debt

- none
