# A mission has a clock for the scripts

## Result

A mod acts in each second of a mission, in both games and in network play. Saving and loading loses no second.
A script finds the living units near a unit or a cell, the nearest first, and a window shows only those the player sees.
A script takes things out of a pack, all or none, and gives several at once.
Two small mods show it: a silver ring that hurts its bearer, and five bones that buy a ring.

## Authority

- Owner: a script call has one name and form and works alike anywhere. Commands are explicit, and each acts at once.
- Maintainer direction: a fact each second, a question for the units near a place, and taking things from a pack.

## Rules

1. `on_second` is told once a second for the whole map, to every mod in load order, before the units move.
2. Its time grows by exactly 1, from 1. A SAVE and LOAD neither loses nor repeats a second.
3. Its party is the living permanent heroes of every person by player number. It may be empty.
4. `pay` in it takes the gold of the one person who plays. With several persons, or no hero, it refuses with `gold`.
5. `get_units` gives living units as they are now: no bodies, no buildings, and not the unit it is asked about.
6. With `near` the nearest comes first, and of two equally near the lower id. Without it the order is by id.
7. `reach` is 1 to 255 cells from edge to edge, only with `near`. `owner` is a player the map has.
8. The list holds the 64 nearest. Its price is 64 steps and one for each unit in it.
9. An event sees every unit. A window, a line on the map and a press see those the player is shown.
10. In a town there is no map: a press refuses in words, a drawing is an error.
11. `take_item` takes 1 to 1,000 things of one word out of the pack, all or none. What is worn stays.
12. `give_item` gives 1 to 1,000 things, all or none.
13. Two machines of a network game stay equal through all of it, also when one joins from a save in the middle.
14. A unit keeps its id in the memory of a mod through SAVE and a cold LOAD, id 0 too.
15. The examples `thorn-ring` and `bones` load in both games and do what the guides say.
16. The check names a wrong number, a wrong kind and a call that stands where it does not run.
17. Between two missions `take_item` and a count in `give_item` work, and `get_units` stops: the map is over.

## Code

| kind | its one builder | change |
|---|---|---|
| fact told to scripts | `pkg/sim/missionevents.go` tellParty | The start, the win and each second |
| table of events | `pkg/modrt/events.go` events | Row `on_second` |
| table of calls and places | `pkg/modrt/callplaces.go` callRules | Rows `get_units` and `take_item` |
| picture of who stands where | `pkg/sim/unitsnear.go` unitPlaces | New, dropped with the picture `cell` and `spawn_unit` ask |
| question to units | `pkg/rules/unitsource.go` UnitSource | UnitsNear |
| loss of carried things | `pkg/sim/usepotion.go` consumeCarried | Takes a count. A potion and `take_item` share it |
| things into a pack | `pkg/sim/cheats.go` giveCarried | Takes several stacks, and asks for room first |
| change of a pack in a town | `pkg/game/modtown.go` changePack | `give_item` and `take_item` share it |

## Proof

| test | rules |
|---|---|
| `TestTwoMachinesKeepTheSecondsOfAMission` | 1, 2, 6, 13, 15 |
| `TestMissionFactsReachEachPlayerOnce` | 1, 2, 3, 4 |
| `TestEventActInEveryEventAtBothBounds` | 11, 12 |
| `TestScriptsPutUnitsOnTheMap` | 5, 6, 7, 8, 9 |
| `TestUnitsAndCellsInPagesAndChecks` | 7, 8, 9, 10 |
| `TestScriptCheckNamesCallsSettingsAndMemory`, `TestCallArguments` | 16, 17 |
| `TestBetweenMissionsIsToldOnceAWin` | 17 |
| `TestTownCommandsStopAtTheFailingLine` | 10, 11, 12 |
| `TestSavedItemOperations1115MoveEquipDropConsumeAndContinuation` | 11 |
| `TestATreasureIsSoldForHalfAndNeverWornOrShelved` | 11, 15 |
| `TestAUnitIDInModMemoryNamesTheSameUnitAfterLoad` | 14 |

Release tests at the release: none.

## Open debt

- Taking a unit off the map by a script. Its rules are not settled.
- `-check` runs no handler, so an error that only a run shows, such as an empty party, is found in play.
- A unit id is not kept for a creature of a mod that was off and came back.
- In a town `take_item` takes a part of a stack one by one. A part of many hundreds is not measured.
