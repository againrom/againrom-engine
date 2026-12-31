# A mod is told of every loss of health and of every spell that reaches a unit

## Result

A mod can act at the moment a unit loses health to a blow, a spell or poison.
It learns who did it, who was hurt, by how much, by what, and whether that loss felled the unit.
It can also act when a spell reaches a unit, whether the spell hurts, heals or lays an effect.
The example vampire heals a hero by a share of the harm he does, and the example mender pays a mage for healing.
A game without such a mod plays as before.

## Authority

- Owner: Mods get the facts of a fight they lack. The first of them is each loss of health.
- Owner: accepted `on_damage` with its moment, once for each loss, after the blow or the spell is over.
- Maintainer: `on_spell_hit` counts every spell that reaches a living unit, whatever sent it. It names no source.

## Rules

1. Each loss of health by a blow, a spell or poison is told once, in the order of the losses, in both games.
2. A blow with a weapon spell is two losses: the blow, then the spell.
3. An area is told for each unit it hurts, each time it hurts, and for a large unit once for each cell covered.
4. A miss, a blow the armour stops, healing, a map trigger, a worn thing and the price of a spell are not told.
5. A loss names its cause, the word of the spell, the skill it trains and whether it felled the target.
6. The attacker is absent when there is none, when he has left the map, and for poison of one who died before.
7. The units show the end of the acts of the step. Each function sees what the ones before it changed.
8. Health a script takes starts no event.
9. One step tells at most 240 losses. The rest are left out and reported once.
10. A mod that only listens changes nothing in the game. No loss waits past its step or stands in a save.
11. The check of a mod warns of a spell the game does not know beside the spell of a loss.
12. The example gives nothing to a fallen hero or for harm to units of his own player, and stops at full health.
13. Two machines and a loaded save go on alike.
14. One application of a spell is told once for each unit it reaches: harm, a heal, Drain Life or an effect.
15. An area that strikes at once is one hit for each unit, with the sum of what its cells took.
16. A wall or a cloud that stays is a hit only when it lays an effect the unit did not have.
17. A hit names the spell, the health taken and given, and the effect left on the target.
18. A refused cast, a heal kept from an enemy, Teleport, Summon, Control Spirit and a building are not told.
19. Losses and hits stand in one order. The losses of an application or a pass come before its hits.
20. One step tells at most 128 hits. Each kind keeps its own limit.
21. After a spell on a unit of one's own player or one that is not hostile no enemy stands against the receiver of pay.
22. The mender pays for health given to units of the mage's player, himself too. The percent stands in the spell book.

## Code

| kind | its one builder | change |
|---|---|---|
| table of events | `pkg/modrt/events.go` events | Two rows, their fields and traces |
| kind of event | `pkg/rules/event.go` EventKind | Two kinds, the words of the spell and its effect |
| facts of a step | `pkg/sim/stepfacts.go` keepLoss, endSpell, tellFacts | One list of losses and hits, one teller |
| application of a spell | `pkg/sim/spell.go` ordinaryEffectPayload, applyKeptEffect | Both open and close it |
| pass of a step | `pkg/sim/steporder.go` stepOrder | One pass behind the walk of the units |
| skill of a spell | `pkg/sim/skill.go` spellSkill | One rule for the award and for the event |
| words of the check | `pkg/modrt/pagecheck.go` comparison | The spell and the effect of an event are spell words |

## Proof

| test | rules |
|---|---|
| `TestEachLossOfHealthIsToldOnce` | 1, 2, 3, 4, 5, 6, 8, 9, 10 |
| `TestEachReachedUnitIsToldOnce` | 10, 13, 14, 15, 16, 17, 18, 19, 20, 21 |
| `TestVampireDrinksAlikeThroughSaveAndLoad` | 7, 12, 13 |
| `TestMenderPaysAlikeThroughSaveAndLoad` | 13, 21, 22 |
| `TestScriptFieldsMatchGuide` | 5, 17 |
| `TestTownRoomCalls` | 11 |

Release tests at the release: none.

## Open debt

- none
