# A second-game save keeps the settings, groups and hands of the running game

## Result

Loading a mission of the second game no longer changes how the party marches, retreats or casts by itself.
Game Options shows the saved formation and retreat until the player confirms them, presses their key or loads again.
A save made in a town keeps the formation and the retreat the player has chosen.
After a mission the town's save also holds the party's group as it stood there.
A save after changing a weapon or armour in a loaded mission holds the shot and defence numbers of the new things.

## Authority

- Formation at a LOAD: `R2-ENGINE-5286`, `R2-ENGINE-3092`; retreat: `R2-ENGINE-613`, `R2-ENGINE-614`, `R2-ENGINE-1499`.
- A town file: `R2-ENGINE-1402`; first game `SAV-1485`; view and panels `SAV-1952`.
- Automatic casting: `R2-ENGINE-5280`, `R2-ENGINE-5506`.
- Groups: `R2-ENGINE-5406`. Worn things: `R2-ENGINE-4085`, `R2-ENGINE-947`, `R2-ENGINE-2719`.
- First game at a LOAD: `DIV-1290`, whose owner ruling keeps the saved settings.

## Rules

1. A mission LOAD of the second game leaves the party marching and retreating by what the program held before it.
2. A program just started holds the player's stored formation and retreat, or Auto and Off without them.
3. After that LOAD Game Options shows the saved ones, and a SAVE writes the ones in force and the shown ones apart.
4. OK in Game Options, the key or the next LOAD puts the shown ones in force.
5. A mission LOAD of the second game puts the program's automatic-casting setting in force over the saved one.
6. A mission SAVE writes that setting for the local player, the default too; another player keeps his own bytes.
7. A town SAVE writes the last mission's view and panels, but the formation and retreat the program holds.
8. A town reached from a mission saves the formation and the casting setting of its end, or those of OK in the town.
9. That town saves the party's groups of the mission: members in order, orders and number.
10. The first game takes formation, retreat and casting from the file at a mission LOAD and no groups from a mission.
11. A network game leaves the program with the formation the player had chosen before it.
12. After a swap in a loaded mission a SAVE of either game forms the shot and defence bytes from the worn things.
13. A running spell stays counted in those bytes.
14. A town LOAD gives the formation and the retreat of the file to the program.

## Code

| kind | its one builder | change |
|---|---|---|
| program settings over a LOAD | `pkg/game/programoptions.go` programOptions | new; read before a LOAD, stored after it |
| settings a town file carries | `pkg/game/programoptions.go` townLabels | new; one row reads and writes a setting |
| option leaves of a file | `pkg/game/nativecityapplication.go` applicationLeaves | one list for a town and a mission |
| mission LOAD | `pkg/game/resume.go` installCandidate | asks the campaign whether the program's settings stay |
| Player preference block | `pkg/game/savkillgrades.go` secondPlayerTables | writes the local setting, the default too |
| groups of a town | `pkg/game/citygroupcarry.go` takeMissionGroups | the mission's groups in the town's kept form |
| retreat thresholds | `pkg/sim/playercommand.go` SetRetreatMode | a LOAD calls the command's own rule |
| worn bytes of a Human record | `pkg/game/savactorproject.go` projectWornWeaponArm | the ranged triple and the defence block too |

## Proof

| test | rules |
|---|---|
| `TestSecondLoadKeepsTheProgramsOptions` | 1, 2, 3, 4, 5, 6, 7, 8, 10, 11, 14 |
| `TestSecondPlayersKeepTheirFormation` | 1, 2, 6 |
| `TestSecondPlayersKeepTheirAutoCastMask` | 5, 6 |
| `TestReleaseSecondTownDruidsAfterMissionFifty` | 8, 9 |
| `TestAWornSwapSavesTheShotAndDefenceBytes` | 12, 13 |

Release tests at the release: `TestReleaseSecondTownDruidsAfterMissionFifty`.

## Open debt

- `DIV-4305`: whether a change of gear in the first town scales a new hero's mana word.
- `DIV-7088`: the next mission takes the formation of the profile, not the one the program holds.
