# A debug mode of the map

## Result

One key shows on the mission map what every creature does.
Each creature has its way, a short label with its order, its cell and its goal, and a line to the one it attacks.
The areas the map's triggers watch are outlined, and a box tells about the creature or the trigger under the pointer.
A map maker sees why a creature stands and why a trigger waits; the same key hides everything again.
In a network game the host decides whether the players may open the mode.

## Authority

- Owner: «на карте показывается поиск пути всех существ»; the current order, the cell and goal, the queue if any.
- Owner: «еще хорошо бы выводить области триггеров если они имеют область».
- Owner: «в сетевой выключи отладочный режим, либо чтобы его явно в настройках можно было включить, стартера».
- Owner: «важна именно галочка у хоста, а не подключившегося игрока».
- `DIV-7837`: the key, what it shows of things the player does not see, and the network game.

## Rules

1. Ctrl+Shift+F9 switches the mode in a mission of both games. The Keys page lists it; it cannot be moved.
2. The mode stays on through LOAD and the next mission until the program ends. No save and no profile holds it.
3. Every creature shows its way with a cross on the last cell, and a thin line to the target it aims at.
4. An invisible creature shows too; the pointer still cannot pick it. What the player does not see is paler.
5. A colour names the kind of order. The label names the order in English capitals in every language (owner).
6. The label also has the creature's cell and the goal's. Where labels would overlap, a dot stands.
7. The box is about what is under the pointer: creature, building, sack, body or trigger area.
8. With nothing there the box is about the first selected creature. It stands clear of the traffic box.
9. The box shows only what the game holds. A row without a value is left out.
10. The act that runs stands first, then what truly follows it, each order once; one still on its way says so.
11. The box says why a creature stands if the game holds the cause, and counts the steps to the group's pass.
12. The box's creature also shows how far it sees and strikes, the cells it holds and who aims at it.
13. In a network game the mode is off unless the host's starter allows it; this decides for every player.
14. Closed in a network game, the key answers with one line. The mode is back in the next single game.
15. Open in a network game, it shows own creatures alone: no unseen goal, no sack, no trigger.
16. Off, the mode reads and draws nothing. On, it reads the world once a step and changes nothing in it.
17. The box or square a trigger's condition asks about is outlined with the trigger's number and name.
18. A square round a unit goes with it. A trigger that fires one time is pale after it has fired.
19. The box tells up to three triggers of the pointer's cell, the smallest area first, each with its state.
20. It says how often the trigger fires and whether each condition with an area holds.

## Code

| kind | its one builder | change |
|---|---|---|
| orders of a unit | `World.UnitReadout`, `World.UnitOrders` | new, the one reader |
| trigger areas | `mapload.ScriptAreas` | also for a running map; `ConditionOf` finds the condition in the program |
| outline of cells | `Viewer.cellOutline` | the editor and the mode share it |
| strokes on the map | `markCanvas.strokes` | ways, areas and the grid |
| mission layers, keys, panels | `missionLayers`, `missionBindings`, `composeItems` | rows |
| host's options | `launchOptions` in `SessionStart` | one field |
| starter setting | `launch.Settings` | one row |

## Proof

| test | rules |
|---|---|
| `TestUnitReadoutStatesOrderGoalAndQueue` | 9, 10, 11, 16 |
| `TestMapDebugShowsEveryUnitsOrder` | 2, 3, 4, 5, 6, 7, 8, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20 |
| `TestMapDebugShowsTheTriggersAreas` | 13, 15, 17, 18, 20 |
| `TestMissionKeyTableListsEveryKeyOnce`, `TestMissionKeyRowsReadAsTheBaseRead` | 1 |
| `TestLaunchArgsExactArgv` | 13 |

Release tests at the release: none.

## Open debt

- none
