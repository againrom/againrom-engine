# Combat experience and rising text

## Result

A mod can give experience only for kills in either game.
The example gives the killer or party the full enemy value, at least one point before sharing and caps.
Each recipient sees the actual gain rise in green beside the damage figures.
Any mission event can show a short message above a unit.

## Authority

- Owner direction makes attack and kill events facts. A mod may add effects after the game acts.
- Only a rule such as experience may omit the ordinary action. Both games keep their own unmodified behaviour.

## Rules

1. A swing or bow shot at a unit reports one start and one resolved end. A restored wind-up keeps its start.
2. Buildings and spell attacks give no swing facts. A weapon spell on a blow finishes before the end fact.
3. A miss or refusal gives hit zero. Armour can stop all damage on a hit. Only the blow counts towards damage.
4. A fall includes the weapon spell. A final death reports a kill even without a killer. Absent units are None.
5. The hit estimate uses the missed roll or a midpoint, armour and caps for a hero against a hostile computer unit.
6. All mods receive each fact in load order with their own settings. An error or answer leaves the next mod its turn.
7. Starts, ends and kills have separate tick limits of 64, 128 and 240. Each mod gets 512, 512 and 1024 steps.
8. Training keeps its percentage. Its miss and wound awards join blow, spell, book, poison and kill awards.
9. The last mod takes each award first. One current_action passes it down to earlier mods and finally to the game.
10. Returning nothing without delegation skips the rest. An error before acting passes the award down.
11. Errors after delegation or payment keep all payments. The game pays beyond 64 awards per tick, 512 steps per mod.
12. The whole target value includes Mind and game modifiers. Ordinary worth precedes personal caps.
13. Up to four give_experience calls pay final amounts without recursion. Each receiver faces the usual refusals.
14. Living permanent heroes of the same player on the map share. This includes companions and excludes hires.
15. Eligible members share equally. Spare points go to the actor first, then in ascending unit order.
16. The actor trains the deed skill, others their weapon or main school. An explicit skill selects one slot for all.
17. Both methods return positive gains in payment order. At the skill limit the hero gets no gain or label.
18. The killxp example pays only at final death, using at least one point before sharing. Gold and quests stay intact.
19. Mission handlers may draw 16 labels each and 128 per step. A failed handler loses its own labels.
20. Local labels stack beside damage. Two peers and a joining player agree on the world every turn.
21. Facts alone leave draws and hashes unchanged. With no listener no event, party or forecast is built.

## Code

| kind | its one builder | change |
|---|---|---|
| handler | `pkg/modrt/events.go` provider.bind | combine fact listeners and pass ordinary awards down |
| blow | `pkg/sim/combat.go` resolvedBlowDamage | share damage calculation with the forecast |
| skill | `pkg/sim/skill.go` skillCredit | check each receiver before paySkill |
| party | `pkg/sim/savedgroupcommands.go` liveMainHeroes | filter by player and presence |
| kill | `pkg/sim/itemattribution.go` processKillCredit | retain value before counting the victim |
| observation | `pkg/sim/livesettings.go` askRule | bound accepted text per step |
| figure | `pkg/ui/numeral.go` receiveNumeral | stack labels and retain the damage merge |

## Proof

| test | rules |
|---|---|
| `TestExperienceCausesForecastAndBudget` | 1, 2, 3, 4, 5, 7, 8, 11, 12, 13, 14, 15, 16, 17, 18, 19, 21 |
| `TestTrainingSharesTheBlowAndItsDraws` | 8, 9, 21 |
| `TestTrainingAdmissionLimitsAndPrecedence` | 4, 6, 7, 9, 10, 11, 13, 17, 19 |
| `TestKillRouteCallsTheAwardForTheClaimedKillers` | 18 |
| `TestCastRuleRejectsUnlistedChange` | 19 |
| `TestHandSetRuleTakesTurnsAndYieldsToOrders` | 19 |
| `TestKillExperienceExampleThroughMidFightRestore` | 14, 15, 16, 17, 18, 20 |
| `TestReleaseKillExperienceExampleInTheFirstMission` | 12, 17, 18 |
| `TestDamageNumeralMergeKeepsBirthFlightAndColour` | 20 |
| `TestFirstGameAwardsKeepTheirWorldHash` | 21 |

Release tests at the release include `TestReleaseSecondGameHeroExperienceCrossesSaveAndLoad`,
`TestReleaseDamageNumeralsMergeCommandsWithinRawTick` and
`TestReleaseSecondGameDamageNumeralsMergeCommandsWithinRawTick`.

## Open debt

none
