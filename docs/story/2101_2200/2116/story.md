# The settings of a mod change while the game runs

## Result

A player changes the settings of a mod during a mission in either game.
Shared settings are in the game options under Mods. A hero's own settings open from the Mods button beside his card.
The rule of the mod uses the new value from its next event on, and a rule can change a value itself.
Values stay after a save, go on to the next mission after a victory and return to those of the entry after a retry.
In a network game every computer holds the same values.

## Authority

- Owner: «сложные кастомные правила игры пишутся скриптами». Values belong to the script interface, in both games.
- Owner: «если это не усложнит игру, а лишь расширит апи, я согласен, особенно если это унифицирует создание UI».
- `DIV-7878` covers the declaration and the order. `DIV-7879` covers the write of a rule.
- `DIV-7880` covers saves, the campaign and network games. `DIV-7881` covers the two pages.

## Rules

1. A setting with a scope is live, one value for the game or for each party hero. Without one it is a starter value.
2. Check and launch refuse a wrong declaration, naming file and line. The starter does not list or accept live settings.
3. A change is an order. It takes effect when the simulation runs it, and the page shows it as waiting until then.
4. Only the controlling player changes a hero's value and only the host a shared one. The order is checked when it runs.
5. With its answer a rule writes one value of its own mod, for the game or the hero. A bad answer drops the write.
6. A setting that is not editable is shown, cannot be changed by a player and stays as it is on Defaults.
7. Defaults gives the declared value. A value equal to its default is not stored.
8. A save holds applied values and waiting orders and becomes a SAVX. Without them its bytes are as before.
9. A victory carries the values on. A retry gives those of the entry, also after a save and load.
10. A joining player gets the current values. Network values last one map.
11. When the mod was edited since a town save, a choice is found by its key. A lost choice or type gives the default.
12. Letting go of a slider sends the value it shows, inside the page or outside it.

## Code

| kind | its one builder | change |
|---|---|---|
| settings of a mod | `mod.parseSettings`, `ResolveSettings` | scope, editable and bounds |
| script | `provider.bind`, `limitedCall` | live reads and `change` |
| order | `commandKinds`, `World.applyCommands` | one kind for the game and one for a hero |
| World form | `formSection`, `formWrappers` | one optional section |
| save | `currentActionData`, `modMark` | values of the mission and of the entry |
| campaign store | `modKind`, `worldCarrierSet`, `mod.SettingRecord` | one row for live settings, values as text |
| pages | `settingsPage`, `pushButton` | rows from the declarations and two entries |
| network | `turnSchedule.take` | a remote packet cannot name the local player |

## Proof

| test | rules |
|---|---|
| `TestLivePracticeSaveRetryAndVictory` | 1, 2, 3, 5, 6, 7, 8, 9 |
| `TestLiveOrdersAgreeAcrossPeersAndJoin` | 3, 4, 6, 10 |
| `TestAbsentLiveSettingsKeepSaveBytes` | 2, 8 |
| `TestTrainingAdmissionLimitsAndPrecedence` | 5 |
| `TestSettingsRowsCarryTheDraftAndUseThePageControls` | 6, 7, 12 |
| `TestTheCanonicalWorldsFieldSetsArePinned` | 8 |
| `TestATownSaveKeepsLiveChoicesByTheirKeys` | 11 |

Release tests at the release: none.

## Open debt

- A LOAD drops the values of a hero whose body is gone. No test plays it for want of a fixture with two heroes.
- No test opens a message while the Mods button of a hero is held, or sends a forged network packet.
- The values are not shown in town or on the world map.
