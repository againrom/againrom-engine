# A mage's script sees what each attack would do

## Result

A mod that chooses a mage's spell can compare the attacks before he pays for one, in both games.
It sees the damage, his own side in a blast, a damaging area already there and an aim ahead of a walking enemy.
The example mod tutor now trains the weaker school within a set loss of damage and keeps mana for a heal.
It picks no aim that would hit his own side, and its choices stand in a window.

## Authority

- Owner: «Делай остальны 5 для модов», on the accepted project of windows and scripts.
- Owner: «если это не усложнит игру, а лишь расширит апи, я согласен».
- `DIV-7900` covers the forecast and the aim ahead, `DIV-7888` the limits.

## Rules

1. Attacks list the attack pairs of the spell list in its order: the aim at the unit, then a different aim ahead.
2. Damage is the cast's own stages with each roll at its middle, over enemies in sight, at most their health.
3. Only the first impact counts, with every bite of its step: a blast, a first stage, a cloud's first pulse.
4. Friends counts own and allied bodies the area reaches. Overlap marks a damaging area in sight.
5. An aim ahead times the turn, wind-up, flight and area wait; it ends at his destination or sight's edge.
6. An aim ahead passes the cast checks and is not listed where the walker goes round a wall or a small area.
7. Reading the forecast draws nothing and writes nothing. A script that does not read it spends none of it.
8. Heal cost is the cheapest heal the mage casts by himself, 0 when he has none.
9. A decision has 49152 steps and the forecast 16384 visits of its own. A list past either passes whole.

## Code

| kind | its one builder | change |
|---|---|---|
| damage | `World.resolvedSpellDamage`, `World.drainTaken`, `payloadOf`, `World.builtEffect` | split from the cast, roll passed in |
| area | `areaRecord`, `World.walkAreaBodies`, `World.areaPayloadOf` | one record and walk for both |
| safety | `World.ownBodiesIn` | one shape for the check and for friends |
| fan | `World.prismaticPick` | split from the alarm the cast raises |
| flight | `World.flightPayload`, `World.areaWait`, `wideOffset` | shared freeze; time of the aim ahead |
| forecast | `World.castForecast` | offers, made when first read |
| script | `castFields`, `castEvent`, `castPair` | attacks, heal cost and the triple |
| window | `ui.check`, `ui.slider`, `ui.tabs` | the example's choices |

## Proof

| test | rules |
|---|---|
| `TestForecastMatchesTheCastAtTheMiddleRolls` | 1, 2, 3, 4, 5, 6, 7, 8 |
| `TestTutorModChoosesByTheForecast` | 1, 9 |
| `TestCastRuleFightStaysEqualThroughSaveAndLoad` | 6, 7 |

Release tests at the release: `TestReleaseModBodyLeavesWorldAndSaveUnchanged`,
`TestReleaseAutoCastLevelsSurviveSAVEAndColdLOAD`.

## Open debt

- none
