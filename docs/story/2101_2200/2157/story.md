# A mage can stop to help between steps

## Result

A mod can let a mage pause to help the party on the way to a destination.
The mage stands still to cast and resumes the walk after recovery.
The example adds a switch and a health threshold to each mage's spell book.
The switch starts off.
One function can choose spells both at rest and on the move.

## Authority

- Owner request to let a walking mage stop to help in both games.
- Owner request for the same fields in both spell choices and one table of events.
- DIV-3191 requires a standing cast through the same order as a player's cast.
- DIV-7886 gives a free mage a separate choice of spell at rest.
- DIV-7999 covers the optional pause between steps.

## Rules

1. A human player's permanent mage may stop once at an intermediate cell centre. The next stop needs another step.
2. Mages who finish a step together each get a choice, up to eight calls per tick in unit order.
3. A new order, attack, pickup, collection, retreat, escort, building use or other action takes priority.
4. Only available support spells and their targets appear. An assigned spell can qualify on its own.
5. The first game's idle heal keeps its mana reserve when support is off.
6. Passing or returning an unlisted pair leaves the walk and random draws as they were.
7. The example heals below the chosen percentage and otherwise tries Haste. Each mage must opt in.
8. A save during the pause keeps the setting, spell and destination. The two players still agree after loading.
9. The ordinary casting rule keeps its own turn, attack forecasts and decisions.
10. Both choices have the same fields. In motion, walking is 1 and attacks is empty. At rest, walking is 0.
11. A new destination given during a cast replaces the old one. The mage finishes casting before moving.
12. A walking mage accepts only a pair. A third part gets a message to leave out lead.
13. If two mods supply the same spell choice, only the ordered winner answers.
14. Each event keeps its trace text. Only answers to questions can change a setting.

## Code

| kind | its one builder | change |
|---|---|---|
| script event | `pkg/modrt/events.go` events | separate call limits, trace formats and permission to change a setting |
| spell fields | `pkg/modrt/events.go` castFields | share both choices and mark a walking mage |
| step | `pkg/sim/unitwalk.go` runUnitPart | check completion around the movement pass |
| assigned spells | `pkg/sim/spell.go` autoCastOrderAt | keep the idle heal at a pause when support is off |
| spell choice | `pkg/sim/castrule.go` castOptions | filter the book and include assigned support and idle healing |
| cast | `pkg/sim/castrule.go` castByRule | start the listed choice through startUnbidden and castOrder |
| hero settings | `docs/mods/examples/march/main.star` ui.entry | show two controls in the spell book |

## Proof

| test | rules |
|---|---|
| `TestWalkCastStopsOncePerStep` | 1, 2, 3, 4, 5, 6, 11 |
| `TestMarchHealsAndResumesAfterLoad` | 1, 2, 7, 8 |
| `TestCastRuleSharesAutomaticChoices` | 9 |
| `TestPassingCastRuleKeepsDrawsAndHash` | 9 |
| `TestTutorModChoosesByTheForecast` | 9 |
| `TestTrainingAdmissionLimitsAndPrecedence` | 10, 12, 13, 14 |
| `TestScriptFieldsMatchGuide` | 10 |

Release tests at the release: `TestReleaseASupportSeriesSurvivesSavesAndTowns`,
`TestReleaseCastOrderSAVRestoresTheCast`.

## Open debt

none
