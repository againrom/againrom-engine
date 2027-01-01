# What the scripts have works alike everywhere

## Result

A button over a map does what an event of a mission does: calls a unit, sets a relation, writes above a unit, enchants.
A chance works in a town, and a LOAD does not change its answer. Health and mana stop at the maximum.
An author sees what a script prints, asks for room in a pack, and keeps the texts of a script in the files of the mod.
Several mods may answer one question: who answers None passes it on. A mod alone acts as today.

## Authority

- Owner: a script call has one name and form and works alike anywhere. A press on a map may do what an event may.
- Owner: commands are explicit. Each acts at once, and nothing done is taken back by itself.

## Rules

1. `spawn_unit`, `set_relation`, `ui.float_text` and `enchant_item` work in a press on a map, as an order of the step.
2. Every machine of a network game gets the same unit from one press.
3. A person of a network game settles his relations himself. A cell that is taken refuses.
4. `enchant_item` works in events and in presses on a map. The piece keeps its place and its weapon set.
5. After `enchant_item` health and mana stay as they were, within the new maximum.
6. A page of a shop or an inn on a map takes no command. The guide says why.
7. `chance` works in a press in a town. It never moves the luck of the shop, the tavern or another draw of the game.
8. In the seeded mode `chance` draws from a state the save holds: one save gives the same answers after every LOAD.
9. In the original mode the game draws from that state, so `chance` has its own stream. A LOAD starts it anew.
10. `print` is told as mod, file, line and text in `-check`, with `-trace-rules` and in a headless run, nowhere else.
11. One step tells at most 64 lines of a mod, and once that more came. A drawing tells a line again when it differs.
12. `modify_hp` and `modify_mana` stop at the maximum and return the new value. Downward they refuse as before.
13. `has_room(unit, name)` answers whether `give_item` of that thing would be taken now.
14. `tr("key")` reads `text/<lang>/strings.toml` in the language of the game, else in English, else in the other.
15. `tr("key", n=5)` and `tr("Gold: {n}", "Золото: {n}", n=5)` put a number for `{n}`. Without one braces stay.
16. The check names a key that no file holds and a number that no text shows.
17. `on_cast`, `on_walk_cast`, `on_training`, `on_clear_path` and `on_weapon` ask the later mod of the load order first.
18. Its None, a refusal or an error passes the question to the mod before, and at the end to the rule of the game.
19. A message about a refused answer names the mod that gave it. What a mod that passed wrote with `change` stays.
20. `on_before_damage` stays a chain in load order: each mod sees what the last one left.

## Code

| kind | its one builder | change |
|---|---|---|
| table of calls and places | `pkg/modrt/callplaces.go` callRules | Rows, `print`, `has_room` |
| acting call | `pkg/modrt/action.go` acting | A press on a map becomes an order for more calls |
| change of a World by a script | `pkg/sim/eventact.go` eventAct | EnchantItem over WearCarried |
| draw of a session | `pkg/random/service.go` Service | Chance |
| question to units | `pkg/rules/unitsource.go` UnitSource | HasRoom beside CountItem |
| text by key | `pkg/mod/items.go` TextLookup | Read by `tr` |
| decision of several mods | `pkg/modrt/events.go` bind | askBefore: the later mod first |

## Proof

| test | rules |
|---|---|
| `TestMapPressActsAlikeOnEveryMachine` | 1, 2, 3, 4 |
| `TestScriptCheckNamesCallsSettingsAndMemory` | 1, 4, 6, 7, 16, 20 |
| `TestChanceGoesOnFromTheSavedState` | 7, 8, 9 |
| `TestTownCommandsStopAtTheFailingLine` | 7, 12, 13 |
| `TestPrintIsToldWithItsPlace` | 10, 11 |
| `TestEventCallsReachTheWorld` | 4, 5, 12, 13 |
| `TestMapPressWaitsThroughSaveAndAnswers` | 1, 2, 4 |
| `TestHandSetRuleTakesTurnsAndYieldsToOrders`, `TestSourceEquipBindsAPlainStaffRow` | 4 |
| `TestEventActInEveryEventAtBothBounds` | 12 |
| `TestTextByKeyTakesNumbers` | 14, 15, 16 |
| `TestTrainingAdmissionLimitsAndPrecedence` | 17, 18, 19 |
| `TestCastRuleRejectsUnlistedChange` | 18, 19 |

A release test of both games, `TestReleaseHandsExampleInTheFirstMission`, enchants a worn sword and again after a LOAD.

## Open debt

- Commands on a page of a shop or an inn on a map.
- A line of `ui.float_text` of a mod that passed is not shown when the game refuses the answer of the next one. Its
  `change` stands.
- `enchant_item` on the weapon a hero has worn since he was created: it is no thing of its own in the World yet.
