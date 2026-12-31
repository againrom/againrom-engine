# A mod's script puts a unit on the map

## Result

A script can make a creature or a person appear on a cell of a running mission with `spawn_unit`.
It works in every event, in both games and in network play.
`cell` answers whether the ground of a cell takes a unit and whether another unit holds the cell.
The example avenger sends another orc after the killer of one, a set number of times in a mission.

## Authority

- Owner request for a call that puts a unit on the map, by name and place, for a named player.
- Owner request that a cell a unit steps into takes no other unit, and that nothing gets stuck by it.
- Neither original has such a call. A unit is built by the constructor both originals' map units share.

## Rules

1. `spawn_unit` names a row of Units, a type with its tier, or a row of Humans. Case does not matter.
2. A creature comes before a person. A type alone is tier 1. A row that makes a hero names no unit.
3. An unknown name or tier is an error. `-check` finds it when the script writes it as a literal.
4. The unit has the numbers of its row at the difficulty of the mission, after a load too.
5. Without an owner it joins the lowest computer player to whom the lowest human player is hostile.
6. A player the map lacks or who has left is refused.
7. The unit stands on exactly the cell asked for or is refused.
8. All scripts together make 16 units per tick, and none while 2,048 living units stand on the map.
9. A refusal changes no byte and takes no draw. The function stops and the trace names the reason.
10. The unit of a computer player guards and fights what it sees.
11. The unit of a human player is hired until the mission ends. It is no hero.
12. It gives experience, gold, loot and quest credit, and counts where a script counts living units of a player.
13. It has no map number. No group the script names takes it in.
14. A cell is taken by a unit that stands on it, steps into it or is about to step into it, in its own layer.
15. The end of an order takes a unit. The one ordered there stops beside it.
16. `cell` answers by the rule of 14 for the size and way of moving of the unit asked about.
17. Off the map both answers are False. A window gets None for a cell its player does not see now, and counts no unit he is not shown.
18. A drawing function cannot make a unit. A button is refused and `-check` warns. In a town `cell` stops the function.
19. A unit made in the middle of a step leaves the references of the running passes good.
20. Two players and a loaded game stay equal. A save opens with the mod off, and the unit stands unless its creature is the mod's own.

## Code

| kind | its one builder | change |
|---|---|---|
| unit | `pkg/sim/createactor.go` createActor | a script's unit is built over the arrays the running passes hold |
| acting call | `pkg/modrt/action.go` action | `spawn_unit` with the refusals of the others |
| unit template | `pkg/mapload/cheatfactory.go` CheatCreature | kept per row in the script words, with the difficulty |
| name of a unit | `pkg/mapload/unitname.go` UnitRow | row, type and tier for `spawn_unit`, `cell` and `-check` |
| cell answer | `pkg/sim/spawnunit.go` cellTakes | one function for `cell` and `spawn_unit`, over the units of the route plane |
| room for new units | `pkg/sim/spawnunit.go` keepRoom | taken before each pass that asks a script |
| where a script may call | `pkg/modrt/callplaces.go` callRules | a row for `spawn_unit` and one for `cell` |
| page reads | `pkg/modui/reads.go` Reads | a page is drawn anew when a cell it asked about changes |

## Proof

| test | rules |
|---|---|
| `TestScriptsPutUnitsOnTheMap` | 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 17, 19, 20 |
| `TestACellSomebodyStepsIntoTakesNoUnit` | 7, 14, 15, 16, 20 |
| `TestUnitsAndCellsInPagesAndChecks` | 3, 17, 18 |
| `TestEventCallsReachTheWorld` | 1, 5, 6, 7, 8, 9, 16, 17 |
| `TestCheatActorPrefersUnitsForSharedNamesAndHeroFlag` | 1, 2, 3 |
| `TestTownCommandsStopAtTheFailingLine` | 18 |
| `TestScriptCheckNamesCallsSettingsAndMemory` | 18 |
| `TestScriptFieldsMatchGuide` | 16 |
| `TestAnAvengerStandsWithItsModOff` | 1, 10, 20 |

## Open debt

none
