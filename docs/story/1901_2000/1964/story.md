# Second-game fidelity: patrol point, Diplomacy rows, item load, script trace, teleport

## Result

In the second game, a patrol group without waypoints now sends every member to the group's one shared point and keeps
that point until all members are close or a count runs out. The Diplomacy Settings window lists the local player with
the others. An over-capacity stored item follows the server's exemption and its tag-2 cap. With script tracing on, a
one-shot trigger that fires posts one chat line with its index and counts. Action 27 now moves a dead or off-map unit.

## Authority

- Claims: R2-ENGINE-4347, 4440, 4485, 4486, 4487, 4235, 4293, 4492, 4493, 4494, 4297, 4490, 4491.
- Owner direction for story 1964: build the five answered questions of the second game's 34-question list.
- Rows: DIV-6416, 4904, 6299, 6375, 2775 and 6430 narrowed; DIV-5828, 5510 and 5806 unchanged.

## Rules

1. A second-game roam group member with no route walks to the group's point and takes no guard step there.
2. The second game's Diplomacy rows include the local player; the first game's rows are unchanged.
3. A stored item with effects and price 2 skips the capacity loop; a tag-2 first effect above 3 drops to 3.
4. A one-shot trigger passing its latch with tracing on posts one line: index, condition count, action count.
5. Action 27 relocates a dead or off-map unit; a computer unit then takes Guard.

## Code

| kind | its one builder | change |
|---|---|---|
| patrol tail | `pkg/sim/savedgroups.go` patrolRefusedTail | roam member walks to the group point |
| Diplomacy rows | `pkg/game/gamemenu.go` gameMenuContext | local player listed in the second game |
| item load | `pkg/mapload/itemcapacity.go` LowerOverCapacity | exempt items and the tag-2 cap |
| script runner | `pkg/sim/script.go` scriptPassObserved | one-shot trigger trace record |
| chat line | `pkg/game/cheats.go` cheatMessage | trace line through the same path |
| script instant | `pkg/sim/rom2script.go` action 27 | dead and off-map refusals removed |

## Proof

| test | rules |
|---|---|
| `TestGroupRoam1148KeepsActorStateButSupersedesPatrol` | 1 |
| `TestGameMenuContextReadsLiveOrderedRelations` | 2 |
| `TestEquipmentInstanceStoresAggregateOrdinaryAndCastEffectPrices` | 3 |
| `TestSecondGameMessageExecutionOrderAndObserverParity` | 4 |
| `TestSecondGameAction27RelocatesAndGuardsAComputerUnit` | 5 |

## Open debt

- Original runs for rules 1 to 5 stay with the claims' Unknown lines; the client over-capacity flag is not stored.
- `secondFileItems` (`pkg/game/characteritems.go`) builds items with `price=nil`, so the price-2 exemption
  tests the engine's repriced value, not the record's +0x1c; it rarely fires on a real save.
- The original's Diplomacy bar count is unclaimed; the second game's eight bars are seven others and the local row.
