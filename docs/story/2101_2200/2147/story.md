# A mod is told of every loss of health in a fight

## Result

A mod can act at the moment a unit loses health to a blow, a spell or poison.
It learns who did it, who was hurt, by how much, by what, and whether that loss felled the unit.
The example vampire gives a hero back a share of the health he takes, and its page shows the sum.
The harm of a spell and of poison counts, which the event after a blow does not show.
A game without such a mod plays as before.

## Authority

- Owner: Mods get the facts of a fight they lack. The first of them is each loss of health.
- Owner: accepted `on_damage` with its moment, once for each loss, after the blow or the spell is over.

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

## Code

| kind | its one builder | change |
|---|---|---|
| table of events | `pkg/modrt/events.go` events | One row, its fields and its trace |
| kind of event | `pkg/rules/event.go` EventKind | One kind and the word of the spell |
| loss of health | `pkg/sim/healthloss.go` keepLoss, tellLosses | One keeper and one teller of the losses of a step |
| pass of a step | `pkg/sim/steporder.go` stepOrder | One pass behind the walk of the units |
| skill of a spell | `pkg/sim/skill.go` spellSkill | One rule for the award and for the event |
| words of the check | `pkg/modrt/pagecheck.go` comparison | The spell of an event is a spell word |

## Proof

| test | rules |
|---|---|
| `TestEachLossOfHealthIsToldOnce` | 1, 2, 3, 4, 5, 6, 8, 9, 10 |
| `TestVampireDrinksAlikeThroughSaveAndLoad` | 7, 12, 13 |
| `TestScriptFieldsMatchGuide` | 5 |
| `TestTownRoomCalls` | 11 |

Release tests at the release: none.

## Open debt

- `on_spell_hit` is left: a spell reached a unit, also one that heals or lays an effect.
