# A script takes a unit off the map without a death

## Result

A mod can make a unit leave the map at once, with no body, no loot and no experience for anyone.
What the unit wore and carried goes with it, and its place is free for another.
A permanent hero and a person the mission needs stay, and the refusal says why.
A hired man who leaves this way counts as fallen when the mission ends.
A small mod shows it: a squirrel keeps the hero company for thirty seconds and is gone.

## Authority

- Owner: the call never takes a permanent hero or a person the mission depends on; a removed hire counts as fallen.
- Owner: what a script causes wakes no event except a death. A removal is no death.

## Rules

1. `remove_unit(unit)` works in any event of a mission and in a press on a map, in both games and in network play.
2. The unit leaves its cell at once. Another may stand there in the same function.
3. No body, no sack, no experience, no gold, no kill credit and no `on_kill` come of it.
4. Nothing strikes, orders, moves or tells of the unit later in the same step, and it is in no list after the step.
5. A permanent hero is refused with `hero`, whoever commands him.
6. A unit named by a check of the map script or by a task of an inn is refused with `mission`.
7. One who has fallen, has been removed or is off the map is refused with `unit`. In a press, so is a unit of another.
8. A refusal leaves the World as it was. In a town the reason is `map`.
9. A mission won by killing everyone can be won by removing the last enemy. A task that counts deaths does not move.
10. A removed hire is fallen at the end of the mission, also after a SAVE and LOAD.
11. A SAVE after the step does not hold the unit, and its LOAD plays on as the game without the break does.
12. Two machines of a network game stay equal through it, also when one joins from a save in the middle.
13. The check names the call where it does not run, and warns of a hero taken from the party of an event.
14. The example `familiar` comes beside the hero in second 1 and is gone 30 seconds later, in both games.

## Code

| kind | its one builder | change |
|---|---|---|
| removal by a script | `pkg/sim/unitremove.go` RemoveUnit | New: refusals, the cell, the last act of a step |
| units leaving the World | `pkg/sim` unitLeaveRules, takeUnits | A removed unit leaves by the plan of a lost creature |
| whom the mission names | `pkg/sim/unitremove.go` MissionNames | Moved from the LOAD in `pkg/game/modgoneclass.go` |
| table of calls and places | `pkg/modrt/callplaces.go` callRules | Row `remove_unit` |
| table of arguments | `pkg/modrt/callargs.go` callShapes | Row `remove_unit` |
| words of a refused press | `pkg/modrt/unitplace.go` mapWords | `unit`, `hero`, `mission` |

## Proof

| test | rules |
|---|---|
| `TestScriptsTakeUnitsOffTheMap` | 1, 2, 3, 4, 5, 6, 7, 8, 9, 12 |
| `TestTheFamiliarLeavesAfterItsTime` | 3, 11, 14 |
| `TestTwoMachinesKeepTheSecondsOfAMission` | 11, 12 |
| `TestAUnitIDInModMemoryNamesTheSameUnitAfterLoad` | 11 |
| `TestEventCallsReachTheWorld` | 5, 7 |
| `TestAFallenHiredManTheCullRaisesStillLeavesThePool` | 10 |
| `TestReleaseSecondDeadUnitHireSavesAndLoads` | 10, 11 |
| `TestTownCommandsStopAtTheFailingLine` | 8 |
| `TestScriptCheckNamesCallsSettingsAndMemory`, `TestCallArguments` | 13 |

Release tests at the release: none.

## Open debt

- A thing the mission needs goes with the unit that carried it. The guide tells the author to take it out first.
- A map whose script only acts on a unit, without a check about him, does not protect him.
- An Outpost sends a new unit for a removed one, as after a death.
